package com.kesry.snowenglish.util

import android.content.Context
import android.media.AudioAttributes
import android.speech.tts.TextToSpeech
import android.util.Log
import java.util.Locale

/**
 * 系统 TTS 封装（v0.4.0 加固）：固定英语发音，语速由设置页控制（0.5–1.5）。
 *
 * 修复要点：
 * - 初始化（TextToSpeech 异步回调）完成前调用 speak 的文本先缓存到 pendingText，就绪后自动播报；
 * - 初始化成功后显式设置 AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)，避免部分机型走通话音量；
 * - 语言优先 Locale.US，当 setLanguage 返回 LANG_MISSING_DATA / LANG_NOT_SUPPORTED 时回退 Locale.ENGLISH；
 * - 设置语速与音调；初始化/语言/播放失败均写 Log，不静默丢弃；
 * - shutdown 清理引擎与缓存。
 */
class TtsManager(context: Context) {
    private val appContext: Context = context.applicationContext
    private val lock = Any()

    private var engine: TextToSpeech? = null
    private var initStatus: Int? = null
    private var pendingText: String? = null

    @Volatile
    private var ready: Boolean = false

    @Volatile
    private var released: Boolean = false

    @Volatile
    private var utteranceSeq: Long = 0L

    @Volatile
    var rate: Float = TtsPolicy.DEFAULT_RATE
        set(value) {
            field = TtsPolicy.clampRate(value)
            applyRateAndPitch()
        }

    @Volatile
    var pitch: Float = TtsPolicy.DEFAULT_PITCH
        set(value) {
            field = TtsPolicy.clampPitch(value)
            applyRateAndPitch()
        }

    init {
        synchronized(lock) {
            // 回调可能在构造返回前（同步）或返回后（异步）触发：
            // 两种情况都先记录 initStatus，再在引擎实例可用的时序自动完成初始化（幂等）。
            engine = TextToSpeech(appContext) { status ->
                synchronized(lock) { initStatus = status }
                tryApplyInit()
            }
            tryApplyInit()
        }
    }

    private fun applyRateAndPitch() {
        val tts = synchronized(lock) {
            if (released || !ready) null else engine
        } ?: return
        runCatching {
            tts.setSpeechRate(rate)
            tts.setPitch(pitch)
        }.onFailure { Log.w(TAG, "应用 TTS 语速/音调失败", it) }
    }

    private fun tryApplyInit() {
        synchronized(lock) {
            if (released || ready) return
            val status = initStatus ?: return
            val tts = engine ?: return
            if (status != TextToSpeech.SUCCESS) {
                Log.w(TAG, "TTS 初始化失败（status=$status），请确认系统已安装并启用 TTS 引擎")
                return
            }
            configure(tts)
            ready = true
            val pending = pendingText
            pendingText = null
            if (pending != null) {
                Log.i(TAG, "TTS 就绪，播放初始化前缓存的文本（length=${pending.length}）")
                speakNow(tts, pending)
            }
        }
    }

    private fun configure(tts: TextToSpeech) {
        runCatching {
            tts.setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(AudioAttributes.USAGE_MEDIA)
                    .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                    .build(),
            )
        }.onFailure { Log.w(TAG, "设置 TTS AudioAttributes 失败", it) }

        val usResult = runCatching { tts.setLanguage(Locale.US) }.getOrElse { error ->
            Log.w(TAG, "setLanguage(Locale.US) 异常", error)
            TtsPolicy.LANG_NOT_SUPPORTED
        }
        val selected = if (TtsPolicy.needsLanguageFallback(usResult)) {
            Log.w(TAG, "Locale.US 不可用（result=$usResult），回退 Locale.ENGLISH")
            val englishResult = runCatching { tts.setLanguage(Locale.ENGLISH) }.getOrElse { error ->
                Log.w(TAG, "setLanguage(Locale.ENGLISH) 异常", error)
                TtsPolicy.LANG_NOT_SUPPORTED
            }
            if (TtsPolicy.needsLanguageFallback(englishResult)) {
                Log.w(TAG, "Locale.ENGLISH 不可用（result=$englishResult），沿用引擎默认语言")
                null
            } else {
                Locale.ENGLISH
            }
        } else {
            Locale.US
        }

        runCatching {
            tts.setSpeechRate(rate)
            tts.setPitch(pitch)
        }.onFailure { Log.w(TAG, "设置 TTS 语速/音调失败", it) }
        Log.i(TAG, "TTS 就绪（locale=${selected?.toLanguageTag() ?: "default"}, rate=$rate, pitch=$pitch）")
    }

    /** 朗读文本：引擎未就绪时缓存最新文本，就绪后自动播报；空文本忽略。 */
    fun speak(text: String) {
        val value = TtsPolicy.sanitize(text) ?: return
        synchronized(lock) {
            if (released) return
            if (!ready) {
                // 初始化回调完成前不丢弃请求：缓存待朗读文本
                pendingText = value
                Log.i(TAG, "TTS 尚未就绪，缓存待朗读文本（length=${value.length}）")
                return
            }
            val tts = engine ?: return
            speakNow(tts, value)
        }
    }

    private fun speakNow(tts: TextToSpeech, value: String) {
        runCatching {
            tts.setSpeechRate(rate)
            tts.setPitch(pitch)
        }.onFailure { Log.w(TAG, "设置 TTS 语速/音调失败", it) }
        val seq = ++utteranceSeq
        val result = runCatching {
            tts.speak(value, TextToSpeech.QUEUE_FLUSH, null, "snow-$seq")
        }.getOrElse { error ->
            Log.w(TAG, "TTS 播放异常：${value.take(30)}", error)
            TextToSpeech.ERROR
        }
        if (result != TextToSpeech.SUCCESS) {
            Log.w(TAG, "TTS 播放失败（result=$result）：${value.take(30)}")
        }
    }

    fun stop() {
        synchronized(lock) {
            pendingText = null
            runCatching { engine?.stop() }.onFailure { Log.w(TAG, "TTS stop 失败", it) }
        }
    }

    fun shutdown() {
        synchronized(lock) {
            released = true
            ready = false
            pendingText = null
            initStatus = null
            engine?.let { tts ->
                runCatching { tts.stop() }.onFailure { Log.w(TAG, "TTS stop 失败", it) }
                runCatching { tts.shutdown() }.onFailure { Log.w(TAG, "TTS shutdown 失败", it) }
            }
            engine = null
        }
    }

    private companion object {
        const val TAG = "TtsManager"
    }
}
