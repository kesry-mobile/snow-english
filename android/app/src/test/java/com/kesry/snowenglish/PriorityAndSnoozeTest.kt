package com.kesry.snowenglish

import com.kesry.snowenglish.data.local.DatabaseMigrations
import com.kesry.snowenglish.data.local.ProgressEntity
import com.kesry.snowenglish.data.local.SentenceExampleEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.remote.PriorityResponse
import com.kesry.snowenglish.data.remote.PrioritySentenceDto
import com.kesry.snowenglish.data.remote.PriorityWordDto
import com.kesry.snowenglish.data.remote.ProgressSyncItem
import com.kesry.snowenglish.data.remote.ProgressSyncRequest
import com.kesry.snowenglish.data.remote.SentenceExampleDto
import com.kesry.snowenglish.data.remote.UpdateWordbookRequest
import com.kesry.snowenglish.data.remote.WordbookDto
import com.kesry.snowenglish.data.repo.ExampleMerge
import com.kesry.snowenglish.data.repo.PriorityCache
import com.kesry.snowenglish.data.repo.PriorityRepository
import com.kesry.snowenglish.domain.model.PriorityWord
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.SnoozePolicy
import com.kesry.snowenglish.domain.srs.SrsState
import com.kesry.snowenglish.domain.study.StudyQueuePlanner
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.DateUtils
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

/**
 * v0.3.0：优先推送（GET /priority）、学习队列顺序、已记住（30 天 snooze）、
 * 同步 DTO 的 snoozedUntil 以及 DB v2→v3 迁移语句。
 */
class PriorityAndSnoozeTest {
    // ── 优先推送 DTO 解析（docs/api.md 示例） ────────────────────────────

    @Test
    fun priorityResponse_parsesApiDocSample() {
        val sample = """
            {
              "words": [
                {
                  "word": "abandon",
                  "wordId": 261,
                  "wordbookId": 12,
                  "translation": "放弃；抛弃",
                  "phonetic": "/əˈbændən/",
                  "partOfSpeech": "v.",
                  "occurrences": 5,
                  "sentenceCount": 4,
                  "lastSeenAt": "2026-12-22T08:00:00Z"
                }
              ],
              "sentences": [
                {
                  "text": "They abandoned the plan yesterday.",
                  "translation": "他们昨天放弃了这个计划。",
                  "occurrences": 3,
                  "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "描述过去发生的动作", "evidence": "abandoned" } ],
                  "lastSeenAt": "2026-12-22T08:00:00Z"
                }
              ]
            }
        """.trimIndent()
        val response = AppJson.instance.decodeFromString<PriorityResponse>(sample)
        assertEquals(1, response.words.size)
        val word = response.words[0]
        assertEquals("abandon", word.word)
        assertEquals(261L, word.wordId)
        assertEquals(12L, word.wordbookId)
        assertEquals("放弃；抛弃", word.translation)
        assertEquals("/əˈbændən/", word.phonetic)
        assertEquals("v.", word.partOfSpeech)
        assertEquals(5, word.occurrences)
        assertEquals(4, word.sentenceCount)
        assertEquals("2026-12-22T08:00:00Z", word.lastSeenAt)

        assertEquals(1, response.sentences.size)
        val sentence = response.sentences[0]
        assertEquals("They abandoned the plan yesterday.", sentence.text)
        assertEquals("他们昨天放弃了这个计划。", sentence.translation)
        assertEquals(3, sentence.occurrences)
        assertEquals("2026-12-22T08:00:00Z", sentence.lastSeenAt)
        assertEquals(1, sentence.grammar.size)
        assertEquals("past_simple", sentence.grammar[0].code)
        assertEquals("一般过去时", sentence.grammar[0].label)
        assertEquals("描述过去发生的动作", sentence.grammar[0].explanation)
        assertEquals("abandoned", sentence.grammar[0].evidence)
    }

    @Test
    fun priorityResponse_toleratesNullAndMissingFields() {
        val sample = """
            {
              "words": [
                { "word": "abandon", "wordId": null, "wordbookId": null, "occurrences": 2, "unknownField": { "a": 1 } },
                { "word": "plan" }
              ],
              "sentences": [],
              "total": 2
            }
        """.trimIndent()
        val response = AppJson.instance.decodeFromString<PriorityResponse>(sample)
        assertEquals(2, response.words.size)
        val first = response.words[0]
        assertEquals("abandon", first.word)
        assertNull(first.wordId)
        assertNull(first.wordbookId)
        assertEquals(2, first.occurrences)
        assertEquals(0, first.sentenceCount)
        assertEquals("", first.translation)
        assertEquals("", first.lastSeenAt)
        val second = response.words[1]
        assertEquals("plan", second.word)
        assertEquals(0, second.occurrences)
        assertTrue(response.sentences.isEmpty())
    }

    @Test
    fun priorityResponse_emptyObjectDefaultsToEmptyLists() {
        val response = AppJson.instance.decodeFromString<PriorityResponse>("{}")
        assertTrue(response.words.isEmpty())
        assertTrue(response.sentences.isEmpty())
    }

    @Test
    fun priorityResponse_mapsToDomain() {
        val response = PriorityResponse(
            words = listOf(
                PriorityWordDto(
                    word = "abandon",
                    wordId = 261L,
                    wordbookId = 12L,
                    translation = "放弃；抛弃",
                    phonetic = "/əˈbændən/",
                    partOfSpeech = "v.",
                    occurrences = 5,
                    sentenceCount = 4,
                    lastSeenAt = "2026-12-22T08:00:00Z",
                ),
            ),
            sentences = listOf(
                PrioritySentenceDto(
                    text = "They abandoned the plan yesterday.",
                    translation = "他们昨天放弃了这个计划。",
                    occurrences = 3,
                    grammar = listOf(
                        com.kesry.snowenglish.data.remote.ExampleGrammarDto(
                            code = "past_simple",
                            label = "一般过去时",
                            explanation = "描述过去发生的动作",
                            evidence = "abandoned",
                        ),
                    ),
                    lastSeenAt = "2026-12-22T08:00:00Z",
                ),
            ),
        )
        val feed = response.toDomain()
        val expectedMs = Instant.parse("2026-12-22T08:00:00Z").toEpochMilli()
        assertEquals(1, feed.words.size)
        val word = feed.words[0]
        assertEquals("abandon", word.word)
        assertEquals(261L, word.wordId)
        assertEquals(12L, word.wordbookId)
        assertEquals(5, word.occurrences)
        assertEquals(4, word.sentenceCount)
        assertEquals(expectedMs, word.lastSeenAt)
        assertEquals(1, feed.sentences.size)
        val sentence = feed.sentences[0]
        assertEquals("They abandoned the plan yesterday.", sentence.text)
        assertEquals(3, sentence.occurrences)
        assertEquals(expectedMs, sentence.lastSeenAt)
        assertEquals(1, sentence.grammar.size)
        assertEquals("一般过去时", sentence.grammar[0].label)
        assertEquals("abandoned", sentence.grammar[0].evidence)
    }

    // ── 优先推送缓存 ──────────────────────────────────────────────────

    @Test
    fun priorityCache_roundTrip() {
        val response = PriorityResponse(
            words = listOf(PriorityWordDto(word = "abandon", wordId = 1L, wordbookId = 2L, occurrences = 5)),
            sentences = listOf(PrioritySentenceDto(text = "They abandoned it.", translation = "他们放弃了它。", occurrences = 3)),
        )
        val encoded = PriorityCache.encode(response)
        val decoded = PriorityCache.decode(encoded)
        assertNotNull(decoded)
        assertEquals(1, decoded!!.words.size)
        assertEquals("abandon", decoded.words[0].word)
        assertEquals(5, decoded.words[0].occurrences)
        assertEquals(2L, decoded.words[0].wordbookId)
        assertEquals(1, decoded.sentences.size)
        assertEquals(3, decoded.sentences[0].occurrences)
        assertEquals("他们放弃了它。", decoded.sentences[0].translation)
    }

    @Test
    fun priorityCache_invalidOrBlankReturnsNull() {
        assertNull(PriorityCache.decode(null))
        assertNull(PriorityCache.decode(""))
        assertNull(PriorityCache.decode("   "))
        assertNull(PriorityCache.decode("not-json"))
        assertNull(PriorityCache.decode("[]"))
        assertNull(PriorityCache.decode("""{"words": "oops"}"""))
    }

    @Test
    fun priorityRepository_limitsMatchServerContract() {
        assertEquals(20, PriorityRepository.DEFAULT_LIMIT)
        assertEquals(50, PriorityRepository.MAX_LIMIT)
    }

    // ── 学习队列顺序：到期复习 → 优先词 → 新词 ──────────────────────────

    @Test
    fun queuePlanner_ordersDueThenPriorityThenNewAndDedupes() {
        val due = listOf(PriorityWord("due1", wordId = 1L), PriorityWord("due2", wordId = 2L))
        val priority = listOf(
            PriorityWord("p1", wordId = 3L),
            PriorityWord("p2", wordId = 2L), // 已在到期复习队列中 → 跳过
            PriorityWord("p3", wordId = 4L),
        )
        val new = listOf(
            PriorityWord("n1", wordId = 4L), // 已在优先词队列中 → 跳过
            PriorityWord("n2", wordId = 5L),
        )
        val merged = StudyQueuePlanner.merge(due, priority, new, idOf = { it.wordId ?: 0L })
        assertEquals(listOf("due1", "due2", "p1", "p3", "n2"), merged.map { it.word })
    }

    @Test
    fun queuePlanner_limitsPriorityWordsToTwenty() {
        val priority = (1..25).map { PriorityWord("p$it", wordId = it.toLong()) }
        val new = listOf(PriorityWord("n", wordId = 999L))
        val merged = StudyQueuePlanner.merge(emptyList(), priority, new, idOf = { it.wordId ?: 0L })
        assertEquals(21, merged.size)
        assertEquals("p1", merged.first().word)
        assertEquals("p20", merged[19].word)
        assertEquals("n", merged.last().word)
        assertFalse(merged.any { it.word == "p21" })
    }

    @Test
    fun queuePlanner_handlesEmptyInputsAndZeroLimit() {
        assertTrue(StudyQueuePlanner.merge(emptyList<PriorityWord>(), emptyList(), emptyList(), { it.wordId ?: 0L }).isEmpty())
        val priority = listOf(PriorityWord("p1", wordId = 1L))
        val new = listOf(PriorityWord("n1", wordId = 2L))
        val merged = StudyQueuePlanner.merge(emptyList(), priority, new, idOf = { it.wordId ?: 0L }, priorityLimit = 0)
        assertEquals(listOf("n1"), merged.map { it.word })
    }

    @Test
    fun queuePlanner_preservesGroupOrderAndRemovesDuplicatesWithinGroup() {
        val due = listOf(PriorityWord("d1", wordId = 1L), PriorityWord("d1-dup", wordId = 1L), PriorityWord("d2", wordId = 2L))
        val merged = StudyQueuePlanner.merge(due, emptyList(), emptyList(), idOf = { it.wordId ?: 0L })
        assertEquals(listOf("d1", "d2"), merged.map { it.word })
    }

    // ── 已记住（30 天 snooze） ─────────────────────────────────────────

    @Test
    fun snoozePolicy_setsThirtyDayWindow() {
        val now = 1_700_000_000_000L
        val day = 24 * 60 * 60 * 1000L
        assertEquals(30, SnoozePolicy.SNOOZE_DAYS)
        assertEquals(now + 30L * day, SnoozePolicy.snoozeUntil(now))
        assertEquals(now + 3L * day, SnoozePolicy.snoozeUntil(now, days = 3))
        assertEquals(now, SnoozePolicy.snoozeUntil(now, days = 0))
    }

    @Test
    fun snoozePolicy_snoozeSetsReviewAndKeepsSrsParameters() {
        val now = 1_000L
        val snoozeUntil = 5_000L
        val current = SrsState(
            state = CardState.LEARNING,
            ease = 2.2,
            intervalDays = 3.0,
            repetitions = 2,
            lapses = 1,
            dueAt = 123L,
            lastReviewedAt = 456L,
        )
        val next = SnoozePolicy.snooze(current, now = now, snoozeUntil = snoozeUntil)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(snoozeUntil, next.dueAt)
        assertEquals(now, next.lastReviewedAt)
        assertEquals(2.2, next.ease, 0.0001)
        assertEquals(3.0, next.intervalDays, 0.0001)
        assertEquals(2, next.repetitions)
        assertEquals(1, next.lapses)
    }

    @Test
    fun snoozePolicy_isSnoozedBoundary() {
        assertTrue(SnoozePolicy.isSnoozed(snoozedUntil = 1_001L, now = 1_000L))
        assertFalse(SnoozePolicy.isSnoozed(snoozedUntil = 1_000L, now = 1_000L))
        assertFalse(SnoozePolicy.isSnoozed(snoozedUntil = 0L, now = 1_000L))
    }

    @Test
    fun snoozePolicy_shouldSkipMasteredAndSnoozed() {
        val now = 1_000L
        assertTrue(SnoozePolicy.shouldSkip(CardState.MASTERED, snoozedUntil = 0L, now = now))
        assertTrue(SnoozePolicy.shouldSkip(CardState.REVIEW, snoozedUntil = 2_000L, now = now))
        assertTrue(SnoozePolicy.shouldSkip(CardState.LEARNING, snoozedUntil = 2_000L, now = now))
        assertFalse(SnoozePolicy.shouldSkip(CardState.REVIEW, snoozedUntil = 0L, now = now))
        assertFalse(SnoozePolicy.shouldSkip(CardState.REVIEW, snoozedUntil = now, now = now))
        assertFalse(SnoozePolicy.shouldSkip(CardState.NEW, snoozedUntil = 0L, now = now))
    }

    // ── 本地缓存字段（snoozedUntil / occurrences） ───────────────────────

    @Test
    fun progressEntity_snoozedUntilRoundTrip() {
        val entity = ProgressEntity(
            wordId = 7L,
            state = "review",
            ease = 2.5,
            intervalDays = 3.0,
            repetitions = 2,
            lapses = 0,
            dueAt = 5_000L,
            lastReviewedAt = 1_000L,
            updatedAt = 1_000L,
            dirty = true,
            snoozedUntil = 9_000L,
        )
        val domain = entity.toDomain()
        assertEquals(9_000L, domain.snoozedUntil)
        assertEquals(CardState.REVIEW, domain.state)

        val withSnooze = domain.toSrsState().toEntity(wordId = 7L, now = 1_000L, dirty = true, snoozedUntil = 9_000L)
        assertEquals(9_000L, withSnooze.snoozedUntil)
        assertEquals("review", withSnooze.state)
        assertEquals(5_000L, withSnooze.dueAt)

        // 普通复习（不传 snoozedUntil）默认清除静默标记
        val cleared = domain.toSrsState().toEntity(wordId = 7L, now = 1_000L, dirty = true)
        assertEquals(0L, cleared.snoozedUntil)
    }

    @Test
    fun wordbookDto_mapsSnoozedUntil() {
        val dto = WordbookDto(
            id = 55L,
            clientId = "client-1",
            word = "abandon",
            translation = "放弃；抛弃",
            phonetic = "/əˈbændən/",
            context = "They abandoned the plan.",
            sourceUrl = "https://example.com/article",
            source = "extension",
            status = "learning",
            createdAt = "2026-12-22T08:00:00Z",
            updatedAt = "2026-12-22T08:00:00Z",
            frequency = 4,
            snoozedUntil = "2027-01-21T08:00:00Z",
        )
        val entity = dto.toEntity()
        val expectedMs = Instant.parse("2027-01-21T08:00:00Z").toEpochMilli()
        assertEquals(expectedMs, entity.snoozedUntil)
        assertEquals(4, dto.frequency)
        val domain = entity.toDomain()
        assertEquals(expectedMs, domain.snoozedUntil)
        assertEquals("learning", domain.status)

        val noSnooze = dto.copy(snoozedUntil = null).toEntity()
        assertEquals(0L, noSnooze.snoozedUntil)
    }

    @Test
    fun wordbookDto_parsesSnoozedUntilFromJson() {
        val sample = """
            {
              "items": [
                {
                  "id": 55, "clientId": "c1", "word": "abandon", "translation": "放弃", "phonetic": "",
                  "context": "", "sourceUrl": "", "source": "extension", "status": "learning",
                  "createdAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:00Z",
                  "frequency": 3, "snoozedUntil": "2027-01-21T08:00:00Z"
                },
                {
                  "id": 56, "clientId": "c2", "word": "plan", "translation": "计划", "phonetic": "",
                  "context": "", "sourceUrl": "", "source": "extension", "status": "new",
                  "createdAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:00Z",
                  "frequency": 1, "snoozedUntil": null
                }
              ],
              "nextCursor": ""
            }
        """.trimIndent()
        val page = AppJson.instance.decodeFromString<com.kesry.snowenglish.data.remote.WordbookListResponse>(sample)
        assertEquals(2, page.items.size)
        assertEquals("2027-01-21T08:00:00Z", page.items[0].snoozedUntil)
        assertEquals(3, page.items[0].frequency)
        assertNull(page.items[1].snoozedUntil)
        assertEquals(0L, page.items[1].toEntity().snoozedUntil)
    }

    @Test
    fun sentenceExampleOccurrences_roundTrip() {
        val dto = SentenceExampleDto(
            sentenceId = 31L,
            passageId = 12L,
            text = "They abandoned the plan yesterday.",
            translation = "他们昨天放弃了这个计划。",
            occurrences = 4,
            createdAt = "2026-12-22T08:00:00Z",
        )
        val entity: SentenceExampleEntity = dto.toEntity(word = "abandon", now = 1L)
        assertEquals(4, entity.occurrences)
        assertEquals(4, entity.toDomain().occurrences)
    }

    @Test
    fun exampleMerge_ordersByOccurrencesThenTime() {
        val examples = listOf(
            SentenceExample(sentenceId = 1L, text = "low", occurrences = 1, createdAt = 300L),
            SentenceExample(sentenceId = 2L, text = "high-old", occurrences = 5, createdAt = 100L),
            SentenceExample(sentenceId = 3L, text = "high-new", occurrences = 5, createdAt = 200L),
            SentenceExample(sentenceId = 4L, text = "mid", occurrences = 2, createdAt = 400L),
        )
        val resolved = ExampleMerge.resolve(examples, emptyList(), limit = 3)
        assertEquals(listOf("high-new", "high-old", "mid"), resolved.map { it.text })
    }

    // ── 同步 DTO / 待同步队列支持 snoozedUntil ─────────────────────────

    @Test
    fun wordbookPendingPayload_withSnoozeRoundTrip() {
        val payload = SyncPlanner.wordbookPayload(5L, "learning", "2027-01-21T08:00:00Z")
        val parsed = SyncPlanner.parseWordbookPayload(payload)
        assertNotNull(parsed)
        assertEquals(5L, parsed!!.id)
        assertEquals("learning", parsed.status)
        assertEquals("2027-01-21T08:00:00Z", parsed.snoozedUntil)

        val plain = SyncPlanner.parseWordbookPayload(SyncPlanner.wordbookPayload(7L, "mastered"))
        assertNotNull(plain)
        assertEquals(7L, plain!!.id)
        assertEquals("mastered", plain.status)
        assertNull(plain.snoozedUntil)
    }

    @Test
    fun wordbookPendingPayload_legacyJsonWithoutSnoozeStillDecodes() {
        val legacy = SyncPlanner.parseWordbookPayload("""{"id":6,"status":"mastered"}""")
        assertNotNull(legacy)
        assertEquals(6L, legacy!!.id)
        assertEquals("mastered", legacy.status)
        assertNull(legacy.snoozedUntil)
    }

    @Test
    fun updateWordbookRequest_encodesSnoozedUntilOnlyWhenPresent() {
        val withSnooze: JsonObject = AppJson.instance
            .parseToJsonElement(
                AppJson.instance.encodeToString(
                    UpdateWordbookRequest("learning", JsonPrimitive("2027-01-21T08:00:00Z")),
                ),
            )
            .jsonObject
        assertEquals("learning", withSnooze["status"]!!.jsonPrimitive.content)
        assertEquals("2027-01-21T08:00:00Z", withSnooze["snoozedUntil"]!!.jsonPrimitive.content)

        val without: JsonObject = AppJson.instance
            .parseToJsonElement(AppJson.instance.encodeToString(UpdateWordbookRequest("mastered")))
            .jsonObject
        assertEquals("mastered", without["status"]!!.jsonPrimitive.content)
        assertFalse(without.containsKey("snoozedUntil"))
    }

    @Test
    fun progressSyncRequest_encodesSnoozedUntilOnlyWhenSet() {
        val item = ProgressSyncItem(
            wordId = 101L,
            state = "review",
            dueAt = "2027-01-21T08:00:00Z",
            intervalDays = 3.0,
            ease = 2.5,
            repetitions = 2,
            lapses = 0,
            lastReviewedAt = "2026-12-22T08:00:00Z",
            snoozedUntil = "2027-01-21T08:00:00Z",
        )
        val encoded: JsonObject = AppJson.instance
            .parseToJsonElement(AppJson.instance.encodeToString(ProgressSyncRequest(listOf(item))))
            .jsonObject
        val first = (encoded["items"] as JsonArray)[0].jsonObject
        assertEquals("2027-01-21T08:00:00Z", first["snoozedUntil"]!!.jsonPrimitive.content)
        assertEquals("101", first["wordId"]!!.jsonPrimitive.content)

        val plain: JsonObject = AppJson.instance
            .parseToJsonElement(AppJson.instance.encodeToString(ProgressSyncRequest(listOf(item.copy(snoozedUntil = null)))))
            .jsonObject
        val plainFirst = (plain["items"] as JsonArray)[0].jsonObject
        assertFalse(plainFirst.containsKey("snoozedUntil"))
    }

    @Test
    fun snoozedUntil_rfc3339RoundTrip() {
        val now = 1_700_000_000_000L
        val snoozeUntil = SnoozePolicy.snoozeUntil(now)
        val text = DateUtils.formatRfc3339(snoozeUntil)
        assertEquals(snoozeUntil, DateUtils.parseRfc3339(text))
        assertTrue(snoozeUntil > now)
        assertEquals(30L * 24 * 60 * 60 * 1000L, snoozeUntil - now)
    }

    // ── DB v2 → v3 迁移语句 ────────────────────────────────────────────

    @Test
    fun databaseMigrations_areAdditiveAndTargetExpectedColumns() {
        val statements = listOf(
            DatabaseMigrations.ADD_PROGRESS_SNOOZED_UNTIL,
            DatabaseMigrations.ADD_WORDBOOK_SNOOZED_UNTIL,
            DatabaseMigrations.ADD_EXAMPLE_OCCURRENCES,
        )
        assertEquals(
            "ALTER TABLE progress ADD COLUMN snoozedUntil INTEGER NOT NULL DEFAULT 0",
            DatabaseMigrations.ADD_PROGRESS_SNOOZED_UNTIL,
        )
        assertEquals(
            "ALTER TABLE wordbook ADD COLUMN snoozedUntil INTEGER NOT NULL DEFAULT 0",
            DatabaseMigrations.ADD_WORDBOOK_SNOOZED_UNTIL,
        )
        assertEquals(
            "ALTER TABLE sentence_examples ADD COLUMN occurrences INTEGER NOT NULL DEFAULT 0",
            DatabaseMigrations.ADD_EXAMPLE_OCCURRENCES,
        )
        assertTrue(statements.all { it.startsWith("ALTER TABLE ") && it.contains("ADD COLUMN") })
        assertTrue(statements.all { it.contains("DEFAULT 0") })
        // 迁移必须是非破坏性的：不得删除/重建已有表
        assertTrue(
            statements.none {
                it.contains("DROP", ignoreCase = true) ||
                    it.contains("DELETE", ignoreCase = true) ||
                    it.contains("RENAME", ignoreCase = true)
            },
        )
    }
}
