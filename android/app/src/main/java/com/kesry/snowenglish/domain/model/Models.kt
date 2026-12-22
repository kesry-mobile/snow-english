package com.kesry.snowenglish.domain.model

import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.SrsState

data class Definition(
    val pos: String = "",
    val meaning: String = "",
    val example: String = "",
    val exampleZh: String = "",
)

data class Phrase(
    val phrase: String = "",
    val meaning: String = "",
)

data class Word(
    val id: Long,
    val packCode: String,
    val headword: String,
    val phoneticUk: String = "",
    val phoneticUs: String = "",
    val partOfSpeech: String = "",
    val definitions: List<Definition> = emptyList(),
    val phrases: List<Phrase> = emptyList(),
    val tags: List<String> = emptyList(),
    val difficulty: Int = 0,
    val audioUrl: String = "",
    val version: String = "",
    val updatedAt: Long = 0L,
) {
    val phonetic: String get() = phoneticUk.ifBlank { phoneticUs }

    /** 全部中文释义拼接，用于选项与列表展示。 */
    val meaning: String get() = definitions.map { it.meaning.trim() }.filter { it.isNotEmpty() }.joinToString("；")

    val primaryDefinition: Definition?
        get() = definitions.firstOrNull { it.example.isNotBlank() } ?: definitions.firstOrNull()
}

data class PackInfo(
    val code: String,
    val name: String,
    val description: String,
    val level: String,
    val wordCount: Int,
    val version: String,
    val updatedAt: Long,
    val downloadedVersion: String = "",
    val downloadedAt: Long = 0L,
    val downloadedCount: Int = 0,
) {
    val isDownloaded: Boolean get() = downloadedVersion.isNotBlank()
    val hasUpdate: Boolean get() = isDownloaded && version.isNotBlank() && downloadedVersion != version
}

data class GrammarSection(val heading: String = "", val body: String = "")

data class GrammarExample(val en: String = "", val zh: String = "")

data class GrammarPoint(
    val id: Long,
    val level: String,
    val title: String,
    val summary: String,
    val sections: List<GrammarSection> = emptyList(),
    val examples: List<GrammarExample> = emptyList(),
    val tips: List<String> = emptyList(),
    val updatedAt: Long = 0L,
    val detailLoaded: Boolean = false,
)

data class StudyProgress(
    val wordId: Long,
    val state: CardState,
    val ease: Double,
    val intervalDays: Double,
    val repetitions: Int,
    val lapses: Int,
    val dueAt: Long,
    val lastReviewedAt: Long,
    val updatedAt: Long,
    val dirty: Boolean,
    /** v0.3.0：已记住后的静默截止时间（0 表示未 snooze）。 */
    val snoozedUntil: Long = 0L,
) {
    fun toSrsState(): SrsState = SrsState(
        state = state,
        ease = ease,
        intervalDays = intervalDays,
        repetitions = repetitions,
        lapses = lapses,
        dueAt = dueAt,
        lastReviewedAt = lastReviewedAt,
    )

    val isDue: Boolean
        get() = state != CardState.NEW && dueAt <= System.currentTimeMillis() &&
            snoozedUntil <= System.currentTimeMillis()
}

data class WordbookItem(
    val id: Long,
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
    val snoozedUntil: Long = 0L,
)

data class DailyStats(
    val date: String,
    val learned: Int = 0,
    val reviewed: Int = 0,
    val correct: Int = 0,
    val wrong: Int = 0,
    val durationSec: Int = 0,
    val goalMet: Boolean = false,
) {
    val total: Int get() = learned + reviewed

    companion object {
        fun empty(date: String): DailyStats = DailyStats(date = date)
    }
}

data class StatsDashboard(
    val streak: Int = 0,
    val longestStreak: Int = 0,
    val totalLearned: Int = 0,
    val masteredCount: Int = 0,
    val today: DailyStats = DailyStats.empty(""),
    val last7Days: List<DailyStats> = emptyList(),
)

data class UserInfo(
    val id: Long = 0,
    val username: String = "",
    val displayName: String = "",
    val dailyGoal: Int = 20,
    val streak: Int = 0,
    val totalLearned: Int = 0,
    val dueToday: Int = 0,
)

/** 例句中识别出的语法点（来自服务端分析结果）。 */
data class ExampleGrammar(
    val code: String = "",
    val label: String = "",
    val explanation: String = "",
    val evidence: String = "",
) {
    /** 卡片上展示的标签文字：优先中文 label，缺失时回退 code。 */
    val displayLabel: String get() = label.ifBlank { code }
}

/** 服务端保存的句子例句（“更多例句”），按时间倒序展示。 */
data class SentenceExample(
    val sentenceId: Long,
    val passageId: Long = 0L,
    val text: String,
    val translation: String = "",
    val grammar: List<ExampleGrammar> = emptyList(),
    val sourceUrl: String = "",
    val createdAt: Long = 0L,
    /** v0.3.0：该句重复出现次数（服务端按次数降序返回）。 */
    val occurrences: Int = 0,
)

/** 优先推送的单词（GET /priority；服务端已按出现次数排序并过滤 mastered / snoozed / 未到期复习词）。 */
data class PriorityWord(
    val word: String,
    val wordId: Long? = null,
    val wordbookId: Long? = null,
    val translation: String = "",
    val phonetic: String = "",
    val partOfSpeech: String = "",
    val occurrences: Int = 0,
    val sentenceCount: Int = 0,
    val lastSeenAt: Long = 0L,
)

/** 高频句子（首页“高频句子”卡片与优先推送）。 */
data class PrioritySentence(
    val text: String,
    val translation: String = "",
    val occurrences: Int = 0,
    val grammar: List<ExampleGrammar> = emptyList(),
    val lastSeenAt: Long = 0L,
)

data class PriorityFeed(
    val words: List<PriorityWord> = emptyList(),
    val sentences: List<PrioritySentence> = emptyList(),
) {
    companion object {
        val EMPTY: PriorityFeed = PriorityFeed()
    }
}
