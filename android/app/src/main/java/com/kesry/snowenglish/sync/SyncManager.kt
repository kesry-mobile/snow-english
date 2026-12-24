package com.kesry.snowenglish.sync

import androidx.room.withTransaction
import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.toEntity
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
import com.kesry.snowenglish.domain.stats.DurationPolicy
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
    /** v0.9.1：本次从服务端拉取并新写入本地的进度条数（本地原本没有这些词的进度，例如换机 / 重新登录后）。 */
    val pulledProgress: Int = 0,
) {
    val uploadedTotal: Int get() = uploadedProgress + uploadedCheckins + uploadedWordbook
}

/**
 * 同步编排（SyncWorker 与设置页“立即同步”共用）：
 * 0. 拉取服务端进度（本地没有或未修改的行以服务端为准；v0.9.1）；
 * 1. 上传本地 dirty 进度（批量 ≤500）；
 * 2. 上传待同步打卡；
 * 3. 上传单词本状态变更；
 * 4. 拉取内容清单，下载/更新词库包；
 * 5. 语法版本变化时刷新语法；
 * 6. 拉取单词本；
 * 7. 拉取统计摘要。
 * 任一步骤遇到可重试错误立即返回 Failure（由 WorkManager 退避重试，剩余待同步项保持不变）；
 * 步骤 0 失败只跳过拉取，不中断同步。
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

        // 0) 拉取服务端进度（必须先于上传）：换机 / 重装 / 重新登录后本地进度为空，
        //    不先拉取的话下一次复习会上传一份全新的调度并覆盖服务端上已有的状态。
        //    本地为 dirty 的行保留本地状态并在步骤 1 上传；拉取失败只跳过，不中断同步。
        report = report.copy(pulledProgress = pullRemoteProgress())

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

            // v0.9.1：逐行清除 dirty，且仅当该行在上传期间没有被再次修改（updatedAt 未变）时才清除；
            // 期间又被复习的行保持 dirty，由下一轮循环继续上传，避免丢失这次更新。
            for (p in syncable) {
                db.progressDao().markCleanIfUnchanged(p.wordId, p.updatedAt)
            }
            deleteStaleProgressPending()
            report = report.copy(uploadedProgress = report.uploadedProgress + syncable.size)
        }
        // 清理已无对应 dirty 进度的残留 pending 项（例如上次同步中途被杀、或没有 dirty 行可直接清理）
        deleteStaleProgressPending()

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
                        // v0.9.1：升级前写入的超长记录也截断到服务端上限（否则 400 后会被当作无效项丢弃）
                        durationSec = statsRow.durationSec.coerceIn(0, DurationPolicy.MAX_DAY_SECONDS),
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

    /**
     * v0.9.1：分页拉取 GET /progress（limit 500，跟随 nextCursor 直到为空或不再变化）并写入本地。
     * 每条记录在一个事务里读取并比较本地行：本地没有该词的进度、或本地行不是 dirty 时才写入 / 覆盖
     * （dirty 行保留本地状态，随后由步骤 1 上传）；本地词（wordId <= 0）不处理。
     * 任一页失败即停止拉取并返回已写入的条数，不中断整个同步。
     * 返回本次新写入本地（此前本地没有该词进度）的条数。
     */
    private suspend fun pullRemoteProgress(): Int {
        // 同步在学习结束后、手动、定时都会触发，而服务端进度很少变化：距上次完整拉取不足
        // SyncPlanner.PROGRESS_PULL_INTERVAL_MS 时跳过（退出登录 / 切换账号会清掉该记录，下次必然全量拉取）。
        val startedAt = System.currentTimeMillis()
        val lastPulledAt = meta.get(MetaKeys.PROGRESS_PULLED_AT)?.toLongOrNull()
        if (lastPulledAt != null && startedAt - lastPulledAt < SyncPlanner.PROGRESS_PULL_INTERVAL_MS) return 0
        // 拉取期间退出登录或切换了账号：立即停止，避免把上一个账号的进度写回已清空的数据库。
        val token = prefs.current().token
        var cursor: String? = null
        var guard = 0
        var inserted = 0
        while (guard < 200) {
            guard++
            val page = apiCall { api.progress(cursor = cursor, limit = SyncPlanner.PROGRESS_BATCH_SIZE) }
            if (page !is AppResult.Success) return inserted
            val data = page.data
            if (prefs.current().token != token) return inserted
            db.withTransaction {
                for (item in data.items) {
                    if (item.wordId <= 0) continue
                    val local = db.progressDao().get(item.wordId)
                    if (!SyncPlanner.shouldApplyRemoteProgress(item.wordId, local)) continue
                    db.progressDao().upsert(item.toEntity())
                    if (local == null) inserted++
                }
            }
            val next = data.nextCursor
            if (next.isBlank() || next == cursor) break
            cursor = next
        }
        // 只有完整走完所有分页才记录时间；中途失败或被账号切换打断时下次仍然全量拉取。
        meta.put(MetaKeys.PROGRESS_PULLED_AT, startedAt.toString())
        return inserted
    }

    /**
     * v0.9.1：清理已无对应 dirty 进度的 pending 项（已成功上传、或上次同步中途被杀的残留）。
     * 仍为 dirty 的词（例如上传期间又被复习）保留其 pending 项，等待下一轮上传。
     */
    private suspend fun deleteStaleProgressPending() {
        val stillDirty = db.progressDao().getDirty(Int.MAX_VALUE).map { it.wordId }.toSet()
        val stale = db.pendingDao().getByType(PendingType.PROGRESS).filter { row ->
            val wordId = SyncPlanner.parseProgressWordId(row.payloadJson)
            wordId == null || wordId !in stillDirty
        }.map { it.id }
        if (stale.isNotEmpty()) db.pendingDao().deleteByIds(stale)
    }
}
