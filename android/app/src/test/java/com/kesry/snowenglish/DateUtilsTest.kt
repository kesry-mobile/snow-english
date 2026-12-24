package com.kesry.snowenglish

import com.kesry.snowenglish.util.DateUtils
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime

class DateUtilsTest {
    @Test
    fun todayLocal_usesGivenTimeZone() {
        val now = Instant.parse("2026-12-22T23:30:00Z").toEpochMilli()
        assertEquals("2026-12-22", DateUtils.todayLocal(now, ZoneId.of("UTC")))
        assertEquals("2026-12-23", DateUtils.todayLocal(now, ZoneId.of("Asia/Shanghai")))
    }

    @Test
    fun rfc3339_roundTrip() {
        val ms = 1_700_000_000_000L
        val text = DateUtils.formatRfc3339(ms)
        assertEquals("2023-11-14T22:13:20Z", text)
        assertEquals(ms, DateUtils.parseRfc3339(text))
    }

    @Test
    fun parseRfc3339_supportsOffsetDateTime() {
        val expected = Instant.parse("2026-12-22T00:00:00Z").toEpochMilli()
        assertEquals(expected, DateUtils.parseRfc3339("2026-12-22T08:00:00+08:00"))
    }

    @Test
    fun parseRfc3339_returnsZeroForInvalidValues() {
        assertEquals(0L, DateUtils.parseRfc3339(null))
        assertEquals(0L, DateUtils.parseRfc3339(""))
        assertEquals(0L, DateUtils.parseRfc3339("not-a-date"))
    }

    @Test
    fun lastNDates_returnsAscendingDatesEndingToday() {
        val dates = DateUtils.lastNDates(7, LocalDate.of(2026, 12, 22))
        assertEquals(7, dates.size)
        assertEquals("2026-12-16", dates.first())
        assertEquals("2026-12-22", dates.last())
        assertEquals("2026-12-19", dates[3])
    }

    @Test
    fun lastNDates_handlesNonPositiveCount() {
        assertEquals(emptyList<String>(), DateUtils.lastNDates(0, LocalDate.of(2026, 12, 22)))
        assertEquals(emptyList<String>(), DateUtils.lastNDates(-3, LocalDate.of(2026, 12, 22)))
    }

    @Test
    fun parseDate_acceptsIsoDateOnly() {
        assertEquals(LocalDate.of(2026, 12, 22), DateUtils.parseDate("2026-12-22"))
        assertNull(DateUtils.parseDate("2026/12/22"))
        assertNull(DateUtils.parseDate(""))
    }

    @Test
    fun daysBetween_countsCalendarDays() {
        assertEquals(2L, DateUtils.daysBetween("2026-12-20", "2026-12-22"))
        assertEquals(0L, DateUtils.daysBetween("2026-12-22", "2026-12-22"))
        assertNull(DateUtils.daysBetween("bad", "2026-12-22"))
    }

    // ── v0.9.1：本地午夜触发 ───────────────────────────────────────────

    @Test
    fun millisUntilNextLocalMidnight_isRemainingPartOfTheDay() {
        val zone = ZoneId.of("Asia/Shanghai")
        val evening = ZonedDateTime.of(2026, 12, 22, 23, 30, 0, 0, zone).toInstant().toEpochMilli()
        assertEquals(30 * 60 * 1000L, DateUtils.millisUntilNextLocalMidnight(evening, zone))

        val midnight = ZonedDateTime.of(2026, 12, 22, 0, 0, 0, 0, zone).toInstant().toEpochMilli()
        assertEquals(86_400_000L, DateUtils.millisUntilNextLocalMidnight(midnight, zone))
        assertEquals(1_000L, DateUtils.millisUntilNextLocalMidnight(midnight + 86_400_000L - 1_000L, zone))
    }

    @Test
    fun millisUntilNextLocalMidnight_followsCalendarDayAcrossDstTransitions() {
        val zone = ZoneId.of("America/New_York")
        // 2026-03-08：夏令时开始，当天只有 23 小时
        val springStart = ZonedDateTime.of(2026, 3, 8, 0, 0, 0, 0, zone).toInstant().toEpochMilli()
        assertEquals(23 * 3_600_000L, DateUtils.millisUntilNextLocalMidnight(springStart, zone))
        // 2026-11-01：夏令时结束，当天有 25 小时
        val autumnStart = ZonedDateTime.of(2026, 11, 1, 0, 0, 0, 0, zone).toInstant().toEpochMilli()
        assertEquals(25 * 3_600_000L, DateUtils.millisUntilNextLocalMidnight(autumnStart, zone))
    }

    @Test
    fun millisUntilNextLocalMidnight_landsOnLocalMidnightOfTheNextDay() {
        val zone = ZoneId.of("Asia/Shanghai")
        val now = Instant.parse("2026-12-22T16:30:00Z").toEpochMilli() // 本地已是 12-23 00:30
        val next = now + DateUtils.millisUntilNextLocalMidnight(now, zone)
        assertEquals("2026-12-24", DateUtils.todayLocal(next, zone))
        assertEquals("2026-12-23", DateUtils.todayLocal(next - 1L, zone))
    }
}
