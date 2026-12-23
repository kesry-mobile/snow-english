package com.kesry.snowenglish.util

import java.net.URLEncoder
import java.security.MessageDigest

/**
 * v0.5.0：TTS 音色与在线发音的纯逻辑（不依赖 Android API，便于 JVM 单测）。
 *
 * 包含：发声方式 / 在线音色 / 可选系统音色的数据模型，免费在线 TTS 的 URL 构造、
 * 缓存键（SHA-256）与缓存清理策略、在线/系统回退判定。TtsManager 与设置页共用同一套规则。
 */
enum class TtsMode(val wire: String) {
    /** 在线优先，失败回退系统（默认）。 */
    AUTO("auto"),

    /** 只用系统 TTS（可选择系统音色）。 */
    SYSTEM("system"),

    /** 只用在线 TTS，失败仍回退系统（避免无声）。 */
    ONLINE("online"),
    ;

    companion object {
        fun parse(raw: String?): TtsMode =
            TtsMode.entries.firstOrNull { it.wire == raw?.trim()?.lowercase() } ?: AUTO
    }
}

/** 免费在线 TTS 音色（有道美音 / 有道英音 / 百度）。 */
enum class OnlineVoice(
    val wire: String,
    val label: String,
    val provider: String,
) {
    YOUDAO_US("youdao_us", "有道美音", "youdao"),
    YOUDAO_UK("youdao_uk", "有道英音", "youdao"),
    BAIDU("baidu", "百度", "baidu"),
    ;

    companion object {
        fun parse(raw: String?): OnlineVoice =
            OnlineVoice.entries.firstOrNull { it.wire == raw?.trim()?.lowercase() } ?: YOUDAO_US

        /** 设置页的显示顺序。 */
        val selectable: List<OnlineVoice> get() = OnlineVoice.entries.toList()
    }
}

/**
 * 可选系统英语音色的展示快照（来自 android.speech.tts.Voice，本类不依赖 Android API）。
 *
 * @param name 系统 voice.name
 * @param localeTag 语言地区标签（如 en-US）
 * @param quality Voice.QUALITY_* 数值（越大越好）
 * @param latency Voice.LATENCY_* 数值（越小越快）
 */
data class SystemVoiceOption(
    val name: String,
    val localeTag: String,
    val quality: Int,
    val latency: Int,
) {
    /** “en-US”式地区显示。 */
    val localeLabel: String get() = localeTag.replace('_', '-')
}

object TtsOnline {
    /** 超过该长度（字符）不走在线 TTS，避免长句下载慢/失败，直接回退系统。 */
    const val MAX_ONLINE_TEXT: Int = 200

    /** 缓存文件数上限。 */
    const val MAX_CACHE_FILES: Int = 100

    /** 缓存总大小上限（50 MB）。 */
    const val MAX_CACHE_BYTES: Long = 50L * 1024L * 1024L

    /** 单次在线音频下载上限（5 MB，避免错误页/异常响应写满缓存目录）。 */
    const val MAX_AUDIO_BYTES: Long = 5L * 1024L * 1024L

    private const val YOUDAO_BASE = "https://dict.youdao.com/dictvoice"
    private const val BAIDU_BASE = "https://fanyi.baidu.com/gettts"
    private const val USER_AGENT =
        "Mozilla/5.0 (Linux; Android) AppleWebKit/537.36 (KHTML, like Gecko) SnowEnglish/0.5"

    /** 请求头 User-Agent（部分免费端点对空 UA 返回错误页）。 */
    fun userAgent(): String = USER_AGENT

    /**
     * 构造免费在线 TTS 的 GET URL（已实测返回 200 audio/mpeg）。
     * 有道：`?audio=<encoded>&type=2` 美音 / `type=1` 英音；百度：`?lan=en&text=<encoded>&spd=3&source=web`。
     */
    fun buildUrl(voice: OnlineVoice, text: String): String {
        val encoded = encode(text)
        return when (voice) {
            OnlineVoice.YOUDAO_US -> "$YOUDAO_BASE?audio=$encoded&type=2"
            OnlineVoice.YOUDAO_UK -> "$YOUDAO_BASE?audio=$encoded&type=1"
            OnlineVoice.BAIDU -> "$BAIDU_BASE?lan=en&text=$encoded&spd=3&source=web"
        }
    }

    /**
     * URL 参数编码：UTF-8，空格编码为 %20（而不是 +，避免部分服务端按字面加号处理）。
     */
    fun encode(text: String): String =
        URLEncoder.encode(text, "UTF-8").replace("+", "%20")

    /** 缓存文件名：SHA-256(provider|voice|text)（十六进制小写，不含路径分隔符）。 */
    fun cacheKey(voice: OnlineVoice, text: String): String =
        sha256("${voice.provider}|${voice.wire}|$text")

    /** 是否使用在线 TTS：系统模式/离线/文本过长时不走在线。 */
    fun shouldUseOnline(mode: TtsMode, online: Boolean, textLength: Int): Boolean =
        mode != TtsMode.SYSTEM && online && textLength <= MAX_ONLINE_TEXT

    /** 在线失败是否回退系统：auto 与 online 都回退，避免无声。 */
    fun shouldFallbackToSystem(mode: TtsMode): Boolean = mode != TtsMode.SYSTEM

    /** 缓存条目（供清理策略使用）。 */
    data class CacheEntry(
        val name: String,
        val size: Long,
        val lastModifiedMs: Long,
    )

    /**
     * 计算需要删除的缓存文件：超过文件数或总大小上限时，从最旧的文件开始清理。
     * 返回文件名列表（最近写入的文件最后才被清理）。
     */
    fun selectEvictions(
        entries: List<CacheEntry>,
        maxFiles: Int = MAX_CACHE_FILES,
        maxBytes: Long = MAX_CACHE_BYTES,
    ): List<String> {
        if (entries.isEmpty()) return emptyList()
        val oldestFirst = entries.sortedWith(
            compareBy<CacheEntry> { it.lastModifiedMs }.thenBy { it.name },
        )
        var count = oldestFirst.size
        var total = oldestFirst.sumOf { it.size }
        val evicted = ArrayList<String>()
        for (entry in oldestFirst) {
            if (count <= maxFiles && total <= maxBytes) break
            // 至少保留最新一个文件（刚写入的缓存不应被自己清理掉）
            if (count <= 1) break
            evicted += entry.name
            count -= 1
            total -= entry.size
        }
        return evicted
    }

    private fun sha256(value: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(value.toByteArray(Charsets.UTF_8))
        val builder = StringBuilder(digest.size * 2)
        for (byte in digest) {
            val asInt = byte.toInt() and 0xFF
            if (asInt < 0x10) builder.append('0')
            builder.append(asInt.toString(16))
        }
        return builder.toString()
    }
}
