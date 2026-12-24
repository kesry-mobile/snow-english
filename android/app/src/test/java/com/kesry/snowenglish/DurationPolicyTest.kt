package com.kesry.snowenglish

import com.kesry.snowenglish.domain.stats.DurationPolicy
import org.junit.Assert.assertEquals
import org.junit.Test

/** v0.9.1：学习时长上限（单次会话 ≤ 4 小时，单日累计 ≤ 86400 秒，与服务端打卡校验一致）。 */
class DurationPolicyTest {
    @Test
    fun clampSession_rejectsNegativeAndCapsAtFourHours() {
        assertEquals(0, DurationPolicy.clampSession(-5))
        assertEquals(0, DurationPolicy.clampSession(0))
        assertEquals(600, DurationPolicy.clampSession(600))
        assertEquals(4 * 3600, DurationPolicy.clampSession(10 * 3600))
        assertEquals(4 * 3600, DurationPolicy.clampSession(Int.MAX_VALUE))
    }

    @Test
    fun addSessionDuration_accumulatesWithinLimits() {
        assertEquals(600, DurationPolicy.addSessionDuration(0, 600))
        assertEquals(1_200, DurationPolicy.addSessionDuration(600, 600))
    }

    @Test
    fun addSessionDuration_neverExceedsOneDay() {
        assertEquals(86_400, DurationPolicy.addSessionDuration(86_000, 3_600))
        assertEquals(86_400, DurationPolicy.addSessionDuration(200_000, 60))
        assertEquals(86_400, DurationPolicy.addSessionDuration(Int.MAX_VALUE, Int.MAX_VALUE))
    }

    @Test
    fun addSessionDuration_treatsNegativeInputsAsZero() {
        assertEquals(0, DurationPolicy.addSessionDuration(-10, -10))
        assertEquals(60, DurationPolicy.addSessionDuration(-10, 60))
        assertEquals(30, DurationPolicy.addSessionDuration(30, -100))
    }
}
