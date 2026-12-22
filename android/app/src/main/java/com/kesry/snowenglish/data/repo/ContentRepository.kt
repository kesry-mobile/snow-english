package com.kesry.snowenglish.data.repo

import androidx.room.withTransaction
import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.MetaEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.GrammarSummaryDto
import com.kesry.snowenglish.data.remote.ManifestResponse
import com.kesry.snowenglish.data.remote.WordDto
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.domain.model.GrammarPoint
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

/** 内容仓库：词库清单、单词与语法的下载/缓存。 */
class ContentRepository(
    private val api: ApiService,
    private val db: AppDatabase,
    private val prefs: UserPrefs,
    private val meta: MetaStore,
) {
    fun observePacks(): Flow<List<PackInfo>> =
        db.packDao().observeAll().map { list -> list.map { it.toDomain() } }

    fun observeGrammar(): Flow<List<GrammarPoint>> =
        db.grammarDao().observeAll().map { list -> list.map { it.toDomain() } }

    fun observeGrammarDetail(id: Long): Flow<GrammarPoint?> =
        db.grammarDao().observe(id).map { it?.toDomain() }

    /** 拉取内容清单，更新本地 packs 与 meta 中的内容版本。 */
    suspend fun refreshManifest(): AppResult<ManifestResponse> {
        val result = apiCall { api.manifest() }
        if (result !is AppResult.Success) return result as AppResult.Failure
        val manifest = result.data
        val existing = db.packDao().getAll().associateBy { it.code }
        val entities = manifest.packs.map { dto -> dto.toEntity(existing[dto.code]) }
        if (entities.isNotEmpty()) {
            db.packDao().upsertAll(entities)
        }
        if (manifest.contentVersion.isNotBlank()) meta.put(MetaKeys.CONTENT_VERSION, manifest.contentVersion)
        if (manifest.grammarVersion.isNotBlank()) meta.put(MetaKeys.GRAMMAR_VERSION, manifest.grammarVersion)
        if (manifest.serverVersion.isNotBlank()) meta.put(MetaKeys.SERVER_VERSION, manifest.serverVersion)
        return result
    }

    /**
     * 下载/更新指定词库包到 Room：分页拉取全部单词（limit=500），成功后整包替换。
     * 返回下载到的单词数。
     */
    suspend fun downloadPack(code: String): AppResult<Int> {
        val words = mutableListOf<WordDto>()
        var cursor: String? = null
        var version = ""
        var guard = 0
        while (guard < 200) {
            guard++
            val page = apiCall { api.packWords(code = code, cursor = cursor, limit = 500) }
            if (page !is AppResult.Success) return page as AppResult.Failure
            val data = page.data
            words.addAll(data.items)
            if (data.version.isNotBlank()) version = data.version
            val next = data.nextCursor
            if (next.isBlank() || next == cursor) break
            cursor = next
        }
        val entities = words.map { it.toEntity() }
        db.withTransaction {
            db.wordDao().deleteByPack(code)
            if (entities.isNotEmpty()) {
                db.wordDao().insertAll(entities)
            }
            val pack = db.packDao().get(code)
            if (pack != null) {
                db.packDao().upsert(
                    pack.copy(
                        downloadedVersion = version.ifBlank { pack.version },
                        downloadedAt = System.currentTimeMillis(),
                        downloadedCount = entities.size,
                    ),
                )
            }
        }
        return AppResult.Success(entities.size)
    }

    /**
     * 拉取语法列表（保留已有详情），并补拉缺失的详情（每次最多 60 条）。
     * 返回语法点总数。
     */
    suspend fun refreshGrammar(): AppResult<Int> {
        val summaries = mutableListOf<GrammarSummaryDto>()
        var cursor: String? = null
        var guard = 0
        while (guard < 200) {
            guard++
            val page = apiCall { api.grammarList(cursor = cursor, limit = 200) }
            if (page !is AppResult.Success) return page as AppResult.Failure
            val data = page.data
            summaries.addAll(data.items)
            val next = data.nextCursor
            if (next.isBlank() || next == cursor) break
            cursor = next
        }
        val existing = db.grammarDao().getAll().associateBy { it.id }
        db.grammarDao().upsertAll(summaries.map { dto -> dto.toEntity(existing[dto.id]) })
        val pending = db.grammarDao().getWithoutDetail(60)
        for (item in pending) {
            val detail = apiCall { api.grammarDetail(item.id) }
            if (detail is AppResult.Success) {
                db.grammarDao().upsert(detail.data.toEntity())
            }
        }
        return AppResult.Success(summaries.size)
    }

    /** 读取语法详情：本地已有则直接返回，否则从网络拉取并缓存。 */
    suspend fun ensureGrammarDetail(id: Long): AppResult<GrammarPoint> {
        val cached = db.grammarDao().get(id)
        if (cached != null && cached.detailLoaded) return AppResult.Success(cached.toDomain())
        val detail = apiCall { api.grammarDetail(id) }
        return when (detail) {
            is AppResult.Success -> {
                val entity = detail.data.toEntity()
                db.grammarDao().upsert(entity)
                AppResult.Success(entity.toDomain())
            }
            is AppResult.Failure -> if (cached != null) AppResult.Success(cached.toDomain()) else detail
        }
    }

    suspend fun selectPack(code: String) {
        prefs.setCurrentPack(code)
    }

    /** 解析当前学习包：用户选择优先，其次第一个已下载的包，再其次任意包。 */
    suspend fun resolveCurrentPack(): String? {
        val current = prefs.current().currentPack
        val packs = db.packDao().getAll()
        if (current.isNotBlank() && packs.any { it.code == current }) return current
        return packs.firstOrNull { it.downloadedVersion.isNotBlank() }?.code ?: packs.firstOrNull()?.code
    }

    suspend fun getPack(code: String) = db.packDao().get(code)?.toDomain()

    suspend fun countWordsInPack(code: String): Int = db.wordDao().countByPack(code)

    suspend fun putMeta(key: String, value: String) = meta.put(key, value)

    suspend fun getMeta(key: String): String? = meta.get(key)

    fun observeMeta(key: String): Flow<String?> = meta.observe(key)
}
