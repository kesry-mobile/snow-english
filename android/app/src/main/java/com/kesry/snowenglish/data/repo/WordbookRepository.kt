package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.PendingEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.UpdateWordbookRequest
import com.kesry.snowenglish.data.remote.WordbookDto
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.sync.PendingType
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppResult
import com.kesry.snowenglish.util.DateUtils
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive

/** 单词本仓库：拉取扩展采集的单词，修改状态（new/learning/mastered）。 */
class WordbookRepository(
    private val api: ApiService,
    private val db: AppDatabase,
) {
    fun observeAll(): Flow<List<WordbookItem>> =
        db.wordbookDao().observeAll().map { list -> list.map { it.toDomain() } }

    /** 分页拉取服务端单词本并 upsert 到本地。返回本次拉取条数。 */
    suspend fun refresh(): AppResult<Int> {
        val items = mutableListOf<WordbookDto>()
        var cursor: String? = null
        var guard = 0
        while (guard < 200) {
            guard++
            val page = apiCall { api.wordbook(cursor = cursor, limit = 200) }
            if (page !is AppResult.Success) return page as AppResult.Failure
            items.addAll(page.data.items)
            val next = page.data.nextCursor
            if (next.isBlank() || next == cursor) break
            cursor = next
        }
        if (items.isNotEmpty()) {
            db.wordbookDao().upsertAll(items.map { it.toEntity() })
        }
        return AppResult.Success(items.size)
    }

    /**
     * 修改单词本状态：先更新本地（乐观），再 PATCH 服务端。
     * 网络错误/5xx 时写入待同步队列并返回成功（联网后由 SyncWorker 补传）；4xx 返回失败。
     * v0.3.0：传入 snoozedUntil（“已记住”30 天静默）时一并写入本地与 PATCH 请求。
     * v0.9.1：clearSnooze=true 时清除“已记住”的静默（PATCH 显式发送 "snoozedUntil": null）。
     */
    suspend fun setStatus(
        id: Long,
        status: String,
        snoozedUntil: Long? = null,
        now: Long = System.currentTimeMillis(),
        clearSnooze: Boolean = false,
    ): AppResult<Unit> {
        if (snoozedUntil != null) {
            db.wordbookDao().updateStatusAndSnooze(id, status, snoozedUntil, now)
        } else if (clearSnooze) {
            db.wordbookDao().updateStatusAndSnooze(id, status, 0L, now)
        } else {
            db.wordbookDao().updateStatus(id, status, now)
        }
        val snoozeRfc = snoozedUntil?.let { DateUtils.formatRfc3339(it) }
        val result = apiCall {
            api.updateWordbook(
                id,
                UpdateWordbookRequest(
                    status = status,
                    snoozedUntil = when {
                        clearSnooze -> JsonNull
                        snoozeRfc != null -> JsonPrimitive(snoozeRfc)
                        else -> null
                    },
                ),
            )
        }
        return when (result) {
            is AppResult.Success -> {
                val remote = result.data
                val updatedAt = DateUtils.parseRfc3339(remote.updatedAt).takeIf { it > 0 } ?: now
                if (snoozedUntil != null) {
                    val remoteSnooze = DateUtils.parseRfc3339(remote.snoozedUntil).takeIf { it > 0 } ?: snoozedUntil
                    db.wordbookDao().updateStatusAndSnooze(id, remote.status.ifBlank { status }, remoteSnooze, updatedAt)
                } else if (clearSnooze) {
                    db.wordbookDao().updateStatusAndSnooze(id, remote.status.ifBlank { status }, 0L, updatedAt)
                } else {
                    db.wordbookDao().updateStatus(id, remote.status.ifBlank { status }, updatedAt)
                }
                removePending(id)
                AppResult.Success(Unit)
            }
            is AppResult.Failure -> {
                if (result.retryable) {
                    removePending(id)
                    db.pendingDao().insert(
                        PendingEntity(
                            type = PendingType.WORDBOOK,
                            payloadJson = SyncPlanner.wordbookPayload(id, status, snoozeRfc, clearSnooze),
                            createdAt = now,
                        ),
                    )
                    AppResult.Success(Unit)
                } else {
                    result
                }
            }
        }
    }

    private suspend fun removePending(id: Long) {
        val stale = db.pendingDao().getByType(PendingType.WORDBOOK).filter { pending ->
            SyncPlanner.parseWordbookPayload(pending.payloadJson)?.id == id
        }
        if (stale.isNotEmpty()) {
            db.pendingDao().deleteByIds(stale.map { it.id })
        }
    }
}
