package com.kesry.snowenglish.data.remote

import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.Serializable

// 说明：字段名与 docs/api.md 严格一致；全部带默认值以兼容服务端新增字段（Json ignoreUnknownKeys）。

@Serializable
data class ApiErrorEnvelope(val error: ApiErrorBody? = null)

@Serializable
data class ApiErrorBody(val code: String = "", val message: String = "")

// ── 认证与用户 ──────────────────────────────────────────────────────────

@Serializable
data class RegisterRequest(
    val username: String,
    val password: String,
    val displayName: String? = null,
)

@Serializable
data class LoginRequest(
    val username: String,
    val password: String,
)

/** v0.9.1：修改密码请求（POST /auth/change-password，需要 Bearer token）。 */
@Serializable
data class ChangePasswordRequest(
    val currentPassword: String,
    val newPassword: String,
)

@Serializable
data class UserStatsDto(
    val streak: Int = 0,
    val totalLearned: Int = 0,
    val dueToday: Int = 0,
)

@Serializable
data class UserDto(
    val id: Long = 0,
    val username: String = "",
    val displayName: String = "",
    val dailyGoal: Int = 20,
    val createdAt: String = "",
    val stats: UserStatsDto? = null,
)

@Serializable
data class AuthResponse(
    val token: String = "",
    val user: UserDto = UserDto(),
    /** 服务端注册模式为 approval 时为 true：账号已创建、等待管理员审核，此时没有 token。 */
    val pending: Boolean = false,
)

@Serializable
data class UpdateMeRequest(
    val displayName: String? = null,
    val dailyGoal: Int? = null,
)

// ── 内容 ────────────────────────────────────────────────────────────────

@Serializable
data class PackDto(
    val code: String = "",
    val name: String = "",
    val description: String = "",
    val level: String = "",
    val wordCount: Int = 0,
    val version: String = "",
    val updatedAt: String = "",
)

@Serializable
data class ManifestResponse(
    val packs: List<PackDto> = emptyList(),
    val grammarVersion: String = "",
    val grammarCount: Int = 0,
    val contentVersion: String = "",
    val serverVersion: String = "",
)

@Serializable
data class DefinitionDto(
    val pos: String = "",
    val meaning: String = "",
    val example: String = "",
    val exampleZh: String = "",
)

@Serializable
data class PhraseDto(
    val phrase: String = "",
    val meaning: String = "",
)

@Serializable
data class WordDto(
    val id: Long = 0,
    val packCode: String = "",
    val headword: String = "",
    val phoneticUk: String = "",
    val phoneticUs: String = "",
    val partOfSpeech: String = "",
    val definitions: List<DefinitionDto> = emptyList(),
    val phrases: List<PhraseDto> = emptyList(),
    val tags: List<String> = emptyList(),
    val difficulty: Int = 0,
    val audioUrl: String = "",
    val version: String = "",
    val updatedAt: String = "",
)

@Serializable
data class WordsResponse(
    val items: List<WordDto> = emptyList(),
    val nextCursor: String = "",
    val version: String = "",
)

@Serializable
data class GrammarSummaryDto(
    val id: Long = 0,
    val level: String = "",
    val title: String = "",
    val summary: String = "",
    val updatedAt: String = "",
)

@Serializable
data class GrammarListResponse(
    val items: List<GrammarSummaryDto> = emptyList(),
    val nextCursor: String = "",
    val version: String = "",
)

@Serializable
data class GrammarSectionDto(
    val heading: String = "",
    val body: String = "",
)

@Serializable
data class GrammarExampleDto(
    val en: String = "",
    val zh: String = "",
)

@Serializable
data class GrammarDetailDto(
    val id: Long = 0,
    val level: String = "",
    val title: String = "",
    val summary: String = "",
    val sections: List<GrammarSectionDto> = emptyList(),
    val examples: List<GrammarExampleDto> = emptyList(),
    val tips: List<String> = emptyList(),
    val updatedAt: String = "",
)

// ── 单词本 ──────────────────────────────────────────────────────────────

@Serializable
data class WordbookDto(
    val id: Long = 0,
    val clientId: String = "",
    val word: String = "",
    val translation: String = "",
    val phonetic: String = "",
    val context: String = "",
    val sourceUrl: String = "",
    val source: String = "",
    val status: String = "new",
    val createdAt: String = "",
    val updatedAt: String = "",
    /** v0.3.0：该词出现的句子数（服务端统计，仅展示用）。 */
    val frequency: Int = 0,
    /** v0.3.0：已记住后的静默截止时间（RFC3339 或 null）。 */
    val snoozedUntil: String? = null,
)

@Serializable
data class WordbookListResponse(
    val items: List<WordbookDto> = emptyList(),
    val nextCursor: String = "",
)

@Serializable
data class UpdateWordbookRequest(
    val status: String,
    /**
     * v0.3.0：RFC3339；为 null 时不发送该字段（Json explicitNulls=false）。
     * v0.9.1：传 JsonNull 时显式发送 "snoozedUntil": null，用于清除“已记住”的静默。
     */
    val snoozedUntil: JsonElement? = null,
)

// ── 学习进度 ────────────────────────────────────────────────────────────

@Serializable
data class ProgressSyncItem(
    val wordId: Long,
    val state: String,
    val dueAt: String,
    val intervalDays: Double,
    val ease: Double,
    val repetitions: Int,
    val lapses: Int,
    val lastReviewedAt: String,
    /** v0.3.0：已记住后的静默截止时间（RFC3339）；未 snooze 时为 null（不发送）。 */
    val snoozedUntil: String? = null,
)

@Serializable
data class ProgressSyncRequest(val items: List<ProgressSyncItem>)

@Serializable
data class ProgressSyncResponse(
    val accepted: Int = 0,
    val updatedAt: String = "",
)

/**
 * v0.9.1：GET /progress 返回的单条进度。与 [ProgressSyncItem]（上传用）不同，
 * 服务端对从未复习过的词返回 `lastReviewedAt: null`，且每条带 `updatedAt`，因此单独定义响应 DTO。
 */
@Serializable
data class ProgressDto(
    val wordId: Long = 0,
    val state: String = "",
    val dueAt: String = "",
    val intervalDays: Double = 0.0,
    val ease: Double = 0.0,
    val repetitions: Int = 0,
    val lapses: Int = 0,
    val lastReviewedAt: String? = null,
    val snoozedUntil: String? = null,
    val updatedAt: String = "",
)

@Serializable
data class ProgressListResponse(
    val items: List<ProgressDto> = emptyList(),
    val nextCursor: String = "",
)

// ── 打卡与统计 ──────────────────────────────────────────────────────────

@Serializable
data class CheckinRequest(
    val date: String,
    val learnedCount: Int,
    val reviewedCount: Int,
    val correctCount: Int,
    val wrongCount: Int,
    val durationSec: Int,
)

@Serializable
data class CheckinDto(
    val date: String = "",
    val learnedCount: Int = 0,
    val reviewedCount: Int = 0,
    val correctCount: Int = 0,
    val wrongCount: Int = 0,
    val durationSec: Int = 0,
    val goalMet: Boolean = false,
)

@Serializable
data class CheckinResponse(
    val checkin: CheckinDto = CheckinDto(),
    val streak: Int = 0,
)

@Serializable
data class DayStatsDto(
    val date: String = "",
    val learned: Int = 0,
    val reviewed: Int = 0,
    val correct: Int = 0,
    val wrong: Int = 0,
    val durationSec: Int = 0,
    val goalMet: Boolean = false,
)

@Serializable
data class StatsSummaryDto(
    val streak: Int = 0,
    val longestStreak: Int = 0,
    val totalLearned: Int = 0,
    val masteredCount: Int = 0,
    val today: DayStatsDto = DayStatsDto(),
    val last7Days: List<DayStatsDto> = emptyList(),
)

// ── 更多例句（v0.2.0，见 docs/design/passage-analysis.md 第 2 节） ──────

@Serializable
data class ExampleGrammarDto(
    val code: String = "",
    val label: String = "",
    val explanation: String = "",
    val evidence: String = "",
)

@Serializable
data class SentenceExampleDto(
    val sentenceId: Long = 0,
    val passageId: Long = 0,
    val text: String = "",
    val translation: String = "",
    val grammar: List<ExampleGrammarDto> = emptyList(),
    val sourceUrl: String = "",
    /** v0.3.0：该句重复出现次数（服务端按次数降序返回）。 */
    val occurrences: Int = 0,
    val createdAt: String = "",
)

@Serializable
data class ExamplesResponse(
    val items: List<SentenceExampleDto> = emptyList(),
)

// ── 优先推送（v0.3.0，GET /priority） ──────────────────────────────────

@Serializable
data class PriorityWordDto(
    val word: String = "",
    /** 词库 words 中 headword 匹配的最小 id（无则 null）。 */
    val wordId: Long? = null,
    /** 用户单词本条目 id（无则 null）。 */
    val wordbookId: Long? = null,
    val translation: String = "",
    val phonetic: String = "",
    val partOfSpeech: String = "",
    val occurrences: Int = 0,
    val sentenceCount: Int = 0,
    val lastSeenAt: String = "",
)

@Serializable
data class PrioritySentenceDto(
    val text: String = "",
    val translation: String = "",
    val occurrences: Int = 0,
    val grammar: List<ExampleGrammarDto> = emptyList(),
    val lastSeenAt: String = "",
)

@Serializable
data class PriorityResponse(
    val words: List<PriorityWordDto> = emptyList(),
    val sentences: List<PrioritySentenceDto> = emptyList(),
)

// ── 知识资料（v0.9.0，GET /knowledge、GET /knowledge/{id}/sentences） ───
// 字段见 docs/design/knowledge-import.md 第 6 节与 docs/api.md 7.5。

@Serializable
data class KnowledgeImportDto(
    val id: Long = 0,
    val title: String = "",
    val level: String = "",
    val domain: String = "",
    val description: String = "",
    val packCode: String = "",
    val sentenceCount: Int = 0,
    val shortCount: Int = 0,
    val longCount: Int = 0,
    val hardCount: Int = 0,
    val wordCount: Int = 0,
    val version: String = "",
    val updatedAt: String = "",
    val publishedAt: String = "",
)

@Serializable
data class KnowledgeSentenceDto(
    val id: Long = 0,
    val position: Int = 0,
    val text: String = "",
    val translation: String = "",
    val kind: String = "",
    val wordCount: Int = 0,
    /** 语法标签：复用例句的语法结构（code/label/explanation/evidence）。 */
    val grammar: List<ExampleGrammarDto> = emptyList(),
    /** 内容词 lemma 列表。 */
    val words: List<String> = emptyList(),
)

@Serializable
data class KnowledgeListResponse(
    val items: List<KnowledgeImportDto> = emptyList(),
    val nextCursor: String = "",
)

@Serializable
data class KnowledgeSentencesResponse(
    val items: List<KnowledgeSentenceDto> = emptyList(),
    val nextCursor: String = "",
)
