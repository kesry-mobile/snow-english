package com.kesry.snowenglish.domain.study

import java.util.Locale

/**
 * 默写策略（v0.4.0）：
 * - 会话内 spelledIds 记录本轮已默写正确的词；当前词未默写时，“已记住”和“下一个”先弹出默写对话框；
 * - 拼写比较忽略大小写与首尾空白；空输入不算正确。
 * 纯逻辑，便于单元测试（SpellingPolicyTest）。
 */
object SpellingPolicy {
    /** 需要先通过默写的动作：已记住（30 天 snooze）或下一个（跳过当前）。 */
    enum class Action { REMEMBER, NEXT }

    sealed interface Decision {
        val action: Action

        /** 本轮已拼写过：不再弹窗，直接执行原动作。 */
        data class Proceed(override val action: Action) : Decision

        /** 本轮尚未拼写过：先弹出默写对话框。 */
        data class NeedsSpelling(override val action: Action) : Decision
    }

    /** 当前词本轮未拼写过 → NeedsSpelling；已拼写过 → Proceed。 */
    fun decide(action: Action, wordId: Long, spelledIds: Set<Long>): Decision =
        if (wordId in spelledIds) Decision.Proceed(action) else Decision.NeedsSpelling(action)

    /** 仅在未拼写过时要求弹窗。 */
    fun needsSpelling(wordId: Long, spelledIds: Set<Long>): Boolean = wordId !in spelledIds

    /** 归一化：去首尾空白 + 小写（Locale.ROOT 避免区域差异）。 */
    fun normalize(input: String): String = input.trim().lowercase(Locale.ROOT)

    /**
     * 默写判定：忽略大小写与首尾空白；期望词为空或输入为空都算错误。
     */
    fun isCorrect(input: String, expected: String): Boolean {
        val actual = normalize(input)
        val target = normalize(expected)
        return actual.isNotEmpty() && target.isNotEmpty() && actual == target
    }
}
