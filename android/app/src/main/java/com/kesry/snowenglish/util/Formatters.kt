package com.kesry.snowenglish.util

/** 展示用格式化工具。 */
object Formatters {
    /** 时长：<60 秒显示“N 秒”，否则“M 分 S 秒”。 */
    fun duration(seconds: Int): String {
        val safe = seconds.coerceAtLeast(0)
        return if (safe < 60) "$safe 秒" else "${safe / 60} 分 ${safe % 60} 秒"
    }

    /** 正确率（0–100 整数），分母为 0 时返回 0。 */
    fun accuracy(correct: Int, total: Int): Int {
        if (total <= 0) return 0
        return ((correct.toFloat() / total.toFloat()) * 100f).toInt().coerceIn(0, 100)
    }
}
