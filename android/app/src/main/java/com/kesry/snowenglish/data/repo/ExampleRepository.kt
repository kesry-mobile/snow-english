package com.kesry.snowenglish.data.repo

import androidx.room.withTransaction
import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import java.util.Locale

/** 例句缓存/展示的纯逻辑（便于单元测试）。 */
object ExampleMerge {
    /** 学习卡片“更多例句”最多展示条数。 */
    const val MAX_EXAMPLES = 3

    /** 归一化查询词：去空白 + 小写（服务端 word 参数大小写不敏感，缓存键统一小写）。 */
    fun normalizeWord(word: String): String = word.trim().lowercase(Locale.ROOT)

    /**
     * 决定展示哪些例句：
     * - network != null：以服务端结果为准（即使为空列表也不回退旧缓存）；
     * - network == null（网络失败/离线）：回退本地缓存；
     * - 统一排序：重复出现次数降序（v0.3.0，服务端已按次数排序），其次 createdAt 降序、sentenceId 降序，
     *   截取最多 limit 条。
     */
    fun resolve(
        network: List<SentenceExample>?,
        cached: List<SentenceExample>,
        limit: Int = MAX_EXAMPLES,
    ): List<SentenceExample> {
        val source = network ?: cached
        return source
            .sortedWith(
                compareByDescending<SentenceExample> { it.occurrences }
                    .thenByDescending { it.createdAt }
                    .thenByDescending { it.sentenceId },
            )
            .take(limit.coerceAtLeast(0))
    }
}

data class ExampleLoadResult(
    val examples: List<SentenceExample>,
    val fromNetwork: Boolean,
    val error: String? = null,
)

/**
 * “更多例句”仓库：GET /examples?word=&limit= 拉取并写入 Room 缓存（sentence_examples）；
 * 离线/请求失败时回退本地缓存（离线优先）。
 */
class ExampleRepository(
    private val api: ApiService,
    private val db: AppDatabase,
) {
    fun observeExamples(word: String, limit: Int = ExampleMerge.MAX_EXAMPLES): Flow<List<SentenceExample>> =
        db.sentenceExampleDao()
            .observeByWord(ExampleMerge.normalizeWord(word), limit)
            .map { list -> list.map { it.toDomain() } }

    suspend fun cachedExamples(word: String, limit: Int = ExampleMerge.MAX_EXAMPLES): List<SentenceExample> =
        db.sentenceExampleDao()
            .getByWord(ExampleMerge.normalizeWord(word), limit)
            .map { it.toDomain() }

    /**
     * 拉取例句：成功 → 用服务端结果整词替换缓存并返回（fromNetwork=true）；
     * 失败（网络/HTTP 错误）→ 返回本地缓存（fromNetwork=false，error 为可读原因）。
     * 空单词直接返回空列表，不发请求。
     */
    suspend fun loadExamples(word: String, limit: Int = ExampleMerge.MAX_EXAMPLES): ExampleLoadResult {
        val key = ExampleMerge.normalizeWord(word)
        if (key.isEmpty()) return ExampleLoadResult(emptyList(), fromNetwork = false)
        val safeLimit = limit.coerceIn(1, MAX_LIMIT)
        val cached = cachedExamples(key, safeLimit)
        return when (val result = apiCall { api.examples(word = key, limit = safeLimit) }) {
            is AppResult.Success -> {
                val now = System.currentTimeMillis()
                val entities = result.data.items.take(safeLimit).map { it.toEntity(word = key, now = now) }
                db.withTransaction {
                    db.sentenceExampleDao().deleteByWord(key)
                    if (entities.isNotEmpty()) {
                        db.sentenceExampleDao().upsertAll(entities)
                    }
                }
                val examples = ExampleMerge.resolve(entities.map { it.toDomain() }, emptyList(), safeLimit)
                ExampleLoadResult(examples = examples, fromNetwork = true)
            }
            is AppResult.Failure -> ExampleLoadResult(
                examples = ExampleMerge.resolve(null, cached, safeLimit),
                fromNetwork = false,
                error = result.message,
            )
        }
    }

    companion object {
        /** 服务端 limit 上限（docs/design/passage-analysis.md：1–20）。 */
        const val MAX_LIMIT = 20
    }
}
