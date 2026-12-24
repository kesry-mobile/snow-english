package com.kesry.snowenglish

import com.kesry.snowenglish.data.remote.AuthResponse
import com.kesry.snowenglish.data.remote.UpdateWordbookRequest
import com.kesry.snowenglish.sync.SyncPlanner
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.AppResult
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive

/** 待同步队列 payload 编解码、分批、去重的单元测试（SyncQueueTest）。 */
class SyncPlannerTest {
    @Test
    fun progressPayload_roundTrip() {
        val payload = SyncPlanner.progressPayload(101L)
        assertEquals(101L, SyncPlanner.parseProgressWordId(payload))
    }

    @Test
    fun checkinPayload_roundTrip() {
        val payload = SyncPlanner.checkinPayload("2026-12-22")
        assertEquals("2026-12-22", SyncPlanner.parseCheckinDate(payload))
    }

    @Test
    fun wordbookPayload_roundTrip() {
        val payload = SyncPlanner.wordbookPayload(55L, "mastered")
        val parsed = SyncPlanner.parseWordbookPayload(payload)
        assertEquals(55L, parsed?.id)
        assertEquals("mastered", parsed?.status)
        assertFalse(parsed?.clearSnooze ?: true)
    }

    @Test
    fun wordbookPayload_clearSnooze_roundTrip() {
        val payload = SyncPlanner.wordbookPayload(55L, "learning", clearSnooze = true)
        val parsed = SyncPlanner.parseWordbookPayload(payload)
        assertEquals(55L, parsed?.id)
        assertEquals("learning", parsed?.status)
        assertNull(parsed?.snoozedUntil)
        assertTrue(parsed?.clearSnooze ?: false)
    }

    @Test
    fun wordbookPayload_oldQueueItems_decodeWithoutClearSnooze() {
        // v0.9.0 及之前写入的队列项没有 clearSnooze 字段。
        val parsed = SyncPlanner.parseWordbookPayload("""{"id":7,"status":"learning"}""")
        assertEquals(7L, parsed?.id)
        assertFalse(parsed?.clearSnooze ?: true)
    }

    @Test
    fun updateWordbookRequest_serializesExplicitNullOnlyWhenClearingSnooze() {
        val omitted = AppJson.instance.encodeToString(UpdateWordbookRequest.serializer(), UpdateWordbookRequest(status = "learning"))
        assertEquals("""{"status":"learning"}""", omitted)

        val clearing = AppJson.instance.encodeToString(
            UpdateWordbookRequest.serializer(),
            UpdateWordbookRequest(status = "learning", snoozedUntil = JsonNull),
        )
        assertEquals("""{"status":"learning","snoozedUntil":null}""", clearing)

        val snoozed = AppJson.instance.encodeToString(
            UpdateWordbookRequest.serializer(),
            UpdateWordbookRequest(status = "learning", snoozedUntil = JsonPrimitive("2027-01-21T00:00:00Z")),
        )
        assertEquals("""{"status":"learning","snoozedUntil":"2027-01-21T00:00:00Z"}""", snoozed)
    }

    @Test
    fun isPoisonPendingItem_onlyForNonRetryableClientErrors() {
        fun failure(status: Int) = AppResult.Failure("x", httpStatus = status)

        assertTrue(SyncPlanner.isPoisonPendingItem(failure(400)))
        assertTrue(SyncPlanner.isPoisonPendingItem(failure(404)))
        assertFalse(SyncPlanner.isPoisonPendingItem(failure(401)))
        assertFalse(SyncPlanner.isPoisonPendingItem(failure(403)))
        assertFalse(SyncPlanner.isPoisonPendingItem(failure(429)))
        assertFalse(SyncPlanner.isPoisonPendingItem(failure(500)))
        assertFalse(SyncPlanner.isPoisonPendingItem(AppResult.Failure("网络连接失败", code = "NETWORK", retryable = true)))
    }

    @Test
    fun authResponse_pendingRegistration_hasNoToken() {
        val pending = AppJson.instance.decodeFromString<AuthResponse>(
            """{"pending":true,"user":{"id":3,"username":"carol"}}""",
        )
        assertTrue(pending.pending)
        assertEquals("", pending.token)
    }

    @Test
    fun invalidPayload_returnsNull() {
        assertNull(SyncPlanner.parseProgressWordId("not-json"))
        assertNull(SyncPlanner.parseCheckinDate("{}"))
        assertNull(SyncPlanner.parseWordbookPayload("[]"))
    }

    @Test
    fun chunk_splitsByBatchSize() {
        val ids = (1L..1200L).toList()
        val chunks = SyncPlanner.chunk(ids)
        assertEquals(3, chunks.size)
        assertEquals(500, chunks[0].size)
        assertEquals(500, chunks[1].size)
        assertEquals(200, chunks[2].size)
        assertEquals(ids, chunks.flatten())
    }

    @Test
    fun chunk_handlesEmptyAndCustomSizes() {
        assertEquals(emptyList<List<Long>>(), SyncPlanner.chunk(emptyList<Long>()))
        assertEquals(2, SyncPlanner.chunk(listOf(1, 2, 3), size = 2).size)
        assertEquals(listOf(listOf(1), listOf(2), listOf(3)), SyncPlanner.chunk(listOf(1, 2, 3), size = 0))
    }

    @Test
    fun distinctCheckinDates_dedupesAndKeepsOrder() {
        val payloads = listOf(
            SyncPlanner.checkinPayload("2026-12-22"),
            SyncPlanner.checkinPayload("2026-12-21"),
            SyncPlanner.checkinPayload("2026-12-22"),
            "broken",
            SyncPlanner.checkinPayload("2026-12-21"),
        )
        assertEquals(listOf("2026-12-22", "2026-12-21"), SyncPlanner.distinctCheckinDates(payloads))
    }

    @Test
    fun progressWordIds_extractsDistinctIds() {
        val payloads = listOf(
            SyncPlanner.progressPayload(3L),
            SyncPlanner.progressPayload(1L),
            SyncPlanner.progressPayload(3L),
            "broken",
        )
        assertEquals(listOf(3L, 1L), SyncPlanner.progressWordIds(payloads))
    }

    @Test
    fun batchSizeConstant_matchesApiLimit() {
        assertEquals(500, SyncPlanner.PROGRESS_BATCH_SIZE)
    }
}
