package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.PendingEntity
import com.kesry.snowenglish.data.local.WordEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.DefinitionDto
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.model.StudyProgress
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.Rating
import com.kesry.snowenglish.domain.srs.SrsScheduler
import com.kesry.snowenglish.domain.srs.SrsState
import com.kesry.snowenglish.domain.stats.GoalCalculator
import com.kesry.snowenglish.sync.PendingType
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.DateUtils
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.encodeToString

/** 学习会话模式：自动（到期优先 + 新词）、只复习、只学新词。 */
enum class SessionMode { AUTO, REVIEW, NEW_ONLY }

data class ReviewOutcome(
    val wasNew: Boolean,
    val correct: Boolean,
    val state: SrsState,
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
     * 生成会话队列：到期复习词（dueAt <= now，按到期时间升序）在前，
     * 新词在后（数量受每日目标剩余额度限制）。
     */
    suspend fun buildSession(mode: SessionMode, now: Long = System.currentTimeMillis()): List<Word> {
        val due = if (mode == SessionMode.NEW_ONLY) emptyList() else dueWords(limit = 100, now = now)
        val newLimit = if (mode == SessionMode.REVIEW) {
            0
        } else {
            val today = todayStats(now)
            val goal = prefs.current().dailyGoal
            GoalCalculator.newToLearn(availableNewCount(), today.learned, goal)
        }
        val new = newWords(newLimit)
        return (due + new).distinctBy { it.id }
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
            durationSec = today.durationSec + durationSec.coerceAtLeast(0),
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
     * 已有进度不会被重置。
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
        if (db.progressDao().get(wordId) == null) {
            db.progressDao().upsert(SrsState(state = CardState.NEW).toEntity(wordId = wordId, now = now, dirty = wordId > 0))
        }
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
    }
}
