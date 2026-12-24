package com.kesry.snowenglish.domain.stats

/**
 * 学习时长上限（v0.9.1）。服务端打卡接口的 `durationSec` 最大为 86400（一天的秒数），超出返回 400；
 * 会话时长按墙钟差计算，设备时间被修改、跨天挂起等情况会产生异常大的值，这里在写库前截断。
 * 纯函数，便于单元测试（DurationPolicyTest）。
 */
object DurationPolicy {
    /** 单日累计学习时长上限：一天的秒数（与服务端校验一致）。 */
    const val MAX_DAY_SECONDS: Int = 86_400

    /** 单次会话时长的合理上限（4 小时）。 */
    const val MAX_SESSION_SECONDS: Int = 4 * 60 * 60

    /** 单次会话时长：负数按 0 处理，超过上限截断。 */
    fun clampSession(sessionSeconds: Int): Int = sessionSeconds.coerceIn(0, MAX_SESSION_SECONDS)

    /** 把一次会话时长累加到当日总时长，结果不超过 [MAX_DAY_SECONDS]。 */
    fun addSessionDuration(currentDaySeconds: Int, sessionSeconds: Int): Int =
        (currentDaySeconds.coerceIn(0, MAX_DAY_SECONDS) + clampSession(sessionSeconds)).coerceAtMost(MAX_DAY_SECONDS)
}
