package com.kesry.snowenglish

import com.kesry.snowenglish.data.local.SentenceExampleEntity
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.remote.ExamplesResponse
import com.kesry.snowenglish.data.remote.SentenceExampleDto
import com.kesry.snowenglish.data.repo.ExampleLoadResult
import com.kesry.snowenglish.data.repo.ExampleMerge
import com.kesry.snowenglish.data.repo.ExampleRepository
import com.kesry.snowenglish.domain.model.ExampleGrammar
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.decodeFromString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

/** “更多例句”（v0.2.0）：DTO 解析、缓存映射、归一化与网络/缓存回退逻辑。 */
class ExamplesTest {
    // ── DTO 解析（docs/design/passage-analysis.md 第 2 节示例） ──────────

    @Test
    fun examplesResponse_parsesDesignDocSample() {
        val sample = """
            {
              "items": [
                {
                  "sentenceId": 31,
                  "passageId": 12,
                  "text": "They abandoned the plan yesterday.",
                  "translation": "他们昨天放弃了这个计划。",
                  "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "描述过去发生的动作", "evidence": "abandoned" } ],
                  "sourceUrl": "https://example.com/article",
                  "createdAt": "2026-12-22T08:00:00Z"
                }
              ]
            }
        """.trimIndent()
        val response = AppJson.instance.decodeFromString<ExamplesResponse>(sample)
        assertEquals(1, response.items.size)
        val item = response.items[0]
        assertEquals(31L, item.sentenceId)
        assertEquals(12L, item.passageId)
        assertEquals("They abandoned the plan yesterday.", item.text)
        assertEquals("他们昨天放弃了这个计划。", item.translation)
        assertEquals("https://example.com/article", item.sourceUrl)
        assertEquals("2026-12-22T08:00:00Z", item.createdAt)
        assertEquals(1, item.grammar.size)
        assertEquals("past_simple", item.grammar[0].code)
        assertEquals("一般过去时", item.grammar[0].label)
        assertEquals("描述过去发生的动作", item.grammar[0].explanation)
        assertEquals("abandoned", item.grammar[0].evidence)
    }

    @Test
    fun examplesResponse_emptyItems() {
        val response = AppJson.instance.decodeFromString<ExamplesResponse>("""{"items": []}""")
        assertTrue(response.items.isEmpty())
    }

    @Test
    fun examplesResponse_toleratesMissingAndUnknownFields() {
        val sample = """
            {
              "items": [
                { "sentenceId": 7, "text": "Only text.", "extraField": { "nested": true }, "grammar": null }
              ],
              "total": 1
            }
        """.trimIndent()
        val response = AppJson.instance.decodeFromString<ExamplesResponse>(sample)
        assertEquals(1, response.items.size)
        val item = response.items[0]
        assertEquals(7L, item.sentenceId)
        assertEquals(0L, item.passageId)
        assertEquals("Only text.", item.text)
        assertEquals("", item.translation)
        assertEquals("", item.sourceUrl)
        assertEquals("", item.createdAt)
        assertTrue(item.grammar.isEmpty())
    }

    // ── 缓存映射 ──────────────────────────────────────────────────────

    private val dto = SentenceExampleDto(
        sentenceId = 31,
        passageId = 12,
        text = "They abandoned the plan yesterday.",
        translation = "他们昨天放弃了这个计划。",
        grammar = listOf(
            com.kesry.snowenglish.data.remote.ExampleGrammarDto(
                code = "past_simple",
                label = "一般过去时",
                explanation = "描述过去发生的动作",
                evidence = "abandoned",
            ),
        ),
        sourceUrl = "https://example.com/article",
        createdAt = "2026-12-22T08:00:00Z",
    )

    @Test
    fun dtoToEntity_mapsFieldsAndStoresGrammarJson() {
        val now = 1_700_000_000_000L
        val entity = dto.toEntity(word = "abandon", now = now)
        assertEquals("abandon", entity.word)
        assertEquals(31L, entity.sentenceId)
        assertEquals(12L, entity.passageId)
        assertEquals("They abandoned the plan yesterday.", entity.text)
        assertEquals("他们昨天放弃了这个计划。", entity.translation)
        assertEquals("https://example.com/article", entity.sourceUrl)
        assertEquals(Instant.parse("2026-12-22T08:00:00Z").toEpochMilli(), entity.createdAt)
        assertEquals(now, entity.updatedAt)
        assertTrue(entity.grammarJson.contains("past_simple"))
        assertTrue(entity.grammarJson.contains("一般过去时"))
    }

    @Test
    fun entityToDomain_roundTripsGrammar() {
        val entity = dto.toEntity(word = "abandon", now = 1L)
        val domain = entity.toDomain()
        assertEquals(31L, domain.sentenceId)
        assertEquals(12L, domain.passageId)
        assertEquals(dto.text, domain.text)
        assertEquals(dto.translation, domain.translation)
        assertEquals(dto.sourceUrl, domain.sourceUrl)
        assertEquals(Instant.parse("2026-12-22T08:00:00Z").toEpochMilli(), domain.createdAt)
        assertEquals(1, domain.grammar.size)
        assertEquals("past_simple", domain.grammar[0].code)
        assertEquals("一般过去时", domain.grammar[0].label)
        assertEquals("描述过去发生的动作", domain.grammar[0].explanation)
        assertEquals("abandoned", domain.grammar[0].evidence)
    }

    @Test
    fun entityToDomain_invalidGrammarJsonFallsBackToEmptyList() {
        val entity = SentenceExampleEntity(
            word = "abandon",
            sentenceId = 1,
            passageId = 0,
            text = "text",
            translation = "",
            grammarJson = "not-json",
            sourceUrl = "",
            createdAt = 0,
            updatedAt = 0,
        )
        val domain = entity.toDomain()
        assertTrue(domain.grammar.isEmpty())
        assertEquals("text", domain.text)
    }

    @Test
    fun exampleGrammar_displayLabelPrefersLabelThenCode() {
        assertEquals("一般过去时", ExampleGrammar(code = "past_simple", label = "一般过去时").displayLabel)
        assertEquals("past_simple", ExampleGrammar(code = "past_simple", label = "").displayLabel)
        assertEquals("", ExampleGrammar().displayLabel)
    }

    // ── 归一化与合并/回退 ─────────────────────────────────────────────

    @Test
    fun normalizeWord_trimsAndLowercases() {
        assertEquals("abandon", ExampleMerge.normalizeWord("  Abandon "))
        assertEquals("abandon", ExampleMerge.normalizeWord("ABANDON"))
        assertEquals("take off", ExampleMerge.normalizeWord("Take Off"))
        assertEquals("", ExampleMerge.normalizeWord("   "))
        assertEquals("", ExampleMerge.normalizeWord(""))
    }

    private fun example(
        sentenceId: Long,
        createdAt: Long = sentenceId,
        grammar: List<ExampleGrammar> = emptyList(),
    ) = SentenceExample(
        sentenceId = sentenceId,
        passageId = 1,
        text = "Sentence $sentenceId",
        translation = "译文 $sentenceId",
        grammar = grammar,
        sourceUrl = "https://example.com/article",
        createdAt = createdAt,
    )

    @Test
    fun resolve_prefersNetworkResultOverCache() {
        val network = listOf(example(1, createdAt = 100))
        val cached = listOf(example(2, createdAt = 200))
        val result = ExampleMerge.resolve(network, cached)
        assertEquals(listOf(1L), result.map { it.sentenceId })
    }

    @Test
    fun resolve_fallsBackToCacheWhenNetworkFails() {
        val cached = listOf(example(2, createdAt = 200), example(3, createdAt = 300))
        val result = ExampleMerge.resolve(network = null, cached = cached)
        assertEquals(listOf(3L, 2L), result.map { it.sentenceId })
    }

    @Test
    fun resolve_emptyNetworkResultDoesNotFallBackToStaleCache() {
        val cached = listOf(example(2, createdAt = 200))
        val result = ExampleMerge.resolve(network = emptyList(), cached = cached)
        assertTrue(result.isEmpty())
    }

    @Test
    fun resolve_sortsByCreatedAtDescThenSentenceIdDesc() {
        val items = listOf(
            example(1, createdAt = 100),
            example(2, createdAt = 300),
            example(3, createdAt = 200),
            example(4, createdAt = 300),
        )
        val result = ExampleMerge.resolve(items, emptyList(), limit = 10)
        assertEquals(listOf(4L, 2L, 3L, 1L), result.map { it.sentenceId })
    }

    @Test
    fun resolve_limitsToThreeByDefault() {
        val items = (1L..5L).map { example(it, createdAt = it) }
        val result = ExampleMerge.resolve(items, emptyList())
        assertEquals(3, result.size)
        assertEquals(listOf(5L, 4L, 3L), result.map { it.sentenceId })
        assertEquals(3, ExampleMerge.MAX_EXAMPLES)
    }

    @Test
    fun resolve_honorsCustomLimitAndZero() {
        val items = (1L..5L).map { example(it, createdAt = it) }
        assertEquals(2, ExampleMerge.resolve(items, emptyList(), limit = 2).size)
        assertTrue(ExampleMerge.resolve(items, emptyList(), limit = 0).isEmpty())
        assertTrue(ExampleMerge.resolve(null, emptyList()).isEmpty())
    }

    @Test
    fun loadResult_defaults() {
        val result = ExampleLoadResult(examples = emptyList(), fromNetwork = false)
        assertNull(result.error)
        assertTrue(result.examples.isEmpty())
    }

    @Test
    fun repository_limitsMatchServerContract() {
        assertEquals(3, ExampleMerge.MAX_EXAMPLES)
        assertEquals(20, ExampleRepository.MAX_LIMIT)
    }
}
