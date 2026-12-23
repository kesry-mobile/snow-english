package com.kesry.snowenglish.util

/**
 * TTS 纯逻辑（v0.4.0 起，v0.5.0 增加系统音色选择）：语速/音调范围、语言回退判定、
 * 待朗读文本清理与最佳英语系统音色挑选。不依赖 Android API，便于 JVM 单元测试
 * （TtsPolicyTest / TtsOnlineTest）；TtsManager 与设置页使用同一套规则。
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

    /**
     * 挑选要使用的英语系统音色：
     * 1) 若指定了 preferredName 且列表中存在同名音色，直接使用；
     * 2) 否则在英语音色中按 质量高 → 延迟低 → 优先 en-US → 名称 排序取第一个；
     * 3) 列表中没有英语音色时返回 null（沿用引擎默认语言）。
     */
    fun pickBestEnglishVoice(
        voices: List<SystemVoiceOption>,
        preferredName: String = "",
    ): SystemVoiceOption? {
        if (voices.isEmpty()) return null
        val english = voices.filter { it.localeTag.replace('_', '-').lowercase().startsWith("en") }
        if (english.isEmpty()) return null
        val wanted = preferredName.trim()
        if (wanted.isNotEmpty()) {
            english.firstOrNull { it.name == wanted }?.let { return it }
        }
        return english.sortedWith(
            compareByDescending<SystemVoiceOption> { it.quality }
                .thenBy { it.latency }
                .thenByDescending { if (it.localeLabel.equals("en-US", ignoreCase = true)) 1 else 0 }
                .thenBy { it.name },
        ).first()
    }

    /** 系统音色质量（Voice.QUALITY_*）的中文标签。 */
    fun qualityLabel(quality: Int): String = when {
        quality >= 500 -> "优"
        quality >= 400 -> "良"
        quality >= 300 -> "一般"
        else -> "较差"
    }

    /** 系统音色延迟（Voice.LATENCY_*）的中文标签。 */
    fun latencyLabel(latency: Int): String = when {
        latency <= 200 -> "低"
        latency <= 300 -> "中"
        else -> "高"
    }
}
