package com.kesry.snowenglish.domain.srs

import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToLong

/** 自评选项：忘记 / 模糊 / 记得。 */
enum class Rating { AGAIN, HARD, GOOD }

/** 记忆状态，apiValue 与服务端接口取值一致（new/learning/review/relearning/mastered）。 */
enum class CardState(val apiValue: String) {
    NEW("new"),
    LEARNING("learning"),
    REVIEW("review"),
    RELEARNING("relearning"),
    MASTERED("mastered"),
    ;

    companion object {
        fun fromApi(value: String?): CardState =
            entries.firstOrNull { it.apiValue == value?.trim()?.lowercase() } ?: NEW
    }
}

data class SrsState(
    val state: CardState = CardState.NEW,
    val ease: Double = 2.5,
    val intervalDays: Double = 0.0,
    val repetitions: Int = 0,
    val lapses: Int = 0,
    val dueAt: Long = 0L,
    val lastReviewedAt: Long = 0L,
)

/**
 * SRS 调度器，严格实现 docs/design/android.md 第 5 节规则。
 *
 * 规则摘要（now 为 UTC 毫秒）：
 * - AGAIN：lapses++，ease = max(1.3, ease-0.2)，repetitions=0，intervalDays=0，
 *   state = LEARNING（原为 REVIEW/MASTERED 时 RELEARNING），dueAt = now + 10 分钟。
 * - HARD：ease = max(1.3, ease-0.15)，intervalDays = max(1.0, intervalDays*1.2)，repetitions++，
 *   dueAt = now + intervalDays 天（取整到天），state = LEARNING（repetitions<2）否则 REVIEW。
 * - GOOD：repetitions==0 → 1 天；==1 → 3 天；否则 min(365, intervalDays*ease)；repetitions++，
 *   dueAt = now + intervalDays 天；state = REVIEW（LEARNING/NEW 且 repetitions≥2，其余 REVIEW/RELEARNING 归位为 REVIEW）。
 * - 掌握：state == REVIEW 且 intervalDays >= 21 且 repetitions >= 4 → MASTERED。
 */
object SrsScheduler {
    const val MIN_EASE: Double = 1.3
    const val MAX_INTERVAL_DAYS: Double = 365.0
    const val RELEARN_DELAY_MS: Long = 10 * 60 * 1000L
    const val DAY_MS: Long = 24 * 60 * 60 * 1000L
    const val MASTERED_MIN_INTERVAL_DAYS: Double = 21.0
    const val MASTERED_MIN_REPETITIONS: Int = 4
    const val DEFAULT_EASE: Double = 2.5

    fun review(current: SrsState, rating: Rating, now: Long): SrsState = when (rating) {
        Rating.AGAIN -> again(current, now)
        Rating.HARD -> hard(current, now)
        Rating.GOOD -> good(current, now)
    }

    /** 间隔天数取整到天换算为毫秒，至少 1 天。 */
    fun intervalToDueMs(intervalDays: Double): Long {
        val days = intervalDays.roundToLong().coerceAtLeast(1L)
        return days * DAY_MS
    }

    private fun again(s: SrsState, now: Long): SrsState {
        val state = if (s.state == CardState.REVIEW || s.state == CardState.MASTERED) {
            CardState.RELEARNING
        } else {
            CardState.LEARNING
        }
        return s.copy(
            state = state,
            ease = max(MIN_EASE, s.ease - 0.2),
            intervalDays = 0.0,
            repetitions = 0,
            lapses = s.lapses + 1,
            dueAt = now + RELEARN_DELAY_MS,
            lastReviewedAt = now,
        )
    }

    private fun hard(s: SrsState, now: Long): SrsState {
        val interval = max(1.0, s.intervalDays * 1.2)
        val repetitions = s.repetitions + 1
        val state = if (repetitions < 2) CardState.LEARNING else CardState.REVIEW
        val next = s.copy(
            state = state,
            ease = max(MIN_EASE, s.ease - 0.15),
            intervalDays = interval,
            repetitions = repetitions,
            dueAt = now + intervalToDueMs(interval),
            lastReviewedAt = now,
        )
        return maybeMastered(next)
    }

    private fun good(s: SrsState, now: Long): SrsState {
        val interval = when (s.repetitions) {
            0 -> 1.0
            1 -> 3.0
            else -> min(MAX_INTERVAL_DAYS, s.intervalDays * s.ease)
        }
        val repetitions = s.repetitions + 1
        val state = when (s.state) {
            CardState.NEW, CardState.LEARNING -> if (repetitions >= 2) CardState.REVIEW else CardState.LEARNING
            else -> CardState.REVIEW
        }
        val next = s.copy(
            state = state,
            intervalDays = interval,
            repetitions = repetitions,
            dueAt = now + intervalToDueMs(interval),
            lastReviewedAt = now,
        )
        return maybeMastered(next)
    }

    private fun maybeMastered(s: SrsState): SrsState =
        if (s.state == CardState.REVIEW &&
            s.intervalDays >= MASTERED_MIN_INTERVAL_DAYS &&
            s.repetitions >= MASTERED_MIN_REPETITIONS
        ) {
            s.copy(state = CardState.MASTERED)
        } else {
            s
        }
}
