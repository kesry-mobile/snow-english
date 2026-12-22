package com.kesry.snowenglish.util

/**
 * TTS 纯逻辑（v0.4.0）：语速/音调范围、语言回退判定与待朗读文本清理。
 * 不依赖 Android API，便于 JVM 单元测试（TtsPolicyTest）；TtsManager 使用同一套规则。
 */
object TtsPolicy {
    const val MIN_RATE: Float = 0.5f
    const val MAX_RATE: Float = 1.5f
    const val DEFAULT_RATE: Float = 1.0f
    const val MIN_PITCH: Float = 0.5f
    const val MAX_PITCH: Float = 2.0f
    const val DEFAULT_PITCH: Float = 1.0f

    /** 与 android.speech.tts.TextToSpeech 的 setLanguage 返回值保持一致。 */
    const val LANG_MISSING_DATA: Int = -1
    const val LANG_NOT_SUPPORTED: Int = -2

    /** 语速限制在设置页范围 0.5–1.5；NaN 回退默认值。 */
    fun clampRate(value: Float): Float =
        if (value.isNaN()) DEFAULT_RATE else value.coerceIn(MIN_RATE, MAX_RATE)

    /** 音调限制在 0.5–2.0；NaN 回退默认值。 */
    fun clampPitch(value: Float): Float =
        if (value.isNaN()) DEFAULT_PITCH else value.coerceIn(MIN_PITCH, MAX_PITCH)

    /** setLanguage 返回 LANG_MISSING_DATA / LANG_NOT_SUPPORTED（或其它负值）时需要回退语言。 */
    fun needsLanguageFallback(result: Int): Boolean =
        result == LANG_MISSING_DATA || result == LANG_NOT_SUPPORTED || result < 0

    /** 清理待朗读文本：去掉首尾空白，空文本返回 null（不朗读）。 */
    fun sanitize(text: String): String? = text.trim().takeIf { it.isNotEmpty() }
}
