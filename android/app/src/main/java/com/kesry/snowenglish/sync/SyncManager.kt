package com.kesry.snowenglish.sync

import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.CheckinRequest
import com.kesry.snowenglish.data.remote.ProgressSyncItem
import com.kesry.snowenglish.data.remote.ProgressSyncRequest
import com.kesry.snowenglish.data.remote.UpdateMeRequest
import com.kesry.snowenglish.data.remote.UpdateWordbookRequest
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.data.repo.ContentRepository
import com.kesry.snowenglish.data.repo.MetaKeys
import com.kesry.snowenglish.data.repo.MetaStore
import com.kesry.snowenglish.data.repo.StatsRepository
import com.kesry.snowenglish.data.repo.WordbookRepository
import com.kesry.snowenglish.util.AppResult
import com.kesry.snowenglish.util.DateUtils
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

data class SyncReport(
    val skipped: Boolean = false,
    val uploadedProgress: Int = 0,
    val uploadedCheckins: Int = 0,
    val uploadedWordbook: Int = 0,
    val downloadedPacks: Int = 0,
    val grammarCount: Int = 0,
    val wordbookCount: Int = 0,
) {
    val uploadedTotal: Int get() = uploadedProgress + uploadedCheckins + uploadedWordbook
}

/**
 * 同步编排（SyncWorker 与设置页“立即同步”共用）：
 * 1. 上传本地 dirty 进度（批量 ≤500）；
 * 2. 上传待同步打卡；
 * 3. 上传单词本状态变更；
 * 4. 拉取内容清单，下载/更新词库包；
 * 5. 语法版本变化时刷新语法；
 * 6. 拉取单词本；
 * 7. 拉取统计摘要。
 * 任一步骤遇到可重试错误立即返回 Failure（由 WorkManager 退避重试，剩余待同步项保持不变）。
 */
class SyncManager(
    private val api: ApiService,
    private val db: AppDatabase,
    private val prefs: UserPrefs,
    private val content: ContentRepository,
    private val wordbook: WordbookRepository,
    private val stats: StatsRepository,
    private val meta: MetaStore,
) {
    private val mutex = Mutex()

    /** 同一时刻只允许一个同步在跑（启动同步 / 手动同步 / WorkManager 可能并发触发）。 */
    suspend fun sync(): AppResult<SyncReport> = mutex.withLock { syncInternal() }

    private suspend fun syncInternal(): AppResult<SyncReport> {
        if (prefs.current().token.isBlank()) {
            return AppResult.Success(SyncReport(skipped = true))
        }
        var report = SyncReport()

        // 1) 进度上传
        while (true) {
            val dirty = db.progressDao().getDirty(SyncPlanner.PROGRESS_BATCH_SIZE)
            if (dirty.isEmpty()) break
            val localOnly = dirty.filter { it.wordId <= 0 }
            if (localOnly.isNotEmpty()) {
                // 本地词（单词本加入学习、负 id）不上传，仅清理 dirty 标记
                db.progressDao().markClean(localOnly.map { it.wordId })
            }
            val syncable = dirty.filter { it.wordId > 0 }
            if (syncable.isEmpty()) continue

            val items = syncable.map { p ->
                ProgressSyncItem(
                    wordId = p.wordId,
                    state = p.state,
                    dueAt = DateUtils.formatRfc3339(p.dueAt),
                    intervalDays = p.intervalDays,
                    ease = p.ease,
                    repetitions = p.repetitions,
                    lapses = p.lapses,
                    lastReviewedAt = DateUtils.formatRfc3339(p.lastReviewedAt),
                    // v0.3.0：已记住的词带 snoozedUntil；未 snooze 时为 null（不发送该字段）
                    snoozedUntil = p.snoozedUntil.takeIf { it > 0L }?.let { DateUtils.formatRfc3339(it) },
                )
            }
            val result = apiCall { api.syncProgress(ProgressSyncRequest(items)) }
            if (result is AppResult.Failure) return result

            db.progressDao().markClean(syncable.map { it.wordId })
            val doneIds = syncable.map { it.wordId }.toSet()
            val pendingRows = db.pendingDao().getByType(PendingType.PROGRESS)
            val toDelete = pendingRows.filter { row ->
                val wordId = SyncPlanner.parseProgressWordId(row.payloadJson)
                wordId != null && wordId in doneIds
            }.map { it.id }
            if (toDelete.isNotEmpty()) db.pendingDao().deleteByIds(toDelete)
            report = report.copy(uploadedProgress = report.uploadedProgress + syncable.size)
        }
        // 清理已无对应 dirty 进度的残留 pending 项（例如上次同步中途被杀）
        val stillDirty = db.progressDao().getDirty(Int.MAX_VALUE).map { it.wordId }.toSet()
        val staleProgress = db.pendingDao().getByType(PendingType.PROGRESS).filter { row ->
            val wordId = SyncPlanner.parseProgressWordId(row.payloadJson)
            wordId == null || wordId !in stillDirty
        }.map { it.id }
        if (staleProgress.isNotEmpty()) db.pendingDao().deleteByIds(staleProgress)

        // 2) 打卡上传
        val checkinRows = db.pendingDao().getByType(PendingType.CHECKIN)
        val dates = SyncPlanner.distinctCheckinDates(checkinRows.map { it.payloadJson })
        for (date in dates) {
            val statsRow = db.dailyStatsDao().get(date)
            if (statsRow == null) {
                deletePendingCheckin(date)
                continue
            }
            val result = apiCall {
                api.checkin(
                    CheckinRequest(
                        date = statsRow.date,
                        learnedCount = statsRow.learned,
                        reviewedCount = statsRow.reviewed,
                        correctCount = statsRow.correct,
                        wrongCount = statsRow.wrong,
                        durationSec = statsRow.durationSec,
                    ),
                )
            }
            if (result is AppResult.Failure) {
                // 这条打卡服务端永远不会接受（例如数据超出范围）：丢弃，避免每次同步都卡在这里。
                if (SyncPlanner.isPoisonPendingItem(result)) {
                    deletePendingCheckin(date)
                    continue
                }
                return result
            }
            stats.saveStreak((result as AppResult.Success).data.streak)
            deletePendingCheckin(date)
            report = report.copy(uploadedCheckins = report.uploadedCheckins + 1)
        }

        // 3) 单词本状态变更
        for (row in db.pendingDao().getByType(PendingType.WORDBOOK)) {
            val payload = SyncPlanner.parseWordbookPayload(row.payloadJson)
            if (payload == null) {
                db.pendingDao().deleteByIds(listOf(row.id))
                continue
            }
            val result = apiCall {
                api.updateWordbook(
                    payload.id,
                    UpdateWordbookRequest(
                        status = payload.status,
                        snoozedUntil = when {
                            // 重新加入学习：显式发送 null 清除服务端的“已记住”静默。
                            payload.clearSnooze -> JsonNull
                            payload.snoozedUntil != null -> JsonPrimitive(payload.snoozedUntil)
                            else -> null
                        },
                    ),
                )
            }
            if (result is AppResult.Failure) {
                // 单词本条目已在服务端不存在（404）等：丢弃这条变更，避免堵住后面的同步步骤。
                if (SyncPlanner.isPoisonPendingItem(result)) {
                    db.pendingDao().deleteByIds(listOf(row.id))
                    continue
                }
                return result
            }
            val updatedBook = (result as AppResult.Success).data
            val updatedAt = DateUtils.parseRfc3339(updatedBook.updatedAt).takeIf { it > 0 } ?: System.currentTimeMillis()
            if (payload.snoozedUntil != null) {
                // “已记住”待同步项：保留服务端返回的 snoozedUntil（缺失时回退请求值）
                val remoteSnooze = DateUtils.parseRfc3339(updatedBook.snoozedUntil).takeIf { it > 0 }
                    ?: DateUtils.parseRfc3339(payload.snoozedUntil)
                db.wordbookDao().updateStatusAndSnooze(
                    payload.id,
                    updatedBook.status.ifBlank { payload.status },
                    remoteSnooze,
                    updatedAt,
                )
            } else if (payload.clearSnooze) {
                db.wordbookDao().updateStatusAndSnooze(payload.id, updatedBook.status.ifBlank { payload.status }, 0L, updatedAt)
            } else {
                db.wordbookDao().updateStatus(payload.id, updatedBook.status.ifBlank { payload.status }, updatedAt)
            }
            db.pendingDao().deleteByIds(listOf(row.id))
            report = report.copy(uploadedWordbook = report.uploadedWordbook + 1)
        }

        // 4) 内容清单（先记录旧版本号，用于判断语法是否需要刷新）
        val pendingGoal = meta.get(MetaKeys.PENDING_DAILY_GOAL)?.toIntOrNull()
        if (pendingGoal != null) {
            val result = apiCall { api.updateMe(UpdateMeRequest(dailyGoal = pendingGoal)) }
            if (result is AppResult.Failure) return result
            meta.remove(MetaKeys.PENDING_DAILY_GOAL)
        }
        val prevGrammarVersion = meta.get(MetaKeys.GRAMMAR_VERSION)
        val manifestResult = content.refreshManifest()
        if (manifestResult is AppResult.Failure) return manifestResult
        val manifest = (manifestResult as AppResult.Success).data

        // 当前学习包为空时默认选第一个
        val savedCurrent = prefs.current().currentPack
        if (savedCurrent.isBlank() && manifest.packs.isNotEmpty()) {
            prefs.setCurrentPack(manifest.packs.first().code)
        }
        val chosenPack = prefs.current().currentPack

        // 5) 下载/更新词库包：当前包未下载则下载；已下载的包内容版本变化则更新
        for (pack in db.packDao().getAll()) {
            val isCurrent = pack.code == chosenPack
            val needsDownload = (isCurrent && pack.downloadedVersion.isBlank()) ||
                (pack.downloadedVersion.isNotBlank() && pack.downloadedVersion != pack.version)
            if (!needsDownload) continue
            val result = content.downloadPack(pack.code)
            if (result is AppResult.Failure) {
                // 某个词库包已下线（404）等不可重试的错误不应中断后面的单词本刷新与统计同步。
                if (SyncPlanner.isPoisonPendingItem(result)) continue
                return result
            }
            report = report.copy(downloadedPacks = report.downloadedPacks + 1)
        }

        // 6) 语法刷新
        if (prevGrammarVersion != manifest.grammarVersion || db.grammarDao().getAll().isEmpty()) {
            val result = content.refreshGrammar()
            if (result is AppResult.Failure) return result
            report = report.copy(grammarCount = (result as AppResult.Success).data)
        }

        // 7) 单词本拉取
        val wordbookResult = wordbook.refresh()
        if (wordbookResult is AppResult.Failure) return wordbookResult
        report = report.copy(wordbookCount = (wordbookResult as AppResult.Success).data)

        // 8) 统计摘要
        val summaryResult = apiCall { api.statsSummary() }
        if (summaryResult is AppResult.Failure) return summaryResult
        stats.saveServerSummary((summaryResult as AppResult.Success).data)

        meta.put(MetaKeys.LAST_SYNC_AT, System.currentTimeMillis().toString())
        return AppResult.Success(report)
    }

    private suspend fun deletePendingCheckin(date: String) {
        val rows = db.pendingDao().getByType(PendingType.CHECKIN).filter { row ->
            SyncPlanner.parseCheckinDate(row.payloadJson) == date
        }
        if (rows.isNotEmpty()) db.pendingDao().deleteByIds(rows.map { it.id })
    }
}
