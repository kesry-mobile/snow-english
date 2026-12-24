package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.PendingEntity
import com.kesry.snowenglish.data.local.WordEntity
import com.kesry.snowenglish.data.local.WordbookEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.DefinitionDto
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.model.PriorityWord
import com.kesry.snowenglish.domain.model.StudyProgress
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.Rating
import com.kesry.snowenglish.domain.srs.SnoozePolicy
import com.kesry.snowenglish.domain.srs.SrsScheduler
import com.kesry.snowenglish.domain.srs.SrsState
import com.kesry.snowenglish.domain.stats.DurationPolicy
import com.kesry.snowenglish.domain.stats.GoalCalculator
import com.kesry.snowenglish.domain.study.StudyQueuePlanner
import com.kesry.snowenglish.sync.PendingType
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.DateUtils
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.encodeToString
import java.util.Locale

/** 学习会话模式：自动（到期复习 → 优先词 → 新词）、只复习、只学新词。 */
enum class SessionMode { AUTO, REVIEW, NEW_ONLY }

data class ReviewOutcome(
    val wasNew: Boolean,
    val correct: Boolean,
    val state: SrsState,
)

/** “已记住”结果：静默截止时间与关联的单词本条目（无则 null）。 */
data class RememberOutcome(
    val wordId: Long,
    val snoozeUntil: Long,
    val wordbookId: Long? = null,
)

/**
 * 学习仓库：生成学习队列、应用 SRS 自评、累计每日统计、写入待同步队列。
 * 所有写操作先落本地 Room，离线可用；待同步项由 SyncManager 上传。
 */
class StudyRepository(
    private val db: AppDatabase,
    private val prefs: UserPrefs,
    private val content: ContentRepository,
) {
    fun observeDailyStats(): Flow<List<DailyStats>> =
        db.dailyStatsDao().observeAll().map { list -> list.map { it.toDomain() } }

    fun observeProgress(): Flow<List<StudyProgress>> =
        db.progressDao().observeAll().map { list -> list.map { it.toDomain() } }

    fun observeWords(): Flow<List<Word>> =
        db.wordDao().observeAll().map { list -> list.map { it.toDomain() } }

    fun observePendingCount(): Flow<Int> = db.pendingDao().observeCount()

    suspend fun todayStats(now: Long = System.currentTimeMillis()): DailyStats {
        val date = DateUtils.todayLocal(now)
        return db.dailyStatsDao().get(date)?.toDomain() ?: DailyStats.empty(date)
    }

    suspend fun dueWords(limit: Int = 100, now: Long = System.currentTimeMillis()): List<Word> =
        db.wordDao().getDueWords(now, limit).map { it.toDomain() }

    suspend fun allWords(): List<Word> = db.wordDao().getAll().map { it.toDomain() }

    suspend fun learnedWords(limit: Int = 200): List<Word> =
        db.wordDao().getLearnedWords(limit).map { it.toDomain() }

    suspend fun newWords(limit: Int): List<Word> {
        if (limit <= 0) return emptyList()
        val pack = content.resolveCurrentPack() ?: return emptyList()
        return db.wordDao().getNewWords(pack, limit).map { it.toDomain() }
    }

    suspend fun availableNewCount(): Int {
        val pack = content.resolveCurrentPack() ?: return 0
        return db.wordDao().countNewWords(pack)
    }

    /**
     * 生成会话队列（v0.3.0）：到期复习词（dueAt <= now 且不在 snooze 静默期）→
     * 优先词（重复次数高，仅自动模式加入）→ 新词（数量受每日目标剩余额度限制）。
     * 按 word id 去重，组内保持原顺序。
     */
    suspend fun buildSession(
        mode: SessionMode,
        priorityWords: List<PriorityWord> = emptyList(),
        now: Long = System.currentTimeMillis(),
    ): List<Word> {
        val due = if (mode == SessionMode.NEW_ONLY) emptyList() else dueWords(limit = 100, now = now)
        // “只复习到期词 / 只学新词”保持字面语义，优先词只在自动模式（首页主按钮）加入
        val priority = if (mode == SessionMode.AUTO && priorityWords.isNotEmpty()) {
            resolvePriorityWords(priorityWords, now)
        } else {
            emptyList()
        }
        val newLimit = if (mode == SessionMode.REVIEW) {
            0
        } else {
            val today = todayStats(now)
            val goal = prefs.current().dailyGoal
            GoalCalculator.newToLearn(availableNewCount(), today.learned, goal)
        }
        val new = newWords(newLimit)
        return StudyQueuePlanner.merge(due = due, priority = priority, new = new, idOf = { it.id })
    }

    /**
     * 把服务端优先词（GET /priority 的 words）映射为本地学习卡片：
     * - wordId 命中本地词库（或本地存在同名单词）→ 使用词库 Word（正 id，进度可同步）；
     * - 否则用单词本信息构造本地卡片（负 id：优先 -wordbookId，沿用单词本本地学习机制）；
     * - 本地已掌握或仍在 snooze 静默期的词跳过（服务端已过滤，这里兜底）。
     */
    suspend fun resolvePriorityWords(
        priority: List<PriorityWord>,
        now: Long = System.currentTimeMillis(),
    ): List<Word> {
        val result = mutableListOf<Word>()
        val seen = HashSet<Long>()
        for (item in priority) {
            val headword = item.word.trim()
            if (headword.isEmpty()) continue
            val byId = item.wordId?.let { id -> db.wordDao().get(id) }
            val entity = byId
                ?: db.wordDao().findByHeadword(headword)
                ?: buildSyntheticPriorityWord(item, headword, now)
            val progress = db.progressDao().get(entity.id)
            if (progress != null &&
                SnoozePolicy.shouldSkip(CardState.fromApi(progress.state), progress.snoozedUntil, now)
            ) {
                continue
            }
            if (seen.add(entity.id)) {
                result.add(entity.toDomain())
            }
        }
        return result
    }

    private suspend fun buildSyntheticPriorityWord(item: PriorityWord, headword: String, now: Long): WordEntity {
        val wordbook = item.wordbookId?.let { db.wordbookDao().get(it) } ?: db.wordbookDao().findByWord(headword)
        val syntheticId = -(wordbook?.id ?: syntheticPriorityId(headword))
        val translation = item.translation.ifBlank { wordbook?.translation.orEmpty() }
        val phonetic = item.phonetic.ifBlank { wordbook?.phonetic.orEmpty() }
        val entity = WordEntity(
            id = syntheticId,
            packCode = WORDBOOK_PACK,
            headword = headword,
            phoneticUk = phonetic,
            phoneticUs = phonetic,
            partOfSpeech = item.partOfSpeech,
            definitionsJson = AppJson.instance.encodeToString(
                listOf(
                    DefinitionDto(
                        pos = item.partOfSpeech,
                        meaning = translation,
                        example = "",
                        exampleZh = "",
                    ),
                ),
            ),
            phrasesJson = "[]",
            tagsJson = AppJson.instance.encodeToString(listOf("priority")),
            difficulty = 0,
            audioUrl = "",
            version = "",
            updatedAt = now,
        )
        db.wordDao().insert(entity)
        return entity
    }

    /** 没有单词本条目的优先词：用单词文本生成稳定的负 id（与 -wordbookId 的区间错开）。 */
    private fun syntheticPriorityId(headword: String): Long {
        val hash = (headword.trim().lowercase(Locale.ROOT).hashCode().toLong() and 0x7FFFFFFFL) % 1_000_000L
        return 1_000_000L + hash
    }

    suspend fun progressOf(wordId: Long): StudyProgress? = db.progressDao().get(wordId)?.toDomain()

    /**
     * 应用一次自评：
     * 1) 按 SRS 规则计算新状态并写入 progress（可同步的词 dirty=true）；
     * 2) 写入 pending 进度项；
     * 3) 更新当日统计（firstExposure=true 时按首次接触记为 learned 或 reviewed；
     *    每次自评 HARD/GOOD 记正确、AGAIN 记错误；本轮重学不重复计入 learned/reviewed）；
     * 4) 更新当日打卡待同步项。
     */
    suspend fun applyReview(
        word: Word,
        rating: Rating,
        now: Long = System.currentTimeMillis(),
        firstExposure: Boolean = true,
    ): ReviewOutcome {
        val existing = db.progressDao().get(word.id)?.toDomain()
        val current = existing?.toSrsState() ?: SrsState()
        val next = SrsScheduler.review(current, rating, now)
        val wasNew = existing == null || existing.state == CardState.NEW
        val syncable = word.id > 0
        db.progressDao().upsert(next.toEntity(wordId = word.id, now = now, dirty = syncable))
        if (syncable) enqueueProgress(word.id, now)

        val correct = rating != Rating.AGAIN
        val date = DateUtils.todayLocal(now)
        val today = db.dailyStatsDao().get(date)?.toDomain() ?: DailyStats.empty(date)
        val goal = prefs.current().dailyGoal
        val learned = today.learned + if (firstExposure && wasNew) 1 else 0
        val reviewed = today.reviewed + if (firstExposure && !wasNew) 1 else 0
        val updated = today.copy(
            learned = learned,
            reviewed = reviewed,
            correct = today.correct + if (correct) 1 else 0,
            wrong = today.wrong + if (correct) 0 else 1,
            goalMet = GoalCalculator.isGoalMet(learned, reviewed, goal),
        )
        db.dailyStatsDao().upsert(updated.toEntity())
        enqueueCheckin(date, now)
        return ReviewOutcome(wasNew = wasNew, correct = correct, state = next)
    }

    /** 会话结束：累计学习时长、重算目标达成，并刷新打卡待同步项。 */
    suspend fun finishSession(durationSec: Int, now: Long = System.currentTimeMillis()) {
        val date = DateUtils.todayLocal(now)
        val today = db.dailyStatsDao().get(date)?.toDomain() ?: DailyStats.empty(date)
        val goal = prefs.current().dailyGoal
        val updated = today.copy(
            // v0.9.1：单次会话时长与当日累计时长都设上限（服务端打卡 durationSec 最大 86400，超出返回 400）
            durationSec = DurationPolicy.addSessionDuration(today.durationSec, durationSec),
            goalMet = GoalCalculator.isGoalMet(today.learned, today.reviewed, goal),
        )
        db.dailyStatsDao().upsert(updated.toEntity())
        enqueueCheckin(date, now)
    }

    /** 测验答题计入当日统计（正确/错误）。 */
    suspend fun recordQuizAnswer(correct: Boolean, now: Long = System.currentTimeMillis()) {
        val date = DateUtils.todayLocal(now)
        val today = db.dailyStatsDao().get(date)?.toDomain() ?: DailyStats.empty(date)
        val updated = today.copy(
            correct = today.correct + if (correct) 1 else 0,
            wrong = today.wrong + if (correct) 0 else 1,
        )
        db.dailyStatsDao().upsert(updated.toEntity())
        enqueueCheckin(date, now)
    }

    /**
     * 单词本条目加入学习：若词库中已有同名单词，复用其进度；
     * 否则生成本地学习词（负 id、packCode=wordbook，仅本地学习，不参与进度上传）。
     * 已有进度不会被重置；但之前“已记住”（静默中）的词会取消静默并立即到期（v0.9.1）。
     */
    suspend fun addWordbookItemToLearning(item: WordbookItem, now: Long = System.currentTimeMillis()) {
        val existingWord = db.wordDao().findByHeadword(item.word)
        val wordId: Long = if (existingWord != null) {
            existingWord.id
        } else {
            val syntheticId = -item.id
            val synthetic = WordEntity(
                id = syntheticId,
                packCode = WORDBOOK_PACK,
                headword = item.word,
                phoneticUk = item.phonetic,
                phoneticUs = item.phonetic,
                partOfSpeech = "",
                definitionsJson = AppJson.instance.encodeToString(
                    listOf(DefinitionDto(pos = "", meaning = item.translation, example = item.context, exampleZh = "")),
                ),
                phrasesJson = "[]",
                tagsJson = AppJson.instance.encodeToString(listOf("wordbook")),
                difficulty = 0,
                audioUrl = "",
                version = "",
                updatedAt = now,
            )
            db.wordDao().insert(synthetic)
            syntheticId
        }
        val existingProgress = db.progressDao().get(wordId)
        if (existingProgress == null) {
            db.progressDao().upsert(SrsState(state = CardState.NEW).toEntity(wordId = wordId, now = now, dirty = wordId > 0))
        } else if (existingProgress.snoozedUntil > now) {
            // “已记住”的词重新加入学习：取消静默，立即进入到期队列。
            db.progressDao().upsert(
                existingProgress.copy(
                    snoozedUntil = 0L,
                    dueAt = now,
                    updatedAt = now,
                    dirty = existingProgress.dirty || wordId > 0,
                ),
            )
            if (wordId > 0) enqueueProgress(wordId, now)
        }
    }

    /**
     * “已记住”（v0.3.0）：30 天内不再推送该词。
     * - progress：state=review、dueAt=snoozedUntil、snoozedUntil=snoozedUntil、lastReviewedAt=now
     *   （ease/intervalDays/repetitions/lapses 保持不变）；正 id 的词写 pending 进度同步；
     * - 若存在单词本条目（按 headword 或负 id 对应）：status=learning、snoozedUntil=snoozedUntil，
     *   并写入 pending 单词本同步（PATCH 带 snoozedUntil）。
     * 不计入当日 learned/reviewed/correct/wrong 统计。
     */
    suspend fun markRemembered(word: Word, now: Long = System.currentTimeMillis()): RememberOutcome {
        val snoozeUntil = SnoozePolicy.snoozeUntil(now)
        snoozeProgress(word.id, now, snoozeUntil)
        val wordbook = db.wordbookDao().findByWord(word.headword) ?: wordbookForNegativeId(word.id)
        if (wordbook != null) {
            db.wordbookDao().updateStatusAndSnooze(wordbook.id, WORDBOOK_STATUS_LEARNING, snoozeUntil, now)
            enqueueWordbookSnooze(wordbook.id, snoozeUntil, now)
        }
        return RememberOutcome(wordId = word.id, snoozeUntil = snoozeUntil, wordbookId = wordbook?.id)
    }

    /**
     * 单词本条目“已记住”的进度部分：若已有对应学习词（词库同名或单词本负 id 卡片）则一并 snooze 其进度；
     * 尚未加入学习的条目只需更新单词本 snooze（服务端按 wordbook.snoozed_until 过滤优先推送）。
     */
    suspend fun snoozeProgressForWordbook(
        item: WordbookItem,
        snoozeUntil: Long,
        now: Long = System.currentTimeMillis(),
    ) {
        val contentWord = db.wordDao().findByHeadword(item.word)
        val syntheticId = -item.id
        when {
            contentWord != null -> snoozeProgress(contentWord.id, now, snoozeUntil)
            db.progressDao().get(syntheticId) != null -> snoozeProgress(syntheticId, now, snoozeUntil)
            else -> Unit
        }
    }

    private suspend fun snoozeProgress(wordId: Long, now: Long, snoozeUntil: Long) {
        val existing = db.progressDao().get(wordId)?.toDomain()
        val current = existing?.toSrsState() ?: SrsState()
        val next = SnoozePolicy.snooze(current, now, snoozeUntil)
        val syncable = wordId > 0
        db.progressDao().upsert(
            next.toEntity(wordId = wordId, now = now, dirty = syncable, snoozedUntil = snoozeUntil),
        )
        if (syncable) enqueueProgress(wordId, now)
    }

    private suspend fun wordbookForNegativeId(wordId: Long): WordbookEntity? =
        if (wordId < 0) db.wordbookDao().get(-wordId) else null

    /** 单词本“已记住”待同步项：同一单词本的旧待同步项先清除，避免旧状态覆盖新静默时间。 */
    private suspend fun enqueueWordbookSnooze(wordbookId: Long, snoozeUntil: Long, now: Long) {
        val payload = SyncPlanner.wordbookPayload(
            id = wordbookId,
            status = WORDBOOK_STATUS_LEARNING,
            snoozedUntil = DateUtils.formatRfc3339(snoozeUntil),
        )
        val stale = db.pendingDao().getByType(PendingType.WORDBOOK)
            .filter { SyncPlanner.parseWordbookPayload(it.payloadJson)?.id == wordbookId }
            .map { it.id }
        if (stale.isNotEmpty()) db.pendingDao().deleteByIds(stale)
        db.pendingDao().insert(
            PendingEntity(type = PendingType.WORDBOOK, payloadJson = payload, createdAt = now),
        )
    }

    suspend fun enqueueProgress(wordId: Long, now: Long = System.currentTimeMillis()) {
        val payload = SyncPlanner.progressPayload(wordId)
        db.pendingDao().deleteByPayload(PendingType.PROGRESS, payload)
        db.pendingDao().insert(PendingEntity(type = PendingType.PROGRESS, payloadJson = payload, createdAt = now))
    }

    suspend fun enqueueCheckin(date: String, now: Long = System.currentTimeMillis()) {
        val payload = SyncPlanner.checkinPayload(date)
        db.pendingDao().deleteByPayload(PendingType.CHECKIN, payload)
        db.pendingDao().insert(PendingEntity(type = PendingType.CHECKIN, payloadJson = payload, createdAt = now))
    }

    companion object {
        const val WORDBOOK_PACK = "wordbook"
        /** 单词本“已记住”后的状态（与 WordbookViewModel.STATUS_LEARNING 一致）。 */
        const val WORDBOOK_STATUS_LEARNING = "learning"
    }
}
