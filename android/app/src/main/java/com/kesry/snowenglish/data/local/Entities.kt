package com.kesry.snowenglish.data.local

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

/** 词库包（含本地下载状态）。 */
@Entity(tableName = "packs")
data class PackEntity(
    @PrimaryKey val code: String,
    val name: String,
    val description: String,
    val level: String,
    val wordCount: Int,
    val version: String,
    val updatedAt: Long,
    val downloadedVersion: String = "",
    val downloadedAt: Long = 0L,
    val downloadedCount: Int = 0,
)

/** 单词（释义/短语/标签以 JSON 文本存储）。 */
@Entity(tableName = "words")
data class WordEntity(
    @PrimaryKey val id: Long,
    val packCode: String,
    val headword: String,
    val phoneticUk: String,
    val phoneticUs: String,
    val partOfSpeech: String,
    val definitionsJson: String,
    val phrasesJson: String,
    val tagsJson: String,
    val difficulty: Int,
    val audioUrl: String,
    val version: String,
    val updatedAt: Long,
)

/** 语法点（列表字段与详情字段合并存一行，detailLoaded 标记详情是否已拉取）。 */
@Entity(tableName = "grammar")
data class GrammarEntity(
    @PrimaryKey val id: Long,
    val level: String,
    val title: String,
    val summary: String,
    val sectionsJson: String,
    val examplesJson: String,
    val tipsJson: String,
    val updatedAt: Long,
    val detailLoaded: Boolean,
)

/** 单词 SRS 进度；dirty=true 表示本地有未上传的变更。 */
@Entity(tableName = "progress")
data class ProgressEntity(
    @PrimaryKey val wordId: Long,
    val state: String,
    val ease: Double,
    val intervalDays: Double,
    val repetitions: Int,
    val lapses: Int,
    val dueAt: Long,
    val lastReviewedAt: Long,
    val updatedAt: Long,
    val dirty: Boolean,
    /** v0.3.0：已记住后的静默截止时间（0 表示未 snooze）。 */
    @ColumnInfo(defaultValue = "0") val snoozedUntil: Long = 0L,
)

/** 服务端同步来的单词本条目。 */
@Entity(tableName = "wordbook")
data class WordbookEntity(
    @PrimaryKey val id: Long,
    val clientId: String,
    val word: String,
    val translation: String,
    val phonetic: String,
    val context: String,
    val sourceUrl: String,
    val source: String,
    val status: String,
    val createdAt: Long,
    val updatedAt: Long,
    /** v0.3.0：已记住后的静默截止时间（0 表示未 snooze）。 */
    @ColumnInfo(defaultValue = "0") val snoozedUntil: Long = 0L,
)

/** 每日学习统计（date 为用户本地日期 yyyy-MM-dd）。 */
@Entity(tableName = "daily_stats")
data class DailyStatsEntity(
    @PrimaryKey val date: String,
    val learned: Int,
    val reviewed: Int,
    val correct: Int,
    val wrong: Int,
    val durationSec: Int,
    val goalMet: Boolean,
)

/** 待同步队列。 */
@Entity(tableName = "pending_sync")
data class PendingEntity(
    @PrimaryKey(autoGenerate = true) val id: Long = 0,
    val type: String,
    val payloadJson: String,
    val createdAt: Long,
    val attempts: Int = 0,
)

/** 键值元数据：contentVersion、grammarVersion、lastSyncAt、streak 等。 */
@Entity(tableName = "meta")
data class MetaEntity(
    @PrimaryKey val key: String,
    val value: String,
)

/**
 * 单词“更多例句”本地缓存（v0.2.0）。
 * 主键 (word, sentenceId)：word 为小写归一化后的查询词；grammar 以 JSON 数组存储。
 */
@Entity(tableName = "sentence_examples", primaryKeys = ["word", "sentenceId"])
data class SentenceExampleEntity(
    val word: String,
    val sentenceId: Long,
    val passageId: Long,
    val text: String,
    val translation: String,
    val grammarJson: String,
    val sourceUrl: String,
    val createdAt: Long,
    val updatedAt: Long,
    /** v0.3.0：该句重复出现次数（服务端按次数降序返回）。 */
    @ColumnInfo(defaultValue = "0") val occurrences: Int = 0,
)
