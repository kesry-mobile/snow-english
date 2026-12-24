package com.kesry.snowenglish.sync

import com.kesry.snowenglish.data.local.ProgressEntity
import com.kesry.snowenglish.util.AppResult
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
    /** v0.9.1：true 表示清除“已记住”的静默（PATCH 显式发送 "snoozedUntil": null）。 */
    val clearSnooze: Boolean = false,
)

/**
 * 待同步队列的纯函数工具：payload 编解码、分批、去重。
 * 单独抽出以便单元测试（SyncPlannerTest）。
 */
object SyncPlanner {
    const val PROGRESS_BATCH_SIZE = 500
    const val WORDBOOK_BATCH_SIZE = 200
    /** 两次完整拉取服务端学习进度的最小间隔（毫秒）。 */
    const val PROGRESS_PULL_INTERVAL_MS: Long = 15 * 60 * 1000L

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

    fun wordbookPayload(
        id: Long,
        status: String,
        snoozedUntil: String? = null,
        clearSnooze: Boolean = false,
    ): String = AppJson.instance.encodeToString(WordbookPendingPayload(id, status, snoozedUntil, clearSnooze))

    fun parseWordbookPayload(payloadJson: String): WordbookPendingPayload? =
        runCatching { AppJson.instance.decodeFromString<WordbookPendingPayload>(payloadJson) }.getOrNull()

    /**
     * 待同步项收到不可重试的 4xx（非 401 / 403 / 429）时，这条记录永远不会被服务端接受
     * （例如单词本条目已被删除 → 404、打卡数据超出范围 → 400）。应丢弃该条，
     * 而不是让它在每次同步时都中断整个同步流程。
     */
    fun isPoisonPendingItem(result: AppResult.Failure): Boolean {
        val status = result.httpStatus ?: return false
        return status in 400..499 && status != 401 && status != 403 && status != 429
    }

    /** 打卡待同步项按日期去重并保持首次出现顺序。 */
    fun distinctCheckinDates(payloads: List<String>): List<String> =
        payloads.mapNotNull { parseCheckinDate(it) }.distinct()

    /** 进度待同步项提取 wordId（忽略无法解析的脏数据）。 */
    fun progressWordIds(payloads: List<String>): List<Long> =
        payloads.mapNotNull { parseProgressWordId(it) }.distinct()

    /**
     * v0.9.1：拉取服务端进度（GET /progress）时，该行是否写入 / 覆盖本地：
     * - 本地没有该词的进度（换机 / 重装 / 重新登录后）→ 写入；
     * - 本地行不是 dirty（已与服务端一致）→ 以服务端数据为准（多设备）；
     * - 本地行 dirty（有未上传的变更）→ 保留本地状态，由上传步骤同步到服务端；
     * - 本地词（wordId <= 0，例如单词本“加入学习”生成的负 id 词）不参与同步，永不覆盖。
     */
    fun shouldApplyRemoteProgress(wordId: Long, local: ProgressEntity?): Boolean =
        wordId > 0 && local?.dirty != true
}
