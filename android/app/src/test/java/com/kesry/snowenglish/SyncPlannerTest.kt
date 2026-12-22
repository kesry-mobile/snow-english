package com.kesry.snowenglish

import com.kesry.snowenglish.sync.SyncPlanner
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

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
