package com.kesry.snowenglish.data.remote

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
)

@Serializable
data class WordbookListResponse(
    val items: List<WordbookDto> = emptyList(),
    val nextCursor: String = "",
)

@Serializable
data class UpdateWordbookRequest(val status: String)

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
)

@Serializable
data class ProgressSyncRequest(val items: List<ProgressSyncItem>)

@Serializable
data class ProgressSyncResponse(
    val accepted: Int = 0,
    val updatedAt: String = "",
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
    val createdAt: String = "",
)

@Serializable
data class ExamplesResponse(
    val items: List<SentenceExampleDto> = emptyList(),
)
