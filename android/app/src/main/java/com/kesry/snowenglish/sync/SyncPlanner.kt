package com.kesry.snowenglish.sync

import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString

/** 待同步队列类型。 */
object PendingType {
    const val PROGRESS = "progress"
    const val CHECKIN = "checkin"
    const val WORDBOOK = "wordbook"
}

@Serializable
data class ProgressPendingPayload(val wordId: Long)

@Serializable
data class CheckinPendingPayload(val date: String)

@Serializable
data class WordbookPendingPayload(
    val id: Long,
    val status: String,
    /** v0.3.0：“已记住”静默截止时间（RFC3339）；普通状态变更时为 null（旧队列项解码同样为 null）。 */
    val snoozedUntil: String? = null,
)

/**
 * 待同步队列的纯函数工具：payload 编解码、分批、去重。
 * 单独抽出以便单元测试（SyncPlannerTest）。
 */
object SyncPlanner {
    const val PROGRESS_BATCH_SIZE = 500
    const val WORDBOOK_BATCH_SIZE = 200

    fun <T> chunk(items: List<T>, size: Int = PROGRESS_BATCH_SIZE): List<List<T>> {
        if (items.isEmpty()) return emptyList()
        return items.chunked(size.coerceAtLeast(1))
    }

    fun progressPayload(wordId: Long): String =
        AppJson.instance.encodeToString(ProgressPendingPayload(wordId))

    fun parseProgressWordId(payloadJson: String): Long? =
        runCatching { AppJson.instance.decodeFromString<ProgressPendingPayload>(payloadJson).wordId }.getOrNull()

    fun checkinPayload(date: String): String =
        AppJson.instance.encodeToString(CheckinPendingPayload(date))

    fun parseCheckinDate(payloadJson: String): String? =
        runCatching { AppJson.instance.decodeFromString<CheckinPendingPayload>(payloadJson).date }.getOrNull()

    fun wordbookPayload(id: Long, status: String, snoozedUntil: String? = null): String =
        AppJson.instance.encodeToString(WordbookPendingPayload(id, status, snoozedUntil))

    fun parseWordbookPayload(payloadJson: String): WordbookPendingPayload? =
        runCatching { AppJson.instance.decodeFromString<WordbookPendingPayload>(payloadJson) }.getOrNull()

    /** 打卡待同步项按日期去重并保持首次出现顺序。 */
    fun distinctCheckinDates(payloads: List<String>): List<String> =
        payloads.mapNotNull { parseCheckinDate(it) }.distinct()

    /** 进度待同步项提取 wordId（忽略无法解析的脏数据）。 */
    fun progressWordIds(payloads: List<String>): List<Long> =
        payloads.mapNotNull { parseProgressWordId(it) }.distinct()
}
