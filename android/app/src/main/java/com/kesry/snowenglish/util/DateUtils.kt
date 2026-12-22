package com.kesry.snowenglish.util

import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit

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
}
