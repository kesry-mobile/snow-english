package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.remote.StatsSummaryDto
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.model.StatsDashboard
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.stats.StatsCalculator
import com.kesry.snowenglish.util.DateUtils
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine

/**
 * 统计仓库：以本地 daily_stats / progress 为主计算统计面板；
 * 服务端 /stats/summary 的结果写入 meta 作为补充（多设备场景）。
 */
class StatsRepository(
    private val db: AppDatabase,
    private val meta: MetaStore,
) {
    private data class ServerStats(
        val streak: Int?,
        val longestStreak: Int?,
        val totalLearned: Int?,
        val masteredCount: Int?,
    )

    private val serverStats: Flow<ServerStats> = combine(
        meta.observeInt(MetaKeys.STREAK),
        meta.observeInt(MetaKeys.LONGEST_STREAK),
        meta.observeInt(MetaKeys.TOTAL_LEARNED),
        meta.observeInt(MetaKeys.MASTERED_COUNT),
    ) { streak, longest, total, mastered ->
        ServerStats(streak, longest, total, mastered)
    }

    fun observeDashboard(): Flow<StatsDashboard> = combine(
        db.dailyStatsDao().observeAll(),
        db.progressDao().observeAll(),
        serverStats,
        // v0.9.1：跨过本地午夜后重新计算（否则只在数据库变化时刷新，“今天”会停留在昨天）
        DateUtils.midnightTicker(),
    ) { statsEntities, progressEntities, server, _ ->
        val stats: List<DailyStats> = statsEntities.map { it.toDomain() }
        val today = DateUtils.localDateOf(System.currentTimeMillis())
        val todayDate = DateUtils.formatDate(today)
        val byDate: Map<String, DailyStats> = stats.associateBy { it.date }
        val activeDates = stats.filter { StatsCalculator.hasActivity(it) }
            .mapNotNull { DateUtils.parseDate(it.date) }
            .toSet()
        val localStreak = StatsCalculator.streak(today, activeDates)
        val localLongest = StatsCalculator.longestStreak(activeDates)
        val localTotal = StatsCalculator.totalLearned(stats)
        val localMastered = progressEntities.count { CardState.fromApi(it.state) == CardState.MASTERED }

        StatsDashboard(
            streak = if (activeDates.isNotEmpty()) localStreak else server.streak ?: 0,
            longestStreak = maxOf(localLongest, server.longestStreak ?: 0),
            totalLearned = if (localTotal > 0) localTotal else server.totalLearned ?: 0,
            masteredCount = if (progressEntities.isNotEmpty()) localMastered else server.masteredCount ?: 0,
            today = byDate[todayDate] ?: DailyStats.empty(todayDate),
            last7Days = StatsCalculator.lastDays(today, byDate, 7),
        )
    }

    /** 保存服务端统计摘要到 meta（多设备场景的补充数据）。 */
    suspend fun saveServerSummary(summary: StatsSummaryDto) {
        meta.putInt(MetaKeys.STREAK, summary.streak)
        meta.putInt(MetaKeys.LONGEST_STREAK, summary.longestStreak)
        meta.putInt(MetaKeys.TOTAL_LEARNED, summary.totalLearned)
        meta.putInt(MetaKeys.MASTERED_COUNT, summary.masteredCount)
    }

    suspend fun saveStreak(streak: Int) {
        meta.putInt(MetaKeys.STREAK, streak)
    }
}
