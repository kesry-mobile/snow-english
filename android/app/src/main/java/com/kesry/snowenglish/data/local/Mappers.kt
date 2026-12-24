package com.kesry.snowenglish.data.local

import com.kesry.snowenglish.data.remote.DefinitionDto
import com.kesry.snowenglish.data.remote.ExampleGrammarDto
import com.kesry.snowenglish.data.remote.GrammarDetailDto
import com.kesry.snowenglish.data.remote.GrammarExampleDto
import com.kesry.snowenglish.data.remote.GrammarSectionDto
import com.kesry.snowenglish.data.remote.GrammarSummaryDto
import com.kesry.snowenglish.data.remote.PackDto
import com.kesry.snowenglish.data.remote.PhraseDto
import com.kesry.snowenglish.data.remote.ProgressDto
import com.kesry.snowenglish.data.remote.PriorityResponse
import com.kesry.snowenglish.data.remote.PrioritySentenceDto
import com.kesry.snowenglish.data.remote.PriorityWordDto
import com.kesry.snowenglish.data.remote.SentenceExampleDto
import com.kesry.snowenglish.data.remote.WordDto
import com.kesry.snowenglish.data.remote.WordbookDto
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.model.Definition
import com.kesry.snowenglish.domain.model.ExampleGrammar
import com.kesry.snowenglish.domain.model.GrammarExample
import com.kesry.snowenglish.domain.model.GrammarPoint
import com.kesry.snowenglish.domain.model.GrammarSection
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.domain.model.Phrase
import com.kesry.snowenglish.domain.model.PriorityFeed
import com.kesry.snowenglish.domain.model.PrioritySentence
import com.kesry.snowenglish.domain.model.PriorityWord
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.domain.model.StudyProgress
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.SrsState
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.DateUtils
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString

// ── 词库包 ──────────────────────────────────────────────────────────────

fun PackDto.toEntity(existing: PackEntity? = null): PackEntity = PackEntity(
    code = code,
    name = name,
    description = description,
    level = level,
    wordCount = wordCount,
    version = version,
    updatedAt = DateUtils.parseRfc3339(updatedAt),
    downloadedVersion = existing?.downloadedVersion.orEmpty(),
    downloadedAt = existing?.downloadedAt ?: 0L,
    downloadedCount = existing?.downloadedCount ?: 0,
)

fun PackEntity.toDomain(): PackInfo = PackInfo(
    code = code,
    name = name,
    description = description,
    level = level,
    wordCount = wordCount,
    version = version,
    updatedAt = updatedAt,
    downloadedVersion = downloadedVersion,
    downloadedAt = downloadedAt,
    downloadedCount = downloadedCount,
)

// ── 单词 ────────────────────────────────────────────────────────────────

fun WordDto.toEntity(): WordEntity = WordEntity(
    id = id,
    packCode = packCode,
    headword = headword,
    phoneticUk = phoneticUk,
    phoneticUs = phoneticUs,
    partOfSpeech = partOfSpeech,
    definitionsJson = AppJson.instance.encodeToString(definitions),
    phrasesJson = AppJson.instance.encodeToString(phrases),
    tagsJson = AppJson.instance.encodeToString(tags),
    difficulty = difficulty,
    audioUrl = audioUrl,
    version = version,
    updatedAt = DateUtils.parseRfc3339(updatedAt),
)

fun WordEntity.toDomain(): Word = Word(
    id = id,
    packCode = packCode,
    headword = headword,
    phoneticUk = phoneticUk,
    phoneticUs = phoneticUs,
    partOfSpeech = partOfSpeech,
    definitions = decodeDefinitions(definitionsJson),
    phrases = decodePhrases(phrasesJson),
    tags = decodeTags(tagsJson),
    difficulty = difficulty,
    audioUrl = audioUrl,
    version = version,
    updatedAt = updatedAt,
)

private fun decodeDefinitions(json: String): List<Definition> = runCatching {
    AppJson.instance.decodeFromString<List<DefinitionDto>>(json)
}.getOrDefault(emptyList()).map { Definition(it.pos, it.meaning, it.example, it.exampleZh) }

private fun decodePhrases(json: String): List<Phrase> = runCatching {
    AppJson.instance.decodeFromString<List<PhraseDto>>(json)
}.getOrDefault(emptyList()).map { Phrase(it.phrase, it.meaning) }

private fun decodeTags(json: String): List<String> = runCatching {
    AppJson.instance.decodeFromString<List<String>>(json)
}.getOrDefault(emptyList())

// ── 语法 ────────────────────────────────────────────────────────────────

fun GrammarSummaryDto.toEntity(existing: GrammarEntity?): GrammarEntity {
    val updatedAtMs = DateUtils.parseRfc3339(updatedAt)
    val sameVersion = existing != null &&
        existing.updatedAt == updatedAtMs &&
        existing.title == title &&
        existing.summary == summary
    return GrammarEntity(
        id = id,
        level = level,
        title = title,
        summary = summary,
        sectionsJson = if (sameVersion) existing!!.sectionsJson else "[]",
        examplesJson = if (sameVersion) existing!!.examplesJson else "[]",
        tipsJson = if (sameVersion) existing!!.tipsJson else "[]",
        updatedAt = updatedAtMs,
        detailLoaded = sameVersion && existing!!.detailLoaded,
    )
}

fun GrammarDetailDto.toEntity(): GrammarEntity = GrammarEntity(
    id = id,
    level = level,
    title = title,
    summary = summary,
    sectionsJson = AppJson.instance.encodeToString(sections),
    examplesJson = AppJson.instance.encodeToString(examples),
    tipsJson = AppJson.instance.encodeToString(tips),
    updatedAt = DateUtils.parseRfc3339(updatedAt),
    detailLoaded = true,
)

fun GrammarEntity.toDomain(): GrammarPoint = GrammarPoint(
    id = id,
    level = level,
    title = title,
    summary = summary,
    sections = runCatching {
        AppJson.instance.decodeFromString<List<GrammarSectionDto>>(sectionsJson)
    }.getOrDefault(emptyList()).map { GrammarSection(it.heading, it.body) },
    examples = runCatching {
        AppJson.instance.decodeFromString<List<GrammarExampleDto>>(examplesJson)
    }.getOrDefault(emptyList()).map { GrammarExample(it.en, it.zh) },
    tips = runCatching {
        AppJson.instance.decodeFromString<List<String>>(tipsJson)
    }.getOrDefault(emptyList()),
    updatedAt = updatedAt,
    detailLoaded = detailLoaded,
)

// ── 进度 ────────────────────────────────────────────────────────────────

fun ProgressEntity.toDomain(): StudyProgress = StudyProgress(
    wordId = wordId,
    state = CardState.fromApi(state),
    ease = ease,
    intervalDays = intervalDays,
    repetitions = repetitions,
    lapses = lapses,
    dueAt = dueAt,
    lastReviewedAt = lastReviewedAt,
    updatedAt = updatedAt,
    dirty = dirty,
    snoozedUntil = snoozedUntil,
)

fun SrsState.toEntity(
    wordId: Long,
    now: Long,
    dirty: Boolean,
    snoozedUntil: Long = 0L,
): ProgressEntity = ProgressEntity(
    wordId = wordId,
    state = state.apiValue,
    ease = ease,
    intervalDays = intervalDays,
    repetitions = repetitions,
    lapses = lapses,
    dueAt = dueAt,
    lastReviewedAt = lastReviewedAt,
    updatedAt = now,
    dirty = dirty,
    snoozedUntil = snoozedUntil,
)

/**
 * v0.9.1：GET /progress 的服务端行 → 本地进度。写入的行一律 dirty=false（已与服务端一致）；
 * 时间字段解析失败时为 0。
 */
fun ProgressDto.toEntity(): ProgressEntity = ProgressEntity(
    wordId = wordId,
    state = state,
    ease = ease,
    intervalDays = intervalDays,
    repetitions = repetitions,
    lapses = lapses,
    dueAt = DateUtils.parseRfc3339(dueAt),
    lastReviewedAt = DateUtils.parseRfc3339(lastReviewedAt),
    updatedAt = DateUtils.parseRfc3339(updatedAt),
    dirty = false,
    snoozedUntil = DateUtils.parseRfc3339(snoozedUntil),
)

// ── 单词本 ──────────────────────────────────────────────────────────────

fun WordbookDto.toEntity(): WordbookEntity = WordbookEntity(
    id = id,
    clientId = clientId,
    word = word,
    translation = translation,
    phonetic = phonetic,
    context = context,
    sourceUrl = sourceUrl,
    source = source,
    status = status,
    createdAt = DateUtils.parseRfc3339(createdAt),
    updatedAt = DateUtils.parseRfc3339(updatedAt),
    snoozedUntil = DateUtils.parseRfc3339(snoozedUntil),
)

fun WordbookEntity.toDomain(): WordbookItem = WordbookItem(
    id = id,
    clientId = clientId,
    word = word,
    translation = translation,
    phonetic = phonetic,
    context = context,
    sourceUrl = sourceUrl,
    source = source,
    status = status,
    createdAt = createdAt,
    updatedAt = updatedAt,
    snoozedUntil = snoozedUntil,
)

// ── 每日统计 ────────────────────────────────────────────────────────────

fun DailyStatsEntity.toDomain(): DailyStats = DailyStats(
    date = date,
    learned = learned,
    reviewed = reviewed,
    correct = correct,
    wrong = wrong,
    durationSec = durationSec,
    goalMet = goalMet,
)

fun DailyStats.toEntity(): DailyStatsEntity = DailyStatsEntity(
    date = date,
    learned = learned,
    reviewed = reviewed,
    correct = correct,
    wrong = wrong,
    durationSec = durationSec,
    goalMet = goalMet,
)

// ── 更多例句 ────────────────────────────────────────────────────────────

fun SentenceExampleDto.toEntity(word: String, now: Long): SentenceExampleEntity = SentenceExampleEntity(
    word = word,
    sentenceId = sentenceId,
    passageId = passageId,
    text = text,
    translation = translation,
    grammarJson = AppJson.instance.encodeToString(grammar),
    sourceUrl = sourceUrl,
    createdAt = DateUtils.parseRfc3339(createdAt),
    updatedAt = now,
    occurrences = occurrences,
)

fun SentenceExampleEntity.toDomain(): SentenceExample = SentenceExample(
    sentenceId = sentenceId,
    passageId = passageId,
    text = text,
    translation = translation,
    grammar = runCatching {
        AppJson.instance.decodeFromString<List<ExampleGrammarDto>>(grammarJson)
    }.getOrDefault(emptyList()).map { ExampleGrammar(it.code, it.label, it.explanation, it.evidence) },
    sourceUrl = sourceUrl,
    createdAt = createdAt,
    occurrences = occurrences,
)

// ── 优先推送（v0.3.0） ─────────────────────────────────────────────────

fun PriorityWordDto.toDomain(): PriorityWord = PriorityWord(
    word = word,
    wordId = wordId,
    wordbookId = wordbookId,
    translation = translation,
    phonetic = phonetic,
    partOfSpeech = partOfSpeech,
    occurrences = occurrences,
    sentenceCount = sentenceCount,
    lastSeenAt = DateUtils.parseRfc3339(lastSeenAt),
)

fun PrioritySentenceDto.toDomain(): PrioritySentence = PrioritySentence(
    text = text,
    translation = translation,
    occurrences = occurrences,
    grammar = grammar.map { ExampleGrammar(it.code, it.label, it.explanation, it.evidence) },
    lastSeenAt = DateUtils.parseRfc3339(lastSeenAt),
)

fun PriorityResponse.toDomain(): PriorityFeed = PriorityFeed(
    words = words.map { it.toDomain() },
    sentences = sentences.map { it.toDomain() },
)
