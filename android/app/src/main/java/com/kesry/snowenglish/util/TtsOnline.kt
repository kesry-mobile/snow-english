package com.kesry.snowenglish.util

import java.net.URLEncoder
import java.security.MessageDigest
import java.time.Instant
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.UUID

/**
 * v0.7.0：TTS 音色与在线发音的纯逻辑（不依赖 Android API，便于 JVM 单测）。
 *
 * 包含：发声方式 / 在线音色 / 可选系统音色的数据模型，Edge（微软神经语音）、有道、百度
 * 在线 TTS 的 URL / SSML / token 构造，缓存键（SHA-256）与缓存清理策略、在线/系统回退判定。
 * TtsManager 与设置页共用同一套规则。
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

/**
 * 免费/免密在线 TTS 音色。
 *
 * Edge 音色来自微软神经语音（支持男声/女声），通过 WebSocket 合成；
 * 有道/百度为备用 HTTP 音源。
 */
enum class OnlineVoice(
    val wire: String,
    val label: String,
    val provider: String,
    /** Edge 神经语音名称（如 en-US-JennyNeural）；非 Edge 音色为空。 */
    val synthVoice: String = "",
    /** Edge SSML 的语言地区（如 en-US）；非 Edge 音色为空。 */
    val localeTag: String = "",
    /** “男”/“女”；有道/百度等 HTTP 音源为空。 */
    val gender: String = "",
) {
    EDGE_US_FEMALE("edge_us_female", "Edge 美音女声", "edge", "en-US-JennyNeural", "en-US", "女"),
    EDGE_US_MALE("edge_us_male", "Edge 美音男声", "edge", "en-US-GuyNeural", "en-US", "男"),
    EDGE_GB_FEMALE("edge_gb_female", "Edge 英音女声", "edge", "en-GB-SoniaNeural", "en-GB", "女"),
    EDGE_GB_MALE("edge_gb_male", "Edge 英音男声", "edge", "en-GB-RyanNeural", "en-GB", "男"),
    EDGE_EN_US_ANANEURAL("en-US-AnaNeural", "美音 Ana 女声", "edge", "en-US-AnaNeural", "en-US", "女"),
    EDGE_EN_US_ANDREWMULTILINGUALNEURAL("en-US-AndrewMultilingualNeural", "美音 Andrew 多语 男声", "edge", "en-US-AndrewMultilingualNeural", "en-US", "男"),
    EDGE_EN_US_ANDREWNEURAL("en-US-AndrewNeural", "美音 Andrew 男声", "edge", "en-US-AndrewNeural", "en-US", "男"),
    EDGE_EN_US_ARIANEURAL("en-US-AriaNeural", "美音 Aria 女声", "edge", "en-US-AriaNeural", "en-US", "女"),
    EDGE_EN_US_AVAMULTILINGUALNEURAL("en-US-AvaMultilingualNeural", "美音 Ava 多语 女声", "edge", "en-US-AvaMultilingualNeural", "en-US", "女"),
    EDGE_EN_US_AVANEURAL("en-US-AvaNeural", "美音 Ava 女声", "edge", "en-US-AvaNeural", "en-US", "女"),
    EDGE_EN_US_BRIANMULTILINGUALNEURAL("en-US-BrianMultilingualNeural", "美音 Brian 多语 男声", "edge", "en-US-BrianMultilingualNeural", "en-US", "男"),
    EDGE_EN_US_BRIANNEURAL("en-US-BrianNeural", "美音 Brian 男声", "edge", "en-US-BrianNeural", "en-US", "男"),
    EDGE_EN_US_CHRISTOPHERNEURAL("en-US-ChristopherNeural", "美音 Christopher 男声", "edge", "en-US-ChristopherNeural", "en-US", "男"),
    EDGE_EN_US_EMMAMULTILINGUALNEURAL("en-US-EmmaMultilingualNeural", "美音 Emma 多语 女声", "edge", "en-US-EmmaMultilingualNeural", "en-US", "女"),
    EDGE_EN_US_EMMANEURAL("en-US-EmmaNeural", "美音 Emma 女声", "edge", "en-US-EmmaNeural", "en-US", "女"),
    EDGE_EN_US_ERICNEURAL("en-US-EricNeural", "美音 Eric 男声", "edge", "en-US-EricNeural", "en-US", "男"),
    EDGE_EN_US_MICHELLENEURAL("en-US-MichelleNeural", "美音 Michelle 女声", "edge", "en-US-MichelleNeural", "en-US", "女"),
    EDGE_EN_US_ROGERNEURAL("en-US-RogerNeural", "美音 Roger 男声", "edge", "en-US-RogerNeural", "en-US", "男"),
    EDGE_EN_US_STEFFANNEURAL("en-US-SteffanNeural", "美音 Steffan 男声", "edge", "en-US-SteffanNeural", "en-US", "男"),
    EDGE_EN_GB_HOLLIENEURAL("en-GB-HollieNeural", "英音 Hollie 女声", "edge", "en-GB-HollieNeural", "en-GB", "女"),
    EDGE_EN_GB_OLIVERNEURAL("en-GB-OliverNeural", "英音 Oliver 男声", "edge", "en-GB-OliverNeural", "en-GB", "男"),
    EDGE_EN_AU_NATASHANEURAL("en-AU-NatashaNeural", "澳音 Natasha 女声", "edge", "en-AU-NatashaNeural", "en-AU", "女"),
    EDGE_EN_AU_WILLIAMMULTILINGUALNEURAL("en-AU-WilliamMultilingualNeural", "澳音 William 多语 男声", "edge", "en-AU-WilliamMultilingualNeural", "en-AU", "男"),
    EDGE_EN_CA_CLARANEURAL("en-CA-ClaraNeural", "加音 Clara 女声", "edge", "en-CA-ClaraNeural", "en-CA", "女"),
    EDGE_EN_CA_LIAMNEURAL("en-CA-LiamNeural", "加音 Liam 男声", "edge", "en-CA-LiamNeural", "en-CA", "男"),
    EDGE_EN_IN_NEERJAEXPRESSIVENEURAL("en-IN-NeerjaExpressiveNeural", "印音 Neerja 表现力 女声", "edge", "en-IN-NeerjaExpressiveNeural", "en-IN", "女"),
    EDGE_EN_IN_NEERJANEURAL("en-IN-NeerjaNeural", "印音 Neerja 女声", "edge", "en-IN-NeerjaNeural", "en-IN", "女"),
    EDGE_EN_IN_PRABHATNEURAL("en-IN-PrabhatNeural", "印音 Prabhat 男声", "edge", "en-IN-PrabhatNeural", "en-IN", "男"),
    EDGE_EN_IE_CONNORNEURAL("en-IE-ConnorNeural", "爱尔兰 Connor 男声", "edge", "en-IE-ConnorNeural", "en-IE", "男"),
    EDGE_EN_IE_EMILYNEURAL("en-IE-EmilyNeural", "爱尔兰 Emily 女声", "edge", "en-IE-EmilyNeural", "en-IE", "女"),
    EDGE_EN_NZ_MITCHELLNEURAL("en-NZ-MitchellNeural", "新西兰 Mitchell 男声", "edge", "en-NZ-MitchellNeural", "en-NZ", "男"),
    EDGE_EN_NZ_MOLLYNEURAL("en-NZ-MollyNeural", "新西兰 Molly 女声", "edge", "en-NZ-MollyNeural", "en-NZ", "女"),
    EDGE_EN_ZA_LEAHNEURAL("en-ZA-LeahNeural", "南非 Leah 女声", "edge", "en-ZA-LeahNeural", "en-ZA", "女"),
    EDGE_EN_ZA_LUKENEURAL("en-ZA-LukeNeural", "南非 Luke 男声", "edge", "en-ZA-LukeNeural", "en-ZA", "男"),
    EDGE_EN_SG_LUNANEURAL("en-SG-LunaNeural", "新加坡 Luna 女声", "edge", "en-SG-LunaNeural", "en-SG", "女"),
    EDGE_EN_SG_WAYNENEURAL("en-SG-WayneNeural", "新加坡 Wayne 男声", "edge", "en-SG-WayneNeural", "en-SG", "男"),
    EDGE_EN_HK_SAMNEURAL("en-HK-SamNeural", "香港 Sam 男声", "edge", "en-HK-SamNeural", "en-HK", "男"),
    EDGE_EN_HK_YANNEURAL("en-HK-YanNeural", "香港 Yan 女声", "edge", "en-HK-YanNeural", "en-HK", "女"),
    EDGE_EN_KE_ASILIANEURAL("en-KE-AsiliaNeural", "肯尼亚 Asilia 女声", "edge", "en-KE-AsiliaNeural", "en-KE", "女"),
    EDGE_EN_KE_CHILEMBANEURAL("en-KE-ChilembaNeural", "肯尼亚 Chilemba 男声", "edge", "en-KE-ChilembaNeural", "en-KE", "男"),
    EDGE_EN_NG_ABEONEURAL("en-NG-AbeoNeural", "尼日利亚 Abeo 男声", "edge", "en-NG-AbeoNeural", "en-NG", "男"),
    EDGE_EN_NG_EZINNENEURAL("en-NG-EzinneNeural", "尼日利亚 Ezinne 女声", "edge", "en-NG-EzinneNeural", "en-NG", "女"),
    EDGE_EN_PH_JAMESNEURAL("en-PH-JamesNeural", "菲律宾 James 男声", "edge", "en-PH-JamesNeural", "en-PH", "男"),
    EDGE_EN_PH_ROSANEURAL("en-PH-RosaNeural", "菲律宾 Rosa 女声", "edge", "en-PH-RosaNeural", "en-PH", "女"),
    EDGE_EN_TZ_ELIMUNEURAL("en-TZ-ElimuNeural", "坦桑尼亚 Elimu 男声", "edge", "en-TZ-ElimuNeural", "en-TZ", "男"),
    EDGE_EN_TZ_IMANINEURAL("en-TZ-ImaniNeural", "坦桑尼亚 Imani 女声", "edge", "en-TZ-ImaniNeural", "en-TZ", "女"),
    YOUDAO_US("youdao_us", "有道美音", "youdao"),
    YOUDAO_UK("youdao_uk", "有道英音", "youdao"),
    BAIDU("baidu", "百度", "baidu"),
    ;

    /** 是否走 Edge WebSocket 合成。 */
    val isEdge: Boolean get() = provider == PROVIDER_EDGE

    companion object {
        const val PROVIDER_EDGE: String = "edge"

        /** 按 wire 或 Edge ShortName（如 en-US-AvaNeural）解析，找不到回退 EDGE_US_FEMALE。 */
        fun parse(raw: String?): OnlineVoice {
            val value = raw?.trim().orEmpty()
            if (value.isEmpty()) return EDGE_US_FEMALE
            return OnlineVoice.entries.firstOrNull { it.wire.equals(value, ignoreCase = true) }
                ?: OnlineVoice.entries.firstOrNull {
                    it.synthVoice.isNotEmpty() && it.synthVoice.equals(value, ignoreCase = true)
                }
                ?: EDGE_US_FEMALE
        }

        /** 设置页在线音色列表：全部 Edge 音色（46 个）+ 有道美音/英音/百度，共 49 个。 */
        val selectable: List<OnlineVoice>
            get() = OnlineVoice.entries.filter { it.isEdge } +
                listOf(YOUDAO_US, YOUDAO_UK, BAIDU)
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

    // ---------------------------------------------------------------- Edge TTS 常量

    /** Edge TTS WebSocket 地址前缀（v1 端点，Sec-MS-GEC v1 token）。 */
    const val EDGE_WSS_BASE: String =
        "wss://api.msedgeservices.com/tts/cognitiveservices/websocket/v1"

    /** Edge TTS 的 Ocp-Apim-Subscription-Key。 */
    const val EDGE_SUBSCRIPTION_KEY: String = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"

    /** Sec-MS-GEC v1 token 签名时拼接的 TRUSTED_CLIENT_TOKEN。 */
    const val EDGE_TRUSTED_CLIENT_TOKEN: String = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"

    /** Sec-MS-GEC-Version 参数值。 */
    const val EDGE_TOKEN_VERSION: String = "1-143.0.3650.75"

    /** Edge 扩展来源（请求头 Origin）。 */
    const val EDGE_ORIGIN: String = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"

    /** Edge 浏览器 UA（部分端点会校验）。 */
    const val EDGE_USER_AGENT: String =
        "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
            "(KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.3650.75"

    /** Edge 输出音频格式（MP3，可由 MediaPlayer 直接播放）。 */
    const val EDGE_OUTPUT_FORMAT: String = "audio-24khz-48kbitrate-mono-mp3"

    /** Edge WebSocket 合成超时（毫秒）。 */
    const val EDGE_TIMEOUT_MS: Long = 15_000L

    private const val WINDOWS_EPOCH_OFFSET_SECONDS: Long = 11_644_473_600L
    private const val EDGE_TOKEN_STEP_SECONDS: Long = 300L
    private const val TICKS_PER_SECOND: Long = 10_000_000L

    private const val YOUDAO_BASE = "https://dict.youdao.com/dictvoice"
    private const val BAIDU_BASE = "https://fanyi.baidu.com/gettts"
    private const val USER_AGENT =
        "Mozilla/5.0 (Linux; Android) AppleWebKit/537.36 (KHTML, like Gecko) SnowEnglish/0.6"

    private val EDGE_TIMESTAMP_FORMATTER: DateTimeFormatter = DateTimeFormatter
        .ofPattern("EEE MMM dd yyyy HH:mm:ss 'GMT+0000 (Coordinated Universal Time)'", Locale.US)
        .withZone(ZoneOffset.UTC)

    /** 有道/百度请求头 User-Agent。 */
    fun userAgent(): String = USER_AGENT

    // ---------------------------------------------------------------- 有道 / 百度

    /**
     * 构造免费在线 TTS 的 GET URL（已实测返回 200 audio/mpeg）。
     * 有道：`?audio=<encoded>&type=2` 美音 / `type=1` 英音；百度：`?lan=en&text=<encoded>&spd=3&source=web`。
     */
    fun buildUrl(voice: OnlineVoice, text: String): String {
        require(!voice.isEdge) { "Edge 音色请使用 edgeWssUrl" }
        val encoded = encode(text)
        return when (voice) {
            OnlineVoice.YOUDAO_US -> "$YOUDAO_BASE?audio=$encoded&type=2"
            OnlineVoice.YOUDAO_UK -> "$YOUDAO_BASE?audio=$encoded&type=1"
            OnlineVoice.BAIDU -> "$BAIDU_BASE?lan=en&text=$encoded&spd=3&source=web"
            else -> error("unsupported online voice: ${voice.wire}")
        }
    }

    /**
     * URL 参数编码：UTF-8，空格编码为 %20（而不是 +，避免部分服务端按字面加号处理）。
     */
    fun encode(text: String): String =
        URLEncoder.encode(text, "UTF-8").replace("+", "%20")

    // ---------------------------------------------------------------- Edge TTS

    /**
     * Sec-MS-GEC v1 token：
     * Windows file time = floor(now) + 11644473600，向下取整到 300 秒，乘 10,000,000，
     * 拼上 TRUSTED_CLIENT_TOKEN 后取 SHA-256 十六进制大写。
     */
    fun edgeV1Token(nowSeconds: Long): String {
        val windowsSeconds = nowSeconds + WINDOWS_EPOCH_OFFSET_SECONDS
        val roundedSeconds = Math.floorDiv(windowsSeconds, EDGE_TOKEN_STEP_SECONDS) *
            EDGE_TOKEN_STEP_SECONDS
        val fileTime = roundedSeconds * TICKS_PER_SECOND
        return sha256Upper("$fileTime$EDGE_TRUSTED_CLIENT_TOKEN")
    }

    /** Edge WebSocket 合成地址（含订阅密钥与 Sec-MS-GEC token）。 */
    fun edgeWssUrl(voice: OnlineVoice, nowSeconds: Long): String {
        require(voice.isEdge) { "not an Edge voice: ${voice.wire}" }
        return buildString {
            append(EDGE_WSS_BASE)
            append("?Ocp-Apim-Subscription-Key=")
            append(EDGE_SUBSCRIPTION_KEY)
            append("&Sec-MS-GEC=")
            append(edgeV1Token(nowSeconds))
            append("&Sec-MS-GEC-Version=")
            append(EDGE_TOKEN_VERSION)
        }
    }

    /** Edge 语音合成 SSML（文本做 XML 转义）。 */
    fun edgeSsml(voice: OnlineVoice, text: String): String {
        require(voice.isEdge) { "not an Edge voice: ${voice.wire}" }
        return "<speak version=\"1.0\" xmlns=\"http://www.w3.org/2001/10/synthesis\" " +
            "xml:lang=\"${voice.localeTag}\"><voice name=\"${voice.synthVoice}\">" +
            xmlEscape(text) + "</voice></speak>"
    }

    /** XML 文本转义（& < > " '）。 */
    fun xmlEscape(text: String): String = buildString(text.length + 16) {
        for (ch in text) {
            when (ch) {
                '&' -> append("&amp;")
                '<' -> append("&lt;")
                '>' -> append("&gt;")
                '"' -> append("&quot;")
                '\'' -> append("&apos;")
                else -> append(ch)
            }
        }
    }

    /** Edge speech.config 文本帧内容（JSON）。 */
    fun edgeSpeechConfig(): String =
        "{\"context\":{\"synthesis\":{\"audio\":{\"metadataoptions\":{" +
            "\"sentenceBoundaryEnabled\":\"false\",\"wordBoundaryEnabled\":\"false\"}," +
            "\"outputFormat\":\"$EDGE_OUTPUT_FORMAT\"}}}}"

    /** Edge speech.config 帧：X-Timestamp + Content-Type + Path:speech.config + JSON。 */
    fun edgeSpeechConfigFrame(nowSeconds: Long): String =
        "X-Timestamp:${edgeTimestamp(nowSeconds)}\r\n" +
            "Content-Type:application/json; charset=utf-8\r\n" +
            "Path:speech.config\r\n\r\n" +
            edgeSpeechConfig()

    /** Edge SSML 帧：X-RequestId + Content-Type + X-Timestamp + Path:ssml + SSML。 */
    fun edgeSsmlFrame(
        requestId: String,
        voice: OnlineVoice,
        text: String,
        nowSeconds: Long,
    ): String =
        "X-RequestId:$requestId\r\n" +
            "Content-Type:application/ssml+xml\r\n" +
            "X-Timestamp:${edgeTimestamp(nowSeconds)}Z\r\n" +
            "Path:ssml\r\n\r\n" +
            edgeSsml(voice, text)

    /** Edge 帧时间戳（RFC1123 样式，UTC）。 */
    fun edgeTimestamp(nowSeconds: Long): String =
        EDGE_TIMESTAMP_FORMATTER.format(Instant.ofEpochSecond(nowSeconds))

    /** 新的 X-RequestId（32 位小写十六进制，与 edge-tts 的 uuid4().hex 一致）。 */
    fun edgeRequestId(): String = UUID.randomUUID().toString().replace("-", "")

    /** Edge 二进制帧解析结果：Path 与音频 payload。 */
    data class EdgeFrame(val path: String, val payload: ByteArray)

    /**
     * 解析 Edge WebSocket 二进制帧：前 2 字节为大端 header 长度，随后是 UTF-8 header
     * （含 `Path:audio` / `Path:turn.end`），剩余字节为 payload。
     */
    fun parseEdgeFrame(bytes: ByteArray): EdgeFrame? {
        if (bytes.size < 2) return null
        val headerLength = ((bytes[0].toInt() and 0xFF) shl 8) or (bytes[1].toInt() and 0xFF)
        if (headerLength <= 0 || 2 + headerLength > bytes.size) return null
        val header = String(bytes, 2, headerLength, Charsets.UTF_8)
        val path = header.lineSequence()
            .firstOrNull { it.startsWith("Path:", ignoreCase = true) }
            ?.substringAfter(':')
            ?.trim()
            .orEmpty()
        if (path.isEmpty()) return null
        return EdgeFrame(path, bytes.copyOfRange(2 + headerLength, bytes.size))
    }

    // ---------------------------------------------------------------- 缓存与回退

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
        return hex(digest)
    }

    private fun sha256Upper(value: String): String =
        hex(MessageDigest.getInstance("SHA-256").digest(value.toByteArray(Charsets.UTF_8)))
            .uppercase(Locale.US)

    private fun hex(digest: ByteArray): String {
        val builder = StringBuilder(digest.size * 2)
        for (byte in digest) {
            val asInt = byte.toInt() and 0xFF
            if (asInt < 0x10) builder.append('0')
            builder.append(asInt.toString(16))
        }
        return builder.toString()
    }
}
