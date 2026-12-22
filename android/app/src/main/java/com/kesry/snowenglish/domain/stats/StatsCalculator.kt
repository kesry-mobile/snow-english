package com.kesry.snowenglish.domain.stats

import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.util.DateUtils
import java.time.LocalDate

/** 由本地 daily_stats 推导统计面板（离线优先，服务端 /stats/summary 仅作补充）。 */
object StatsCalculator {
    fun hasActivity(stats: DailyStats): Boolean = stats.learned + stats.reviewed > 0

    /** 连续打卡：从今天（今天未打卡则从昨天）向前连续有学习记录的天数。 */
    fun streak(today: LocalDate, activeDates: Set<LocalDate>): Int {
        if (activeDates.isEmpty()) return 0
        var cursor = if (today in activeDates) today else today.minusDays(1)
        var count = 0
        while (cursor in activeDates) {
            count++
            cursor = cursor.minusDays(1)
        }
        return count
    }

    fun longestStreak(activeDates: Set<LocalDate>): Int {
        if (activeDates.isEmpty()) return 0
        val sorted = activeDates.sorted()
        var best = 1
        var current = 1
        for (index in 1 until sorted.size) {
            current = if (sorted[index] == sorted[index - 1].plusDays(1)) current + 1 else 1
            if (current > best) best = current
        }
        return best
    }

    /** 近 n 天（升序，含今天），缺失的日期补 0。 */
    fun lastDays(today: LocalDate, statsByDate: Map<String, DailyStats>, days: Int = 7): List<DailyStats> {
        if (days <= 0) return emptyList()
        return (days - 1 downTo 0).map { offset ->
            val date = DateUtils.formatDate(today.minusDays(offset.toLong()))
            statsByDate[date] ?: DailyStats.empty(date)
        }
    }

    fun totalLearned(stats: Collection<DailyStats>): Int = stats.sumOf { it.learned }
}
