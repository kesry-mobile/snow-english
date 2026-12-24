package com.kesry.snowenglish

import com.kesry.snowenglish.data.local.ProgressEntity
import com.kesry.snowenglish.data.local.toEntity
import com.kesry.snowenglish.data.remote.ProgressDto
import com.kesry.snowenglish.data.remote.ProgressListResponse
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.decodeFromString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

/**
 * v0.9.1：拉取服务端进度（GET /progress）——响应 DTO 解析（docs/api.md §5 示例）、
 * 服务端行 → 本地进度映射，以及“服务端行是否覆盖本地行”的判定。
 */
class SyncPullTest {
    private fun ms(rfc3339: String): Long = Instant.parse(rfc3339).toEpochMilli()

    private fun local(wordId: Long, dirty: Boolean): ProgressEntity = ProgressEntity(
        wordId = wordId,
        state = "learning",
        ease = 2.5,
        intervalDays = 1.0,
        repetitions = 1,
        lapses = 0,
        dueAt = 5_000L,
        lastReviewedAt = 1_000L,
        updatedAt = 1_000L,
        dirty = dirty,
    )

    @Test
    fun progressListResponse_parsesApiDocSample() {
        val sample = """
            {
              "items": [
                { "wordId": 101, "state": "review", "dueAt": "2026-12-25T08:00:00Z", "intervalDays": 3, "ease": 2.5,
                  "repetitions": 2, "lapses": 0, "lastReviewedAt": "2026-12-22T08:00:00Z", "snoozedUntil": null,
                  "updatedAt": "2026-12-22T08:00:05Z" },
                { "wordId": 102, "state": "new", "dueAt": "2026-12-22T08:00:00Z", "intervalDays": 0, "ease": 2.5,
                  "repetitions": 0, "lapses": 0, "lastReviewedAt": null, "snoozedUntil": "2027-01-21T08:00:00Z",
                  "updatedAt": "2026-12-23T08:00:00Z" }
              ],
              "nextCursor": "eyJ1IjoiMjAyNi0xMi0yM1QwODowMDowMFoiLCJpZCI6MTAyfQ=="
            }
        """.trimIndent()
        val page = AppJson.instance.decodeFromString<ProgressListResponse>(sample)
        assertEquals(2, page.items.size)
        assertEquals("eyJ1IjoiMjAyNi0xMi0yM1QwODowMDowMFoiLCJpZCI6MTAyfQ==", page.nextCursor)

        val review = page.items[0]
        assertEquals(101L, review.wordId)
        assertEquals("review", review.state)
        assertEquals("2026-12-25T08:00:00Z", review.dueAt)
        assertEquals(3.0, review.intervalDays, 0.0001)
        assertEquals(2.5, review.ease, 0.0001)
        assertEquals(2, review.repetitions)
        assertEquals(0, review.lapses)
        assertEquals("2026-12-22T08:00:00Z", review.lastReviewedAt)
        assertNull(review.snoozedUntil)
        assertEquals("2026-12-22T08:00:05Z", review.updatedAt)

        val fresh = page.items[1]
        assertEquals(102L, fresh.wordId)
        assertEquals("new", fresh.state)
        assertNull(fresh.lastReviewedAt)
        assertEquals("2027-01-21T08:00:00Z", fresh.snoozedUntil)
    }

    @Test
    fun progressListResponse_toleratesEmptyPageAndUnknownFields() {
        val empty = AppJson.instance.decodeFromString<ProgressListResponse>("""{"items":[],"nextCursor":""}""")
        assertTrue(empty.items.isEmpty())
        assertEquals("", empty.nextCursor)

        val extra = AppJson.instance.decodeFromString<ProgressListResponse>(
            """{"items":[{"wordId":7,"state":"review","dueAt":"2026-12-25T08:00:00Z","ease":2.5,"intervalDays":1.5,"futureField":1}],"nextCursor":"c2","total":1}""",
        )
        assertEquals(1, extra.items.size)
        assertEquals(7L, extra.items[0].wordId)
        assertNull(extra.items[0].lastReviewedAt)
        assertEquals(1.5, extra.items[0].intervalDays, 0.0001)
        assertEquals("c2", extra.nextCursor)
    }

    @Test
    fun progressDto_mapsToLocalEntityAsClean() {
        val entity = ProgressDto(
            wordId = 101L,
            state = "review",
            dueAt = "2026-12-25T08:00:00Z",
            intervalDays = 3.0,
            ease = 2.5,
            repetitions = 2,
            lapses = 1,
            lastReviewedAt = "2026-12-22T08:00:00Z",
            snoozedUntil = "2027-01-21T08:00:00Z",
            updatedAt = "2026-12-22T08:00:05Z",
        ).toEntity()
        assertEquals(101L, entity.wordId)
        assertEquals("review", entity.state)
        assertEquals(3.0, entity.intervalDays, 0.0001)
        assertEquals(2.5, entity.ease, 0.0001)
        assertEquals(2, entity.repetitions)
        assertEquals(1, entity.lapses)
        assertFalse(entity.dirty)
        assertEquals(ms("2026-12-25T08:00:00Z"), entity.dueAt)
        assertEquals(ms("2026-12-22T08:00:00Z"), entity.lastReviewedAt)
        assertEquals(ms("2027-01-21T08:00:00Z"), entity.snoozedUntil)
        assertEquals(ms("2026-12-22T08:00:05Z"), entity.updatedAt)

        // 从未复习过、未 snooze 的词：null 时间字段映射为 0
        val fresh = ProgressDto(wordId = 101L, state = "new", dueAt = "2026-12-22T08:00:00Z", ease = 2.5).toEntity()
        assertEquals(0L, fresh.lastReviewedAt)
        assertEquals(0L, fresh.snoozedUntil)
        assertEquals(0.0, fresh.intervalDays, 0.0001)
        assertFalse(fresh.dirty)
    }

    @Test
    fun remoteProgress_appliesWhenLocalRowIsMissingOrClean() {
        // 换机 / 重装后本地没有该词的进度 → 写入
        assertTrue(SyncPlanner.shouldApplyRemoteProgress(101L, null))
        // 本地行已同步（非 dirty）→ 以服务端为准（多设备）
        assertTrue(SyncPlanner.shouldApplyRemoteProgress(101L, local(101L, dirty = false)))
    }

    @Test
    fun remoteProgress_keepsDirtyRowsAndNeverTouchesLocalOnlyWords() {
        // 本地有未上传的变更 → 保留本地状态，由上传步骤同步
        assertFalse(SyncPlanner.shouldApplyRemoteProgress(101L, local(101L, dirty = true)))
        // 本地词（单词本“加入学习”的负 id 词等）不参与同步
        assertFalse(SyncPlanner.shouldApplyRemoteProgress(-5L, null))
        assertFalse(SyncPlanner.shouldApplyRemoteProgress(-5L, local(-5L, dirty = false)))
        assertFalse(SyncPlanner.shouldApplyRemoteProgress(0L, null))
    }
}
