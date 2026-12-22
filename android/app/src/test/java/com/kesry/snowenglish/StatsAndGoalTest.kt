package com.kesry.snowenglish

import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.stats.GoalCalculator
import com.kesry.snowenglish.domain.stats.StatsCalculator
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate

class StatsCalculatorTest {
    private val today = LocalDate.of(2026, 12, 22)

    private fun active(vararg dates: String) = dates.map { LocalDate.parse(it) }.toSet()

    @Test
    fun streak_emptyWhenNoActivity() {
        assertEquals(0, StatsCalculator.streak(today, emptySet()))
    }

    @Test
    fun streak_countsConsecutiveDaysEndingToday() {
        val dates = active("2026-12-20", "2026-12-21", "2026-12-22")
        assertEquals(3, StatsCalculator.streak(today, dates))
    }

    @Test
    fun streak_countsFromYesterdayWhenTodayNotCheckedIn() {
        val dates = active("2026-12-19", "2026-12-20", "2026-12-21")
        assertEquals(3, StatsCalculator.streak(today, dates))
    }

    @Test
    fun streak_zeroWhenTodayAndYesterdayMissing() {
        val dates = active("2026-12-19", "2026-12-20")
        assertEquals(0, StatsCalculator.streak(today, dates))
    }

    @Test
    fun streak_stopsAtGap() {
        val dates = active("2026-12-18", "2026-12-20", "2026-12-21", "2026-12-22")
        assertEquals(3, StatsCalculator.streak(today, dates))
    }

    @Test
    fun longestStreak_findsLongestRun() {
        val dates = active("2026-12-01", "2026-12-02", "2026-12-03", "2026-12-05", "2026-12-06")
        assertEquals(3, StatsCalculator.longestStreak(dates))
    }

    @Test
    fun longestStreak_singleDay() {
        assertEquals(1, StatsCalculator.longestStreak(active("2026-12-22")))
        assertEquals(0, StatsCalculator.longestStreak(emptySet()))
    }

    @Test
    fun longestStreak_ignoresYearBoundaryGapsCorrectly() {
        val dates = active("2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02")
        assertEquals(4, StatsCalculator.longestStreak(dates))
    }

    @Test
    fun lastDays_fillsMissingDaysWithZeroStats() {
        val stats = mapOf(
            "2026-12-22" to DailyStats(date = "2026-12-22", learned = 5, reviewed = 3),
            "2026-12-20" to DailyStats(date = "2026-12-20", learned = 2),
        )
        val days = StatsCalculator.lastDays(today, stats, 7)
        assertEquals(7, days.size)
        assertEquals("2026-12-16", days.first().date)
        assertEquals("2026-12-22", days.last().date)
        assertEquals(8, days.last().total)
        assertEquals(0, days[5].total) // 2026-12-21 无记录
        assertEquals(2, days[4].learned) // 2026-12-20
        assertTrue(days.all { it.date.isNotBlank() })
    }

    @Test
    fun totalLearned_sumsDailyLearned() {
        val stats = listOf(
            DailyStats(date = "2026-12-20", learned = 5, reviewed = 10),
            DailyStats(date = "2026-12-21", learned = 3),
        )
        assertEquals(8, StatsCalculator.totalLearned(stats))
    }

    @Test
    fun hasActivity_requiresLearnedOrReviewed() {
        assertTrue(StatsCalculator.hasActivity(DailyStats(date = "2026-12-22", learned = 1)))
        assertTrue(StatsCalculator.hasActivity(DailyStats(date = "2026-12-22", reviewed = 1)))
        assertFalse(StatsCalculator.hasActivity(DailyStats(date = "2026-12-22")))
    }
}

class GoalCalculatorTest {
    @Test
    fun progress_isClampedBetweenZeroAndOne() {
        assertEquals(0f, GoalCalculator.progress(0, 0, 20), 0.0001f)
        assertEquals(0.5f, GoalCalculator.progress(4, 6, 20), 0.0001f)
        assertEquals(1f, GoalCalculator.progress(30, 10, 20), 0.0001f)
        assertEquals(0f, GoalCalculator.progress(5, 5, 0), 0.0001f)
    }

    @Test
    fun isGoalMet_usesLearnedPlusReviewed() {
        assertTrue(GoalCalculator.isGoalMet(10, 10, 20))
        assertTrue(GoalCalculator.isGoalMet(25, 0, 20))
        assertFalse(GoalCalculator.isGoalMet(9, 10, 20))
        assertFalse(GoalCalculator.isGoalMet(0, 0, 0))
    }

    @Test
    fun remainingNew_subtractsLearnedFromGoal() {
        assertEquals(15, GoalCalculator.remainingNew(5, 20))
        assertEquals(0, GoalCalculator.remainingNew(25, 20))
    }

    @Test
    fun newToLearn_isLimitedByBothAvailableWordsAndRemainingGoal() {
        assertEquals(15, GoalCalculator.newToLearn(100, 5, 20))
        assertEquals(8, GoalCalculator.newToLearn(8, 5, 20))
        assertEquals(0, GoalCalculator.newToLearn(100, 20, 20))
        assertEquals(0, GoalCalculator.newToLearn(-1, 5, 20))
    }
}
