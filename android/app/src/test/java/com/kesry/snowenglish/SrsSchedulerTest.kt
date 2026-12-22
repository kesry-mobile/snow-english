package com.kesry.snowenglish

import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.srs.Rating
import com.kesry.snowenglish.domain.srs.SrsScheduler
import com.kesry.snowenglish.domain.srs.SrsState
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * SrsScheduler 单元测试：覆盖 docs/design/android.md 第 5 节的全部分支与边界
 * （AGAIN/HARD/GOOD、ease 下限、间隔上限、取整到天、掌握判定）。
 */
class SrsSchedulerTest {
    private val now = 1_700_000_000_000L
    private val day = SrsScheduler.DAY_MS
    private val tenMinutes = 10 * 60 * 1000L

    private fun state(
        state: CardState = CardState.NEW,
        ease: Double = 2.5,
        intervalDays: Double = 0.0,
        repetitions: Int = 0,
        lapses: Int = 0,
    ) = SrsState(
        state = state,
        ease = ease,
        intervalDays = intervalDays,
        repetitions = repetitions,
        lapses = lapses,
        dueAt = 0L,
        lastReviewedAt = 0L,
    )

    // ── GOOD ──────────────────────────────────────────────────────────

    @Test
    fun good_onNewWord_entersLearningWithOneDayInterval() {
        val next = SrsScheduler.review(state(), Rating.GOOD, now)
        assertEquals(CardState.LEARNING, next.state)
        assertEquals(1.0, next.intervalDays, 0.0001)
        assertEquals(1, next.repetitions)
        assertEquals(0, next.lapses)
        assertEquals(2.5, next.ease, 0.0001)
        assertEquals(now + day, next.dueAt)
        assertEquals(now, next.lastReviewedAt)
    }

    @Test
    fun good_secondReview_usesThreeDayIntervalAndEntersReview() {
        val current = state(state = CardState.LEARNING, intervalDays = 1.0, repetitions = 1)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(3.0, next.intervalDays, 0.0001)
        assertEquals(2, next.repetitions)
        assertEquals(now + 3 * day, next.dueAt)
    }

    @Test
    fun good_thirdReview_multipliesIntervalByEase() {
        val current = state(state = CardState.REVIEW, intervalDays = 3.0, repetitions = 2)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(7.5, next.intervalDays, 0.0001)
        assertEquals(3, next.repetitions)
        assertEquals(2.5, next.ease, 0.0001)
    }

    @Test
    fun good_dueAt_roundsIntervalToWholeDays() {
        // 3 * 2.5 = 7.5 天 → 取整为 8 天
        val current = state(state = CardState.REVIEW, intervalDays = 3.0, repetitions = 2)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(now + 8 * day, next.dueAt)
    }

    @Test
    fun good_intervalIsCappedAt365Days() {
        val current = state(state = CardState.REVIEW, intervalDays = 300.0, repetitions = 5)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(365.0, next.intervalDays, 0.0001)
        assertEquals(now + 365 * day, next.dueAt)
        // 间隔 365 天且重复 6 次 → 掌握
        assertEquals(CardState.MASTERED, next.state)
    }

    @Test
    fun good_mastersCard_whenIntervalAtLeast21AndRepetitionsAtLeast4() {
        // 14 * 1.5 = 21 天（精确边界），repetitions 3 → 4
        val current = state(state = CardState.REVIEW, ease = 1.5, intervalDays = 14.0, repetitions = 3)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(21.0, next.intervalDays, 0.0001)
        assertEquals(4, next.repetitions)
        assertEquals(CardState.MASTERED, next.state)
    }

    @Test
    fun good_notMastered_whenIntervalBelow21() {
        // 13.9 * 1.5 = 20.85 天 < 21
        val current = state(state = CardState.REVIEW, ease = 1.5, intervalDays = 13.9, repetitions = 3)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(4, next.repetitions)
        assertEquals(CardState.REVIEW, next.state)
    }

    @Test
    fun good_notMastered_whenRepetitionsBelow4() {
        // 30 * 1.5 = 45 天 ≥ 21，但 repetitions 2 → 3 < 4
        val current = state(state = CardState.REVIEW, ease = 1.5, intervalDays = 30.0, repetitions = 2)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(45.0, next.intervalDays, 0.0001)
        assertEquals(3, next.repetitions)
        assertEquals(CardState.REVIEW, next.state)
    }

    @Test
    fun good_onRelearning_returnsToReview() {
        val current = state(state = CardState.RELEARNING, intervalDays = 0.0, repetitions = 0)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(1.0, next.intervalDays, 0.0001)
        assertEquals(1, next.repetitions)
        assertEquals(now + day, next.dueAt)
    }

    @Test
    fun good_onMastered_staysReviewThenMastersAgain() {
        val current = state(state = CardState.MASTERED, intervalDays = 30.0, repetitions = 5)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(75.0, next.intervalDays, 0.0001)
        assertEquals(6, next.repetitions)
        assertEquals(CardState.MASTERED, next.state)
    }

    @Test
    fun good_preservesEaseAndLapses() {
        val current = state(state = CardState.REVIEW, ease = 1.8, intervalDays = 5.0, repetitions = 3, lapses = 2)
        val next = SrsScheduler.review(current, Rating.GOOD, now)
        assertEquals(1.8, next.ease, 0.0001)
        assertEquals(2, next.lapses)
    }

    // ── HARD ──────────────────────────────────────────────────────────

    @Test
    fun hard_onNewWord_entersLearning() {
        val next = SrsScheduler.review(state(), Rating.HARD, now)
        assertEquals(CardState.LEARNING, next.state)
        assertEquals(2.35, next.ease, 0.0001)
        assertEquals(1.0, next.intervalDays, 0.0001)
        assertEquals(1, next.repetitions)
        assertEquals(now + day, next.dueAt)
        assertEquals(now, next.lastReviewedAt)
    }

    @Test
    fun hard_secondReview_entersReviewWithGrownInterval() {
        val current = state(state = CardState.LEARNING, intervalDays = 1.0, repetitions = 1)
        val next = SrsScheduler.review(current, Rating.HARD, now)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(1.2, next.intervalDays, 0.0001)
        assertEquals(2, next.repetitions)
        assertEquals(2.35, next.ease, 0.0001)
        // 1.2 天取整为 1 天
        assertEquals(now + day, next.dueAt)
    }

    @Test
    fun hard_onReview_growsIntervalBy20Percent() {
        val current = state(state = CardState.REVIEW, intervalDays = 10.0, repetitions = 3)
        val next = SrsScheduler.review(current, Rating.HARD, now)
        assertEquals(CardState.REVIEW, next.state)
        assertEquals(12.0, next.intervalDays, 0.0001)
        assertEquals(4, next.repetitions)
        assertEquals(2.35, next.ease, 0.0001)
        assertEquals(now + 12 * day, next.dueAt)
    }

    @Test
    fun hard_respectsEaseFloor() {
        val next = SrsScheduler.review(state(ease = 1.4), Rating.HARD, now)
        assertEquals(1.3, next.ease, 0.0001)
    }

    @Test
    fun hard_canReachMastered() {
        // 20 * 1.2 = 24 ≥ 21，repetitions 4 → 5
        val current = state(state = CardState.REVIEW, intervalDays = 20.0, repetitions = 4)
        val next = SrsScheduler.review(current, Rating.HARD, now)
        assertEquals(24.0, next.intervalDays, 0.0001)
        assertEquals(5, next.repetitions)
        assertEquals(CardState.MASTERED, next.state)
    }

    @Test
    fun hard_intervalMinimumIsOneDay() {
        val current = state(state = CardState.LEARNING, intervalDays = 0.0, repetitions = 0)
        val next = SrsScheduler.review(current, Rating.HARD, now)
        assertEquals(1.0, next.intervalDays, 0.0001)
    }

    // ── AGAIN ─────────────────────────────────────────────────────────

    @Test
    fun again_onNewWord_entersLearningWithTenMinuteDelay() {
        val next = SrsScheduler.review(state(), Rating.AGAIN, now)
        assertEquals(CardState.LEARNING, next.state)
        assertEquals(1, next.lapses)
        assertEquals(2.3, next.ease, 0.0001)
        assertEquals(0.0, next.intervalDays, 0.0001)
        assertEquals(0, next.repetitions)
        assertEquals(now + tenMinutes, next.dueAt)
        assertEquals(now, next.lastReviewedAt)
    }

    @Test
    fun again_onLearning_staysLearning() {
        val current = state(state = CardState.LEARNING, intervalDays = 1.0, repetitions = 1)
        val next = SrsScheduler.review(current, Rating.AGAIN, now)
        assertEquals(CardState.LEARNING, next.state)
        assertEquals(1, next.lapses)
        assertEquals(0, next.repetitions)
        assertEquals(0.0, next.intervalDays, 0.0001)
        assertEquals(now + tenMinutes, next.dueAt)
    }

    @Test
    fun again_onReview_entersRelearning() {
        val current = state(state = CardState.REVIEW, intervalDays = 30.0, repetitions = 5, lapses = 1)
        val next = SrsScheduler.review(current, Rating.AGAIN, now)
        assertEquals(CardState.RELEARNING, next.state)
        assertEquals(2, next.lapses)
        assertEquals(0, next.repetitions)
        assertEquals(0.0, next.intervalDays, 0.0001)
        assertEquals(2.3, next.ease, 0.0001)
        assertEquals(now + tenMinutes, next.dueAt)
    }

    @Test
    fun again_onMastered_entersRelearning() {
        val current = state(state = CardState.MASTERED, intervalDays = 60.0, repetitions = 6)
        val next = SrsScheduler.review(current, Rating.AGAIN, now)
        assertEquals(CardState.RELEARNING, next.state)
        assertEquals(1, next.lapses)
        assertEquals(2.3, next.ease, 0.0001)
    }

    @Test
    fun again_onRelearning_becomesLearning() {
        val current = state(state = CardState.RELEARNING, repetitions = 0)
        val next = SrsScheduler.review(current, Rating.AGAIN, now)
        assertEquals(CardState.LEARNING, next.state)
        assertEquals(1, next.lapses)
    }

    @Test
    fun again_respectsEaseFloor() {
        val next = SrsScheduler.review(state(ease = 1.35), Rating.AGAIN, now)
        assertEquals(1.3, next.ease, 0.0001)
    }

    @Test
    fun again_atEaseFloor_keepsFloor() {
        val next = SrsScheduler.review(state(ease = 1.3), Rating.AGAIN, now)
        assertEquals(1.3, next.ease, 0.0001)
    }

    // ── 工具函数与边界 ────────────────────────────────────────────────

    @Test
    fun intervalToDueMs_roundsToWholeDaysWithMinimumOneDay() {
        assertEquals(8 * day, SrsScheduler.intervalToDueMs(7.5))
        assertEquals(3 * day, SrsScheduler.intervalToDueMs(3.4))
        assertEquals(day, SrsScheduler.intervalToDueMs(0.2))
        assertEquals(day, SrsScheduler.intervalToDueMs(0.0))
        assertEquals(365 * day, SrsScheduler.intervalToDueMs(365.0))
    }

    @Test
    fun defaultState_isNewWithStandardEase() {
        val srs = SrsState()
        assertEquals(CardState.NEW, srs.state)
        assertEquals(2.5, srs.ease, 0.0001)
        assertEquals(0.0, srs.intervalDays, 0.0001)
        assertEquals(0, srs.repetitions)
        assertEquals(0, srs.lapses)
        assertEquals(0L, srs.dueAt)
        assertEquals(0L, srs.lastReviewedAt)
    }

    @Test
    fun cardState_apiValues_matchServerContract() {
        assertEquals("new", CardState.NEW.apiValue)
        assertEquals("learning", CardState.LEARNING.apiValue)
        assertEquals("review", CardState.REVIEW.apiValue)
        assertEquals("relearning", CardState.RELEARNING.apiValue)
        assertEquals("mastered", CardState.MASTERED.apiValue)
        assertEquals(CardState.REVIEW, CardState.fromApi("review"))
        assertEquals(CardState.NEW, CardState.fromApi("unknown"))
        assertEquals(CardState.NEW, CardState.fromApi(null))
    }

    @Test
    fun fullLearningFlow_newToMastered() {
        // 模拟：新词连续 4 次「记得」，间隔 1 → 3 → 7.5 → 18.75，第 4 次后仍为 REVIEW（reps=4, interval=18.75<21）
        var srs = SrsState()
        srs = SrsScheduler.review(srs, Rating.GOOD, now)
        srs = SrsScheduler.review(srs, Rating.GOOD, now)
        srs = SrsScheduler.review(srs, Rating.GOOD, now)
        srs = SrsScheduler.review(srs, Rating.GOOD, now)
        assertEquals(CardState.REVIEW, srs.state)
        assertEquals(4, srs.repetitions)
        assertEquals(18.75, srs.intervalDays, 0.0001)
        // 第 5 次「记得」：18.75 * 2.5 = 46.875 ≥ 21 → MASTERED
        srs = SrsScheduler.review(srs, Rating.GOOD, now)
        assertEquals(CardState.MASTERED, srs.state)
        assertEquals(5, srs.repetitions)
    }
}
