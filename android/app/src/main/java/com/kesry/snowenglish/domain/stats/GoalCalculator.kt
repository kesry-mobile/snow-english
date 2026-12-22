package com.kesry.snowenglish.domain.stats

/** 每日目标相关计算（纯函数，便于单元测试）。 */
object GoalCalculator {
    fun progress(learned: Int, reviewed: Int, goal: Int): Float {
        if (goal <= 0) return 0f
        return ((learned + reviewed).toFloat() / goal.toFloat()).coerceIn(0f, 1f)
    }

    fun isGoalMet(learned: Int, reviewed: Int, goal: Int): Boolean =
        goal > 0 && learned + reviewed >= goal

    /** 今天还可计入目标的新学词数（新学数量 = 目标 - 今日已新学，不低于 0）。 */
    fun remainingNew(learned: Int, goal: Int): Int = (goal - learned).coerceAtLeast(0)

    /** 本轮待学新词数 = min(可用新词, 今日剩余新学额度)。 */
    fun newToLearn(availableNew: Int, learned: Int, goal: Int): Int =
        minOf(availableNew.coerceAtLeast(0), remainingNew(learned, goal))
}
