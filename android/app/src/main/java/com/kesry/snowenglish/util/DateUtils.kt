package com.kesry.snowenglish.util

import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flow

/** 日期与时间工具：接口使用 UTC RFC3339，打卡日期使用本地时区的 yyyy-MM-dd。 */
object DateUtils {
    private val DATE_FORMATTER: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd")

    fun localDateOf(now: Long, zone: ZoneId = ZoneId.systemDefault()): LocalDate =
        Instant.ofEpochMilli(now).atZone(zone).toLocalDate()

    fun todayLocal(now: Long = System.currentTimeMillis(), zone: ZoneId = ZoneId.systemDefault()): String =
        formatDate(localDateOf(now, zone))

    fun formatDate(date: LocalDate): String = date.format(DATE_FORMATTER)

    fun parseDate(value: String): LocalDate? = try {
        LocalDate.parse(value.trim(), DATE_FORMATTER)
    } catch (e: Exception) {
        null
    }

    /** 解析 RFC3339 时间字符串为 UTC 毫秒；无法解析时返回 0。 */
    fun parseRfc3339(value: String?): Long {
        if (value.isNullOrBlank()) return 0L
        return try {
            Instant.parse(value.trim()).toEpochMilli()
        } catch (e: Exception) {
            try {
                OffsetDateTime.parse(value.trim()).toInstant().toEpochMilli()
            } catch (e2: Exception) {
                0L
            }
        }
    }

    /** 输出 RFC3339（UTC，秒精度）。 */
    fun formatRfc3339(epochMs: Long): String =
        Instant.ofEpochMilli(epochMs).truncatedTo(ChronoUnit.SECONDS).toString()

    /** 截止今天的最近 n 天日期（升序，含今天）。 */
    fun lastNDates(n: Int, today: LocalDate): List<String> {
        if (n <= 0) return emptyList()
        return (n - 1 downTo 0).map { offset -> formatDate(today.minusDays(offset.toLong())) }
    }

    fun daysBetween(from: String, to: String): Long? {
        val start = parseDate(from) ?: return null
        val end = parseDate(to) ?: return null
        return ChronoUnit.DAYS.between(start, end)
    }

    /**
     * 距离下一个本地午夜（[zone] 的日历日）的毫秒数（v0.9.1）。
     * 夏令时切换当天可能是 23 或 25 小时，按实际时长计算。
     */
    fun millisUntilNextLocalMidnight(now: Long, zone: ZoneId = ZoneId.systemDefault()): Long {
        val nextMidnight = localDateOf(now, zone).plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli()
        return nextMidnight - now
    }

    /**
     * 本地午夜触发器（v0.9.1）：订阅后立即发射一次，之后在每个本地午夜（再等 1 秒，确保已经跨日）发射；
     * 随收集者取消而结束。用于让依赖“今天”的界面状态在跨天后重新计算。
     */
    fun midnightTicker(
        zone: () -> ZoneId = { ZoneId.systemDefault() },
        now: () -> Long = System::currentTimeMillis,
    ): Flow<Unit> = flow {
        var lastDate = localDateOf(now(), zone())
        while (true) {
            emit(Unit)
            // 分段等待（每段最多 TICK_MAX_DELAY_MS）：delay 按开机运行时间计时，设备深度休眠时会暂停，
            // 分段后设备醒来最多一个分段就能发现日期已变化；时区也在每一段重新读取。
            val remaining = millisUntilNextLocalMidnight(now(), zone()) + 1_000L
            delay(minOf(remaining, TICK_MAX_DELAY_MS))
            val date = localDateOf(now(), zone())
            if (date == lastDate) continue
            lastDate = date
        }
    }

    /** [this] 每次发射后、以及每个本地午夜，重新发射最新值（跨天后重新计算“今天”）。 */
    fun <T> Flow<T>.reEmitAtMidnight(
        zone: () -> ZoneId = { ZoneId.systemDefault() },
        now: () -> Long = System::currentTimeMillis,
    ): Flow<T> = combine(this, midnightTicker(zone, now)) { value, _ -> value }

    /** 午夜触发器单次等待的上限。 */
    private const val TICK_MAX_DELAY_MS = 5 * 60 * 1000L
}
