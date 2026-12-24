package com.kesry.snowenglish

import com.kesry.snowenglish.data.remote.TimezoneOffset
import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.Instant
import java.util.TimeZone

/** v0.9.1：X-Timezone-Offset 的偏移计算（分钟，UTC 以东为正；夏令时按具体时刻计算）。 */
class TimezoneOffsetTest {
    private val january = Instant.parse("2026-01-15T12:00:00Z").toEpochMilli()
    private val july = Instant.parse("2026-07-15T12:00:00Z").toEpochMilli()

    @Test
    fun headerName_matchesServerContract() {
        assertEquals("X-Timezone-Offset", TimezoneOffset.HEADER_NAME)
    }

    @Test
    fun minutesEastOfUtc_fixedOffsetZones() {
        assertEquals(480, TimezoneOffset.minutesEastOfUtc(TimeZone.getTimeZone("Asia/Shanghai"), january))
        assertEquals(0, TimezoneOffset.minutesEastOfUtc(TimeZone.getTimeZone("UTC"), january))
        assertEquals(330, TimezoneOffset.minutesEastOfUtc(TimeZone.getTimeZone("Asia/Kolkata"), july))
        val auckland = TimeZone.getTimeZone("Pacific/Auckland")
        assertEquals(780, TimezoneOffset.minutesEastOfUtc(auckland, january)) // NZDT，UTC+13
        assertEquals(720, TimezoneOffset.minutesEastOfUtc(auckland, july)) // NZST，UTC+12
    }

    @Test
    fun minutesEastOfUtc_followsDaylightSavingOfTheGivenInstant() {
        val newYork = TimeZone.getTimeZone("America/New_York")
        assertEquals(-300, TimezoneOffset.minutesEastOfUtc(newYork, january)) // EST，UTC−5
        assertEquals(-240, TimezoneOffset.minutesEastOfUtc(newYork, july)) // EDT，UTC−4

        val london = TimeZone.getTimeZone("Europe/London")
        assertEquals(0, TimezoneOffset.minutesEastOfUtc(london, january)) // GMT
        assertEquals(60, TimezoneOffset.minutesEastOfUtc(london, july)) // BST
    }
}
