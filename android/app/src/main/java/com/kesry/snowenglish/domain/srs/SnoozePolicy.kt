package com.kesry.snowenglish.domain.srs

/**
 * “已记住”策略（v0.3.0）：点击后 30 天内不再推送该词。
 * 纯逻辑，便于单元测试（SnoozePolicyTest）。
 */
object SnoozePolicy {
    const val SNOOZE_DAYS: Int = 30
    const val DAY_MS: Long = 24 * 60 * 60 * 1000L

    /** snoozeUntil = now + days 天（默认 30 天）。 */
    fun snoozeUntil(now: Long, days: Int = SNOOZE_DAYS): Long =
        now + days.coerceAtLeast(0) * DAY_MS

    /**
     * 已记住后的进度状态：state = REVIEW、dueAt = snoozedUntil、lastReviewedAt = now；
     * ease / intervalDays / repetitions / lapses 保持不变（不是一次复习评分）。
     */
    fun snooze(current: SrsState, now: Long, snoozeUntil: Long): SrsState = current.copy(
        state = CardState.REVIEW,
        dueAt = snoozeUntil,
        lastReviewedAt = now,
    )

    /** snoozedUntil > now 表示仍在静默期内。 */
    fun isSnoozed(snoozedUntil: Long, now: Long): Boolean = snoozedUntil > now

    /** 优先队列兜底过滤：已掌握或静默期内的词不再推送（服务端已过滤，本地再校验一次）。 */
    fun shouldSkip(state: CardState, snoozedUntil: Long, now: Long): Boolean =
        state == CardState.MASTERED || isSnoozed(snoozedUntil, now)
}
