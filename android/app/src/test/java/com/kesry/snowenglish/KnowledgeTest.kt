package com.kesry.snowenglish

import com.kesry.snowenglish.data.remote.KnowledgeListResponse
import com.kesry.snowenglish.data.remote.KnowledgeSentencesResponse
import com.kesry.snowenglish.domain.knowledge.KnowledgeFormat
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.decodeFromString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** 知识资料页纯逻辑：级别/领域标签、句数统计、下载状态与空态文案。 */
class KnowledgeFormatTest {
    @Test
    fun levelLabel_coversKnowledgeLevels() {
        assertEquals("小学", KnowledgeFormat.levelLabel("primary"))
        assertEquals("初中", KnowledgeFormat.levelLabel("junior"))
        assertEquals("高中", KnowledgeFormat.levelLabel("senior"))
        assertEquals("CET-4", KnowledgeFormat.levelLabel("cet4"))
        assertEquals("大学", KnowledgeFormat.levelLabel("college"))
        assertEquals("专业领域", KnowledgeFormat.levelLabel("domain"))
        // 大小写/空白容错，未知级别原样返回，空级别回退「其他」
        assertEquals("大学", KnowledgeFormat.levelLabel(" College "))
        assertEquals("自定义", KnowledgeFormat.levelLabel("自定义"))
        assertEquals("其他", KnowledgeFormat.levelLabel(""))
    }

    @Test
    fun levelAndDomain_joinsNonBlankParts() {
        assertEquals("高中 · 科技", KnowledgeFormat.levelAndDomain("senior", "科技"))
        assertEquals("高中", KnowledgeFormat.levelAndDomain("senior", "  "))
        assertEquals("专业领域 · 计算机", KnowledgeFormat.levelAndDomain("domain", "计算机"))
    }

    @Test
    fun sentenceKindLabel_mapsKnownKindsAndDefaultsToAll() {
        assertEquals("短句", KnowledgeFormat.sentenceKindLabel("short"))
        assertEquals("长句", KnowledgeFormat.sentenceKindLabel("long"))
        assertEquals("长难句", KnowledgeFormat.sentenceKindLabel("hard"))
        assertEquals("全部", KnowledgeFormat.sentenceKindLabel(""))
        assertEquals("全部", KnowledgeFormat.sentenceKindLabel("unknown"))
    }

    @Test
    fun statsText_includesSentenceDistributionAndWordCount() {
        assertEquals(
            "共 30 句（短 10 · 长 12 · 难 8）· 120 词",
            KnowledgeFormat.statsText(
                sentenceCount = 30,
                shortCount = 10,
                longCount = 12,
                hardCount = 8,
                wordCount = 120,
            ),
        )
        assertEquals("共 0 句（短 0 · 长 0 · 难 0）· 0 词", KnowledgeFormat.statsText(0, 0, 0, 0, 0))
        // 负数按 0 展示
        assertEquals("共 0 句（短 0 · 长 0 · 难 0）· 0 词", KnowledgeFormat.statsText(-1, -2, -3, -4, -5))
    }

    @Test
    fun packNeedsUpdate_comparesDownloadedAndLatestVersion() {
        assertTrue(KnowledgeFormat.packNeedsUpdate("2026-12-23T10:00:00Z", "2026-12-24T10:00:00Z"))
        assertFalse(KnowledgeFormat.packNeedsUpdate("v2", "v2"))
        assertFalse(KnowledgeFormat.packNeedsUpdate("", "v2"))
        assertFalse(KnowledgeFormat.packNeedsUpdate("v1", ""))
    }

    @Test
    fun packStatusText_describesDownloadState() {
        assertEquals(
            "词库包未下载",
            KnowledgeFormat.packStatusText(isDownloaded = false, hasUpdate = false, downloadedCount = 0),
        )
        assertEquals(
            "词库包已下载 120 词，可离线学习",
            KnowledgeFormat.packStatusText(isDownloaded = true, hasUpdate = false, downloadedCount = 120),
        )
        assertEquals(
            "词库包已下载 100 词，有新版本可更新",
            KnowledgeFormat.packStatusText(isDownloaded = true, hasUpdate = true, downloadedCount = 100),
        )
    }

    @Test
    fun packCodeOf_usesServerCodeAndFallsBackToKnowledgeId() {
        assertEquals("knowledge-1", KnowledgeFormat.packCodeOf(1L, "knowledge-1"))
        assertEquals("knowledge-7", KnowledgeFormat.packCodeOf(7L, ""))
        assertEquals("knowledge-7", KnowledgeFormat.packCodeOf(7L, "   "))
    }

    @Test
    fun emptySentenceMessage_dependsOnKind() {
        assertEquals("该资料暂无句子。", KnowledgeFormat.emptySentenceMessage(""))
        assertEquals("该资料没有短句。", KnowledgeFormat.emptySentenceMessage("short"))
        assertEquals("该资料没有长句。", KnowledgeFormat.emptySentenceMessage("long"))
        assertEquals("该资料没有长难句。", KnowledgeFormat.emptySentenceMessage("hard"))
    }
}

/** 校验知识资料 DTO 字段名与 docs/api.md 7.5 / docs/design/knowledge-import.md 一致。 */
class KnowledgeDtoTest {
    private val json = AppJson.instance

    @Test
    fun knowledgeList_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "items": [
                {
                  "id": 1,
                  "title": "科技英语精选",
                  "level": "senior",
                  "domain": "科技",
                  "description": "科技类文章中的常用句",
                  "packCode": "knowledge-1",
                  "sentenceCount": 30,
                  "shortCount": 10,
                  "longCount": 12,
                  "hardCount": 8,
                  "wordCount": 120,
                  "version": "2026-12-24T10:00:00Z",
                  "updatedAt": "2026-12-24T10:00:00Z",
                  "publishedAt": "2026-12-24T10:05:00Z"
                }
              ],
              "nextCursor": "1"
            }
        """.trimIndent()
        val response = json.decodeFromString<KnowledgeListResponse>(sample)
        assertEquals(1, response.items.size)
        val item = response.items[0]
        assertEquals(1L, item.id)
        assertEquals("科技英语精选", item.title)
        assertEquals("senior", item.level)
        assertEquals("科技", item.domain)
        assertEquals("科技类文章中的常用句", item.description)
        assertEquals("knowledge-1", item.packCode)
        assertEquals(30, item.sentenceCount)
        assertEquals(10, item.shortCount)
        assertEquals(12, item.longCount)
        assertEquals(8, item.hardCount)
        assertEquals(120, item.wordCount)
        assertEquals("2026-12-24T10:00:00Z", item.version)
        assertEquals("2026-12-24T10:00:00Z", item.updatedAt)
        assertEquals("2026-12-24T10:05:00Z", item.publishedAt)
        assertEquals("1", response.nextCursor)
    }

    @Test
    fun knowledgeSentences_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "items": [
                {
                  "id": 11,
                  "position": 0,
                  "text": "They abandoned the plan yesterday.",
                  "translation": "",
                  "kind": "short",
                  "wordCount": 5,
                  "grammar": [ { "code": "past_simple", "label": "一般过去时", "explanation": "…", "evidence": "abandoned" } ],
                  "words": ["abandon", "plan", "yesterday"]
                }
              ],
              "nextCursor": ""
            }
        """.trimIndent()
        val response = json.decodeFromString<KnowledgeSentencesResponse>(sample)
        assertEquals(1, response.items.size)
        val sentence = response.items[0]
        assertEquals(11L, sentence.id)
        assertEquals(0, sentence.position)
        assertEquals("They abandoned the plan yesterday.", sentence.text)
        assertEquals("", sentence.translation)
        assertEquals("short", sentence.kind)
        assertEquals(5, sentence.wordCount)
        assertEquals(1, sentence.grammar.size)
        assertEquals("past_simple", sentence.grammar[0].code)
        assertEquals("一般过去时", sentence.grammar[0].label)
        assertEquals("abandoned", sentence.grammar[0].evidence)
        assertEquals(listOf("abandon", "plan", "yesterday"), sentence.words)
        assertEquals("", response.nextCursor)
    }

    @Test
    fun knowledgeSentences_toleratesMissingOptionalFields() {
        val sample = """{"items":[{"id":1,"text":"Hello."}],"nextCursor":""}"""
        val response = json.decodeFromString<KnowledgeSentencesResponse>(sample)
        val sentence = response.items[0]
        assertEquals(1L, sentence.id)
        assertEquals(0, sentence.position)
        assertEquals("", sentence.kind)
        assertEquals(0, sentence.wordCount)
        assertTrue(sentence.grammar.isEmpty())
        assertTrue(sentence.words.isEmpty())
    }
}
