package com.kesry.snowenglish

import com.kesry.snowenglish.data.remote.CheckinRequest
import com.kesry.snowenglish.data.remote.ManifestResponse
import com.kesry.snowenglish.data.remote.ProgressSyncItem
import com.kesry.snowenglish.data.remote.ProgressSyncRequest
import com.kesry.snowenglish.data.remote.RegisterRequest
import com.kesry.snowenglish.data.remote.StatsSummaryDto
import com.kesry.snowenglish.data.remote.UpdateMeRequest
import com.kesry.snowenglish.data.remote.UpdateWordbookRequest
import com.kesry.snowenglish.data.remote.WordbookDto
import com.kesry.snowenglish.data.remote.WordsResponse
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** 校验 DTO 字段名与 docs/api.md 一致（编解码往返 + 示例 JSON 解析）。 */
class ApiDtoTest {
    private val json = AppJson.instance

    @Test
    fun manifest_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "packs": [
                { "code": "primary", "name": "小学核心词", "description": "小学阶段常用单词", "level": "primary",
                  "wordCount": 120, "version": "2026-12-22.1", "updatedAt": "2026-12-22T00:00:00Z" }
              ],
              "grammarVersion": "2026-12-22.1",
              "grammarCount": 24,
              "contentVersion": "2026-12-22.1",
              "serverVersion": "0.1.0"
            }
        """.trimIndent()
        val manifest = json.decodeFromString<ManifestResponse>(sample)
        assertEquals(1, manifest.packs.size)
        assertEquals("primary", manifest.packs[0].code)
        assertEquals("小学核心词", manifest.packs[0].name)
        assertEquals(120, manifest.packs[0].wordCount)
        assertEquals(24, manifest.grammarCount)
        assertEquals("2026-12-22.1", manifest.grammarVersion)
    }

    @Test
    fun words_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "items": [
                {
                  "id": 101, "packCode": "cet4", "headword": "abandon",
                  "phoneticUk": "/əˈbændən/", "phoneticUs": "/əˈbændən/", "partOfSpeech": "v.",
                  "definitions": [
                    { "pos": "v.", "meaning": "放弃；抛弃", "example": "They abandoned the plan.", "exampleZh": "他们放弃了这个计划。" }
                  ],
                  "phrases": [ { "phrase": "abandon oneself to", "meaning": "沉溺于" } ],
                  "tags": ["cet4", "core"], "difficulty": 2, "audioUrl": "",
                  "version": "2026-12-22.1", "updatedAt": "2026-12-22T00:00:00Z"
                }
              ],
              "nextCursor": "eyJpZCI6MTAxfQ==",
              "version": "2026-12-22.1"
            }
        """.trimIndent()
        val page = json.decodeFromString<WordsResponse>(sample)
        assertEquals(1, page.items.size)
        val word = page.items[0]
        assertEquals(101L, word.id)
        assertEquals("abandon", word.headword)
        assertEquals("放弃；抛弃", word.definitions[0].meaning)
        assertEquals("They abandoned the plan.", word.definitions[0].example)
        assertEquals("abandon oneself to", word.phrases[0].phrase)
        assertEquals(listOf("cet4", "core"), word.tags)
        assertEquals("eyJpZCI6MTAxfQ==", page.nextCursor)
    }

    @Test
    fun wordbook_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "items": [
                { "id": 55, "clientId": "0b0f8c1e-6d2a-4f6e-9a3b-2f0c1d2e3f40", "word": "abandon",
                  "translation": "放弃；抛弃", "phonetic": "/əˈbændən/", "context": "They abandoned the plan.",
                  "sourceUrl": "https://example.com/article", "source": "extension", "status": "new",
                  "createdAt": "2026-12-22T08:00:00Z", "updatedAt": "2026-12-22T08:00:00Z" }
              ],
              "nextCursor": ""
            }
        """.trimIndent()
        val page = json.decodeFromString<com.kesry.snowenglish.data.remote.WordbookListResponse>(sample)
        assertEquals(1, page.items.size)
        val item: WordbookDto = page.items[0]
        assertEquals(55L, item.id)
        assertEquals("extension", item.source)
        assertEquals("They abandoned the plan.", item.context)
        assertEquals("", page.nextCursor)
    }

    @Test
    fun statsSummary_sampleFromApiDoc_decodes() {
        val sample = """
            {
              "streak": 4, "longestStreak": 7, "totalLearned": 120, "masteredCount": 35,
              "today": { "learned": 10, "reviewed": 15, "correct": 22, "wrong": 3, "durationSec": 600, "goalMet": true },
              "last7Days": [
                { "date": "2026-12-16", "learned": 8, "reviewed": 12, "correct": 18, "wrong": 2, "durationSec": 480, "goalMet": true }
              ]
            }
        """.trimIndent()
        val summary = json.decodeFromString<StatsSummaryDto>(sample)
        assertEquals(4, summary.streak)
        assertEquals(7, summary.longestStreak)
        assertEquals(120, summary.totalLearned)
        assertEquals(35, summary.masteredCount)
        assertEquals(10, summary.today.learned)
        assertTrue(summary.today.goalMet)
        assertEquals(1, summary.last7Days.size)
        assertEquals("2026-12-16", summary.last7Days[0].date)
    }

    @Test
    fun progressSyncRequest_usesApiFieldNames() {
        val request = ProgressSyncRequest(
            items = listOf(
                ProgressSyncItem(
                    wordId = 101,
                    state = "review",
                    dueAt = "2026-12-25T08:00:00Z",
                    intervalDays = 3.0,
                    ease = 2.5,
                    repetitions = 2,
                    lapses = 0,
                    lastReviewedAt = "2026-12-22T08:00:00Z",
                ),
            ),
        )
        val encoded: JsonObject = json.parseToJsonElement(json.encodeToString(request)).jsonObject
        val item = (encoded["items"] as kotlinx.serialization.json.JsonArray)[0].jsonObject
        assertEquals("101", item["wordId"]!!.jsonPrimitive.content)
        assertEquals("review", item["state"]!!.jsonPrimitive.content)
        assertEquals("2026-12-25T08:00:00Z", item["dueAt"]!!.jsonPrimitive.content)
        assertEquals("3.0", item["intervalDays"]!!.jsonPrimitive.content)
        assertEquals("2.5", item["ease"]!!.jsonPrimitive.content)
        assertEquals("2", item["repetitions"]!!.jsonPrimitive.content)
        assertEquals("0", item["lapses"]!!.jsonPrimitive.content)
        assertEquals("2026-12-22T08:00:00Z", item["lastReviewedAt"]!!.jsonPrimitive.content)
    }

    @Test
    fun checkinRequest_usesApiFieldNames() {
        val request = CheckinRequest(
            date = "2026-12-22",
            learnedCount = 10,
            reviewedCount = 15,
            correctCount = 22,
            wrongCount = 3,
            durationSec = 600,
        )
        val encoded: JsonObject = json.parseToJsonElement(json.encodeToString(request)).jsonObject
        assertEquals("2026-12-22", encoded["date"]!!.jsonPrimitive.content)
        assertEquals("10", encoded["learnedCount"]!!.jsonPrimitive.content)
        assertEquals("15", encoded["reviewedCount"]!!.jsonPrimitive.content)
        assertEquals("22", encoded["correctCount"]!!.jsonPrimitive.content)
        assertEquals("3", encoded["wrongCount"]!!.jsonPrimitive.content)
        assertEquals("600", encoded["durationSec"]!!.jsonPrimitive.content)
    }

    @Test
    fun patchRequests_omitNullFields() {
        val updateMe: JsonObject = json.parseToJsonElement(json.encodeToString(UpdateMeRequest(dailyGoal = 30))).jsonObject
        assertEquals("30", updateMe["dailyGoal"]!!.jsonPrimitive.content)
        assertNull(updateMe["displayName"])
        assertFalse(updateMe.containsKey("displayName"))

        val updateWordbook: JsonObject = json.parseToJsonElement(json.encodeToString(UpdateWordbookRequest("mastered"))).jsonObject
        assertEquals("mastered", updateWordbook["status"]!!.jsonPrimitive.content)
    }

    @Test
    fun registerRequest_omitsBlankDisplayName() {
        val encoded: JsonObject = json.parseToJsonElement(json.encodeToString(RegisterRequest("alice", "dummy-pass-1234"))).jsonObject
        assertEquals("alice", encoded["username"]!!.jsonPrimitive.content)
        assertFalse(encoded.containsKey("displayName"))
    }

    @Test
    fun unknownServerFields_areIgnored() {
        val sample = """{ "token": "abc", "user": { "id": 1, "username": "alice", "displayName": "Alice", "dailyGoal": 20, "createdAt": "2026-12-22T08:00:00Z", "newField": true }, "extra": 1 }"""
        val auth = json.decodeFromString<com.kesry.snowenglish.data.remote.AuthResponse>(sample)
        assertEquals("abc", auth.token)
        assertEquals("alice", auth.user.username)
        assertEquals(20, auth.user.dailyGoal)
    }
}
