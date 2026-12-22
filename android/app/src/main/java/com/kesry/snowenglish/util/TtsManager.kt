package com.kesry.snowenglish.util

import android.content.Context
import android.speech.tts.TextToSpeech
import java.util.Locale

/** 系统 TTS 封装：固定英语发音，语速由设置页控制（0.5–1.5）。 */
class TtsManager(context: Context) {
    private var engine: TextToSpeech? = null

    @Volatile
    private var ready: Boolean = false

    @Volatile
    var rate: Float = 1.0f
        set(value) {
            field = value.coerceIn(0.5f, 1.5f)
        }

    init {
        engine = TextToSpeech(context.applicationContext) { status ->
            if (status == TextToSpeech.SUCCESS) {
                val tts = engine
                if (tts != null) {
                    tts.language = Locale.US
                    ready = true
                }
            }
        }
    }

    fun speak(text: String) {
        val value = text.trim()
        if (value.isEmpty() || !ready) return
        val tts = engine ?: return
        tts.setSpeechRate(rate)
        tts.speak(value, TextToSpeech.QUEUE_FLUSH, null, "snow-${System.nanoTime()}")
    }

    fun stop() {
        engine?.stop()
    }

    fun shutdown() {
        engine?.stop()
        engine?.shutdown()
        engine = null
        ready = false
    }
}
