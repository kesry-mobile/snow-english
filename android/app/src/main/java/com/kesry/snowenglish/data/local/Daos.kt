package com.kesry.snowenglish.data.local

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Upsert
import kotlinx.coroutines.flow.Flow

@Dao
interface PackDao {
    @Query("SELECT * FROM packs ORDER BY code")
    fun observeAll(): Flow<List<PackEntity>>

    @Query("SELECT * FROM packs ORDER BY code")
    suspend fun getAll(): List<PackEntity>

    @Query("SELECT * FROM packs WHERE code = :code")
    suspend fun get(code: String): PackEntity?

    @Upsert
    suspend fun upsertAll(packs: List<PackEntity>)

    @Upsert
    suspend fun upsert(pack: PackEntity)

    @Query("DELETE FROM packs")
    suspend fun clear()
}

@Dao
interface WordDao {
    @Query("SELECT * FROM words WHERE packCode = :packCode ORDER BY id")
    fun observeByPack(packCode: String): Flow<List<WordEntity>>

    @Query("SELECT * FROM words ORDER BY id")
    fun observeAll(): Flow<List<WordEntity>>

    @Query("SELECT * FROM words ORDER BY id")
    suspend fun getAll(): List<WordEntity>

    @Query("SELECT * FROM words WHERE id = :id")
    suspend fun get(id: Long): WordEntity?

    @Query("SELECT * FROM words WHERE id IN (:ids)")
    suspend fun getByIds(ids: List<Long>): List<WordEntity>

    @Query("SELECT * FROM words WHERE LOWER(headword) = LOWER(:headword) ORDER BY id LIMIT 1")
    suspend fun findByHeadword(headword: String): WordEntity?

    @Query("SELECT COUNT(*) FROM words WHERE packCode = :packCode")
    suspend fun countByPack(packCode: String): Int

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertAll(words: List<WordEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(word: WordEntity)

    @Query("DELETE FROM words WHERE packCode = :packCode")
    suspend fun deleteByPack(packCode: String)

    /**
     * 待学新词：进度为 new 的单词（例如从单词本“加入学习”的词，不限词库包），
     * 加上当前词库包内尚无进度记录的单词。
     */
    @Query(
        """
        SELECT w.* FROM words w
        LEFT JOIN progress p ON p.wordId = w.id
        WHERE (p.wordId IS NOT NULL AND p.state = 'new')
           OR (w.packCode = :packCode AND p.wordId IS NULL)
        ORDER BY CASE WHEN p.wordId IS NOT NULL THEN 0 ELSE 1 END, w.id ASC
        LIMIT :limit
        """,
    )
    suspend fun getNewWords(packCode: String, limit: Int): List<WordEntity>

    @Query(
        """
        SELECT COUNT(*) FROM words w
        LEFT JOIN progress p ON p.wordId = w.id
        WHERE (p.wordId IS NOT NULL AND p.state = 'new')
           OR (w.packCode = :packCode AND p.wordId IS NULL)
        """,
    )
    suspend fun countNewWords(packCode: String): Int

    /** 所有已到期的复习词（不含 new，且不在“已记住”静默期内），按到期时间升序。 */
    @Query(
        """
        SELECT w.* FROM words w
        INNER JOIN progress p ON p.wordId = w.id
        WHERE p.state != 'new' AND p.dueAt <= :now AND p.snoozedUntil <= :now
        ORDER BY p.dueAt ASC, w.id ASC
        LIMIT :limit
        """,
    )
    suspend fun getDueWords(now: Long, limit: Int): List<WordEntity>

    /** 已学习过的单词（用于测验出题），按最近复习时间倒序。 */
    @Query(
        """
        SELECT w.* FROM words w
        INNER JOIN progress p ON p.wordId = w.id
        WHERE p.state != 'new' AND p.lastReviewedAt > 0
        ORDER BY p.lastReviewedAt DESC, w.id ASC
        LIMIT :limit
        """,
    )
    suspend fun getLearnedWords(limit: Int): List<WordEntity>

    @Query("DELETE FROM words")
    suspend fun clear()
}

@Dao
interface GrammarDao {
    @Query("SELECT * FROM grammar ORDER BY level, id")
    fun observeAll(): Flow<List<GrammarEntity>>

    @Query("SELECT * FROM grammar WHERE id = :id")
    fun observe(id: Long): Flow<GrammarEntity?>

    @Query("SELECT * FROM grammar WHERE id = :id")
    suspend fun get(id: Long): GrammarEntity?

    @Query("SELECT * FROM grammar ORDER BY id")
    suspend fun getAll(): List<GrammarEntity>

    @Query("SELECT * FROM grammar WHERE detailLoaded = 0 ORDER BY id LIMIT :limit")
    suspend fun getWithoutDetail(limit: Int): List<GrammarEntity>

    @Upsert
    suspend fun upsertAll(items: List<GrammarEntity>)

    @Upsert
    suspend fun upsert(item: GrammarEntity)

    @Query("DELETE FROM grammar")
    suspend fun clear()
}

@Dao
interface ProgressDao {
    @Query("SELECT * FROM progress")
    fun observeAll(): Flow<List<ProgressEntity>>

    @Query("SELECT * FROM progress WHERE wordId = :wordId")
    suspend fun get(wordId: Long): ProgressEntity?

    @Query("SELECT * FROM progress WHERE wordId = :wordId")
    fun observe(wordId: Long): Flow<ProgressEntity?>

    @Upsert
    suspend fun upsert(progress: ProgressEntity)

    @Upsert
    suspend fun upsertAll(items: List<ProgressEntity>)

    @Query("SELECT * FROM progress WHERE dirty = 1 ORDER BY wordId ASC LIMIT :limit")
    suspend fun getDirty(limit: Int): List<ProgressEntity>

    @Query("UPDATE progress SET dirty = 0 WHERE wordId IN (:wordIds)")
    suspend fun markClean(wordIds: List<Long>)

    /**
     * v0.9.1：仅当该行仍是上传时的版本（updatedAt 未变，即上传期间没有被再次复习）才清除 dirty，
      * 避免把上传期间产生的新状态误标为已同步而丢失更新。
     */
    @Query("UPDATE progress SET dirty = 0 WHERE wordId = :wordId AND updatedAt = :updatedAt")
    suspend fun markCleanIfUnchanged(wordId: Long, updatedAt: Long)

    @Query("SELECT COUNT(*) FROM progress WHERE state = 'mastered'")
    fun observeMasteredCount(): Flow<Int>

    @Query("DELETE FROM progress")
    suspend fun clear()
}

@Dao
interface WordbookDao {
    @Query("SELECT * FROM wordbook ORDER BY updatedAt DESC, id DESC")
    fun observeAll(): Flow<List<WordbookEntity>>

    @Query("SELECT * FROM wordbook WHERE id = :id")
    suspend fun get(id: Long): WordbookEntity?

    @Query("SELECT * FROM wordbook WHERE LOWER(word) = LOWER(:word) ORDER BY id ASC LIMIT 1")
    suspend fun findByWord(word: String): WordbookEntity?

    @Upsert
    suspend fun upsertAll(items: List<WordbookEntity>)

    @Upsert
    suspend fun upsert(item: WordbookEntity)

    @Query("UPDATE wordbook SET status = :status, updatedAt = :updatedAt WHERE id = :id")
    suspend fun updateStatus(id: Long, status: String, updatedAt: Long)

    /** “已记住”：同时更新状态与静默截止时间。 */
    @Query("UPDATE wordbook SET status = :status, snoozedUntil = :snoozedUntil, updatedAt = :updatedAt WHERE id = :id")
    suspend fun updateStatusAndSnooze(id: Long, status: String, snoozedUntil: Long, updatedAt: Long)

    @Query("DELETE FROM wordbook")
    suspend fun clear()
}

@Dao
interface DailyStatsDao {
    @Query("SELECT * FROM daily_stats ORDER BY date DESC")
    fun observeAll(): Flow<List<DailyStatsEntity>>

    @Query("SELECT * FROM daily_stats WHERE date = :date")
    suspend fun get(date: String): DailyStatsEntity?

    @Upsert
    suspend fun upsert(stats: DailyStatsEntity)

    @Upsert
    suspend fun upsertAll(items: List<DailyStatsEntity>)

    @Query("DELETE FROM daily_stats")
    suspend fun clear()
}

@Dao
interface PendingDao {
    @Insert
    suspend fun insert(item: PendingEntity): Long

    @Query("SELECT * FROM pending_sync ORDER BY id ASC")
    suspend fun getAll(): List<PendingEntity>

    @Query("SELECT * FROM pending_sync WHERE type = :type ORDER BY id ASC")
    suspend fun getByType(type: String): List<PendingEntity>

    @Query("DELETE FROM pending_sync WHERE id IN (:ids)")
    suspend fun deleteByIds(ids: List<Long>)

    @Query("DELETE FROM pending_sync WHERE type = :type AND payloadJson = :payloadJson")
    suspend fun deleteByPayload(type: String, payloadJson: String)

    @Query("SELECT COUNT(*) FROM pending_sync")
    fun observeCount(): Flow<Int>

    @Query("DELETE FROM pending_sync")
    suspend fun clear()
}

@Dao
interface MetaDao {
    @Query("SELECT value FROM meta WHERE `key` = :key")
    suspend fun get(key: String): String?

    @Query("SELECT value FROM meta WHERE `key` = :key")
    fun observe(key: String): Flow<String?>

    @Upsert
    suspend fun put(entry: MetaEntity)

    @Query("DELETE FROM meta WHERE `key` = :key")
    suspend fun remove(key: String)

    @Query("DELETE FROM meta")
    suspend fun clear()
}

/** 更多例句缓存 DAO：按单词读取（时间倒序），网络拉取成功后整词替换。 */
@Dao
interface SentenceExampleDao {
    @Query(
        """
        SELECT * FROM sentence_examples
        WHERE word = :word
        ORDER BY occurrences DESC, createdAt DESC, sentenceId DESC
        LIMIT :limit
        """,
    )
    fun observeByWord(word: String, limit: Int): Flow<List<SentenceExampleEntity>>

    @Query(
        """
        SELECT * FROM sentence_examples
        WHERE word = :word
        ORDER BY occurrences DESC, createdAt DESC, sentenceId DESC
        LIMIT :limit
        """,
    )
    suspend fun getByWord(word: String, limit: Int): List<SentenceExampleEntity>

    @Upsert
    suspend fun upsertAll(items: List<SentenceExampleEntity>)

    @Query("DELETE FROM sentence_examples WHERE word = :word")
    suspend fun deleteByWord(word: String)

    @Query("DELETE FROM sentence_examples")
    suspend fun clear()
}
