package com.kesry.snowenglish

import com.kesry.snowenglish.util.OnlineVoice
import com.kesry.snowenglish.util.SystemVoiceOption
import com.kesry.snowenglish.util.TtsMode
import com.kesry.snowenglish.util.TtsOnline
import com.kesry.snowenglish.util.TtsPolicy
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * v0.5.0：在线 TTS 纯逻辑测试（URL/编码、缓存键、缓存清理、回退策略、系统音色挑选）。
 * 全部为纯函数，不发起任何真实网络请求，也不依赖 Android API。
 */
class TtsOnlineTest {
    // ------------------------------------------------------------ URL 与编码

    @Test
    fun buildUrl_youdaoUs() {
        assertEquals(
            "https://dict.youdao.com/dictvoice?audio=hello&type=2",
            TtsOnline.buildUrl(OnlineVoice.YOUDAO_US, "hello"),
        )
    }

    @Test
    fun buildUrl_youdaoUk() {
        assertEquals(
            "https://dict.youdao.com/dictvoice?audio=hello&type=1",
            TtsOnline.buildUrl(OnlineVoice.YOUDAO_UK, "hello"),
        )
    }

    @Test
    fun buildUrl_baidu() {
        assertEquals(
            "https://fanyi.baidu.com/gettts?lan=en&text=hello&spd=3&source=web",
            TtsOnline.buildUrl(OnlineVoice.BAIDU, "hello"),
        )
    }

    @Test
    fun buildUrl_encodesText() {
        val word = "Hello world & 你好!"
        val encoded = TtsOnline.encode(word)
        assertEquals("Hello%20world%20%26%20%E4%BD%A0%E5%A5%BD%21", encoded)
        val url = TtsOnline.buildUrl(OnlineVoice.BAIDU, word)
        assertTrue(url.contains("text=Hello%20world%20%26%20%E4%BD%A0%E5%A5%BD%21"))
        assertFalse(url.contains("+"))
        assertFalse(url.contains("你好"))
    }

    @Test
    fun encode_trimsNothingAndHandlesEmpty() {
        assertEquals("", TtsOnline.encode(""))
        assertEquals("word", TtsOnline.encode("word"))
    }

    // ------------------------------------------------------------ 缓存键与清理

    @Test
    fun cacheKey_isSha256OfProviderVoiceText() {
        assertEquals(
            "1ed1753b56c782a26c752f8bc164572f98624543d81753535098d1192b134f97",
            TtsOnline.cacheKey(OnlineVoice.YOUDAO_US, "hello"),
        )
        assertEquals(
            "303913484941e8dde846eb4c949e8e1c36f896d8b800ea1361294b1b64006285",
            TtsOnline.cacheKey(OnlineVoice.BAIDU, "hello"),
        )
    }

    @Test
    fun cacheKey_variesByVoiceAndText_andIsFileNameSafe() {
        val base = TtsOnline.cacheKey(OnlineVoice.YOUDAO_US, "hello")
        assertEquals(64, base.length)
        assertTrue(base.all { it.isDigit() || it in 'a'..'f' })
        assertTrue(base != TtsOnline.cacheKey(OnlineVoice.YOUDAO_UK, "hello"))
        assertTrue(base != TtsOnline.cacheKey(OnlineVoice.YOUDAO_US, "hello!"))
        assertTrue(base != TtsOnline.cacheKey(OnlineVoice.BAIDU, "hello"))
    }

    @Test
    fun selectEvictions_underLimitsDeletesNothing() {
        val entries = listOf(
            TtsOnline.CacheEntry("a.mp3", 10, 1),
            TtsOnline.CacheEntry("b.mp3", 10, 2),
        )
        assertTrue(TtsOnline.selectEvictions(entries, maxFiles = 2, maxBytes = 100).isEmpty())
        assertTrue(TtsOnline.selectEvictions(emptyList()).isEmpty())
    }

    @Test
    fun selectEvictions_removesOldestFilesWhenTooMany() {
        val entries = listOf(
            TtsOnline.CacheEntry("newest.mp3", 10, 30),
            TtsOnline.CacheEntry("oldest.mp3", 10, 10),
            TtsOnline.CacheEntry("middle.mp3", 10, 20),
        )
        val evicted = TtsOnline.selectEvictions(entries, maxFiles = 2, maxBytes = 1000)
        assertEquals(listOf("oldest.mp3"), evicted)
    }

    @Test
    fun selectEvictions_removesOldestUntilSizeFits() {
        val entries = (1..5).map { index ->
            TtsOnline.CacheEntry("f$index.mp3", 10, index.toLong())
        }
        val evicted = TtsOnline.selectEvictions(entries, maxFiles = 10, maxBytes = 35)
        assertEquals(listOf("f1.mp3", "f2.mp3"), evicted)
    }

    @Test
    fun selectEvictions_keepsAtLeastTheNewestFilesEvenIfOversized() {
        val entries = (1..3).map { index ->
            TtsOnline.CacheEntry("f$index.mp3", 100, index.toLong())
        }
        // 单个文件就超过上限时，仍按“删到只剩最新一个”收敛，不会清空缓存
        assertEquals(
            listOf("f1.mp3", "f2.mp3"),
            TtsOnline.selectEvictions(entries, maxFiles = 1, maxBytes = 50),
        )
    }

    // ------------------------------------------------------------ 回退策略

    @Test
    fun shouldUseOnline_autoPrefersOnlineWhenAvailableAndShort() {
        assertTrue(TtsOnline.shouldUseOnline(TtsMode.AUTO, online = true, textLength = 10))
        assertTrue(TtsOnline.shouldUseOnline(TtsMode.ONLINE, online = true, textLength = 200))
        assertFalse(TtsOnline.shouldUseOnline(TtsMode.AUTO, online = false, textLength = 10))
        assertFalse(TtsOnline.shouldUseOnline(TtsMode.AUTO, online = true, textLength = 201))
        assertFalse(TtsOnline.shouldUseOnline(TtsMode.SYSTEM, online = true, textLength = 10))
    }

    @Test
    fun shouldFallbackToSystem_bothAutoAndOnline() {
        assertTrue(TtsOnline.shouldFallbackToSystem(TtsMode.AUTO))
        assertTrue(TtsOnline.shouldFallbackToSystem(TtsMode.ONLINE))
        assertFalse(TtsOnline.shouldFallbackToSystem(TtsMode.SYSTEM))
    }

    @Test
    fun modeAndVoice_parseTolerantDefaults() {
        assertEquals(TtsMode.AUTO, TtsMode.parse(null))
        assertEquals(TtsMode.AUTO, TtsMode.parse("bogus"))
        assertEquals(TtsMode.ONLINE, TtsMode.parse(" Online "))
        assertEquals(TtsMode.SYSTEM, TtsMode.parse("system"))
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse(null))
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse("nope"))
        assertEquals(OnlineVoice.YOUDAO_US, OnlineVoice.parse("youdao_us"))
        assertEquals(OnlineVoice.YOUDAO_UK, OnlineVoice.parse("youdao_uk"))
        assertEquals(OnlineVoice.BAIDU, OnlineVoice.parse("BAIDU"))
        assertEquals(OnlineVoice.EDGE_US_MALE, OnlineVoice.parse("edge_us_male"))
        assertEquals(49, OnlineVoice.selectable.size)
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.selectable.first())
    }

    @Test
    fun selectable_listsAllEdgeVoicesThenHttpSources() {
        val all = OnlineVoice.selectable
        assertEquals(49, all.size)
        assertEquals(46, all.count { it.isEdge })
        assertEquals(3, all.count { !it.isEdge })
        assertEquals(OnlineVoice.EDGE_US_FEMALE, all.first())
        assertTrue(all.drop(46).containsAll(listOf(OnlineVoice.YOUDAO_US, OnlineVoice.YOUDAO_UK, OnlineVoice.BAIDU)))
    }

    @Test
    fun allVoices_haveUniqueWireAndSynthesizableFields() {
        val all = OnlineVoice.selectable
        assertEquals(all.size, all.map { it.wire }.toSet().size)
        val edge = all.filter { it.isEdge }
        assertEquals(edge.size, edge.map { it.synthVoice }.toSet().size)
        assertTrue(edge.all { it.synthVoice.isNotBlank() })
        assertTrue(edge.all { it.localeTag.startsWith("en-") })
        assertTrue(edge.all { it.gender == "男" || it.gender == "女" })
        assertEquals(23, edge.count { it.gender == "男" })
        assertEquals(23, edge.count { it.gender == "女" })
        assertTrue(all.filter { !it.isEdge }.all { it.gender.isEmpty() })
    }

    @Test
    fun parse_acceptsWireAndEdgeShortName() {
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse("edge_us_female"))
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse("en-US-JennyNeural"))
        assertEquals(OnlineVoice.EDGE_EN_US_AVANEURAL, OnlineVoice.parse("en-US-AvaNeural"))
        assertEquals(OnlineVoice.EDGE_EN_US_AVANEURAL, OnlineVoice.parse("EN-US-AVANEURAL"))
        assertEquals(OnlineVoice.EDGE_EN_GB_HOLLIENEURAL, OnlineVoice.parse("en-GB-HollieNeural"))
        assertEquals(OnlineVoice.EDGE_EN_TZ_IMANINEURAL, OnlineVoice.parse("en-TZ-ImaniNeural"))
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse("  "))
        assertEquals(OnlineVoice.EDGE_US_FEMALE, OnlineVoice.parse("not-a-voice"))
    }

    @Test
    fun gender_isSetForEdgeVoicesOnly() {
        assertEquals("女", OnlineVoice.EDGE_US_FEMALE.gender) // Jenny
        assertEquals("男", OnlineVoice.EDGE_US_MALE.gender) // Guy
        assertEquals("女", OnlineVoice.EDGE_GB_FEMALE.gender) // Sonia
        assertEquals("男", OnlineVoice.EDGE_GB_MALE.gender) // Ryan
        assertEquals("女", OnlineVoice.EDGE_EN_US_AVANEURAL.gender)
        assertEquals("男", OnlineVoice.EDGE_EN_GB_OLIVERNEURAL.gender)
        assertEquals("", OnlineVoice.YOUDAO_US.gender)
        assertEquals("", OnlineVoice.BAIDU.gender)
    }

    @Test
    fun edgeSsml_worksForNewVoices() {
        assertEquals(
            "<speak version=\"1.0\" xmlns=\"http://www.w3.org/2001/10/synthesis\" xml:lang=\"en-US\">" +
                "<voice name=\"en-US-AvaNeural\">Hello world</voice></speak>",
            TtsOnline.edgeSsml(OnlineVoice.EDGE_EN_US_AVANEURAL, "Hello world"),
        )
        assertEquals(
            "<speak version=\"1.0\" xmlns=\"http://www.w3.org/2001/10/synthesis\" xml:lang=\"en-AU\">" +
                "<voice name=\"en-AU-NatashaNeural\">G&apos;day</voice></speak>",
            TtsOnline.edgeSsml(OnlineVoice.EDGE_EN_AU_NATASHANEURAL, "G'day"),
        )
    }

    // ------------------------------------------------------------ Edge TTS

    @Test
    fun edgeV1Token_matchesKnownVectors() {
        assertEquals(
            "42301B335578FEFDAE2637DED1ABD614505D432559EC08032B82048483726AFF",
            TtsOnline.edgeV1Token(1700000000L),
        )
        assertEquals(
            "ACD028435378CF0910D4DCF61563A13B8EC9FDA22753BDC061C26CD0AEEDB0E6",
            TtsOnline.edgeV1Token(1766476800L),
        )
    }

    @Test
    fun edgeV1Token_floorsToFiveMinuteWindow() {
        // 11644473600 能被 300 整除，因此 0..299 秒落在同一 token 窗口
        val first = TtsOnline.edgeV1Token(0L)
        assertEquals(first, TtsOnline.edgeV1Token(299L))
        assertTrue(first != TtsOnline.edgeV1Token(300L))
        assertEquals(64, first.length)
        assertTrue(first.all { it.isDigit() || it in 'A'..'F' })
    }

    @Test
    fun edgeWssUrl_containsKeyTokenAndVersion() {
        val url = TtsOnline.edgeWssUrl(OnlineVoice.EDGE_US_FEMALE, 1700000000L)
        assertTrue(url.startsWith(TtsOnline.EDGE_WSS_BASE + "?"))
        assertTrue(url.contains("Ocp-Apim-Subscription-Key=" + TtsOnline.EDGE_SUBSCRIPTION_KEY))
        assertTrue(url.contains("Sec-MS-GEC=42301B335578FEFDAE2637DED1ABD614505D432559EC08032B82048483726AFF"))
        assertTrue(url.endsWith("&Sec-MS-GEC-Version=" + TtsOnline.EDGE_TOKEN_VERSION))
    }

    @Test
    fun edgeVoiceMapping_coversFourNeuralVoices() {
        assertEquals("en-US-JennyNeural", OnlineVoice.EDGE_US_FEMALE.synthVoice)
        assertEquals("en-US-GuyNeural", OnlineVoice.EDGE_US_MALE.synthVoice)
        assertEquals("en-GB-SoniaNeural", OnlineVoice.EDGE_GB_FEMALE.synthVoice)
        assertEquals("en-GB-RyanNeural", OnlineVoice.EDGE_GB_MALE.synthVoice)
        assertEquals("en-US", OnlineVoice.EDGE_US_MALE.localeTag)
        assertEquals("en-GB", OnlineVoice.EDGE_GB_MALE.localeTag)
        assertTrue(OnlineVoice.EDGE_US_FEMALE.isEdge)
        assertFalse(OnlineVoice.YOUDAO_US.isEdge)
        assertFalse(OnlineVoice.BAIDU.isEdge)
    }

    @Test
    fun edgeSsml_containsVoiceAndEscapedText() {
        assertEquals(
            "<speak version=\"1.0\" xmlns=\"http://www.w3.org/2001/10/synthesis\" xml:lang=\"en-US\">" +
                "<voice name=\"en-US-GuyNeural\">Tom &amp; Jerry</voice></speak>",
            TtsOnline.edgeSsml(OnlineVoice.EDGE_US_MALE, "Tom & Jerry"),
        )
        assertEquals(
            "<speak version=\"1.0\" xmlns=\"http://www.w3.org/2001/10/synthesis\" xml:lang=\"en-GB\">" +
                "<voice name=\"en-GB-SoniaNeural\">a &lt;b&gt; &quot;c&quot; &apos;d&apos;</voice></speak>",
            TtsOnline.edgeSsml(OnlineVoice.EDGE_GB_FEMALE, "a <b> \"c\" 'd'"),
        )
        assertEquals("&amp;&lt;&gt;&quot;&apos;", TtsOnline.xmlEscape("&<>\"'"))
    }

    @Test
    fun edgeFrames_haveRequiredHeaders() {
        val configFrame = TtsOnline.edgeSpeechConfigFrame(1700000000L)
        assertTrue(configFrame.startsWith("X-Timestamp:Tue Nov 14 2023 22:13:20 GMT+0000 (Coordinated Universal Time)\r\n"))
        assertTrue(configFrame.contains("Content-Type:application/json; charset=utf-8"))
        assertTrue(configFrame.contains("Path:speech.config"))
        assertTrue(configFrame.contains("\"outputFormat\":\"audio-24khz-48kbitrate-mono-mp3\""))

        val requestId = "0123456789abcdef0123456789abcdef"
        val ssmlFrame = TtsOnline.edgeSsmlFrame(requestId, OnlineVoice.EDGE_US_MALE, "hello", 1700000000L)
        assertTrue(ssmlFrame.startsWith("X-RequestId:$requestId\r\n"))
        assertTrue(ssmlFrame.contains("Path:ssml"))
        assertTrue(ssmlFrame.contains("X-Timestamp:Tue Nov 14 2023 22:13:20 GMT+0000 (Coordinated Universal Time)Z"))
        assertTrue(ssmlFrame.endsWith(TtsOnline.edgeSsml(OnlineVoice.EDGE_US_MALE, "hello")))
    }

    @Test
    fun parseEdgeFrame_readsHeaderAndPayload() {
        val header = "Path:audio\r\nX-RequestId:abc"
        val payload = byteArrayOf(0xFF.toByte(), 0xFB.toByte(), 0x90.toByte(), 0x00)
        val frameBytes = edgeFrameBytes(header, payload)
        val frame = TtsOnline.parseEdgeFrame(frameBytes)
        assertEquals("audio", frame?.path)
        assertTrue(frame != null)
        assertArrayEquals(payload, frame!!.payload)
    }

    @Test
    fun parseEdgeFrame_readsTurnEndAndRejectsMalformed() {
        val turnEnd = TtsOnline.parseEdgeFrame(edgeFrameBytes("Path:turn.end", ByteArray(0)))
        assertEquals("turn.end", turnEnd?.path)
        assertTrue(turnEnd != null)
        assertEquals(0, turnEnd!!.payload.size)

        assertNull(TtsOnline.parseEdgeFrame(ByteArray(1)))
        // header 长度超出实际字节
        assertNull(TtsOnline.parseEdgeFrame(byteArrayOf(0x00, 0x10, 0x41)))
        // 没有 Path 头
        assertNull(TtsOnline.parseEdgeFrame(edgeFrameBytes("Content-Type:text/plain", ByteArray(0))))
    }

    @Test
    fun edgeCacheKey_differsFromOtherProvidersAndVoices() {
        assertEquals(
            "8ab0d382f6cb44fc8308600e7a92b0dd11334b9b90a74b437c714683fa9bc7e8",
            TtsOnline.cacheKey(OnlineVoice.EDGE_US_FEMALE, "hello"),
        )
        assertTrue(
            TtsOnline.cacheKey(OnlineVoice.EDGE_US_FEMALE, "hello") !=
                TtsOnline.cacheKey(OnlineVoice.EDGE_US_MALE, "hello"),
        )
        assertTrue(
            TtsOnline.cacheKey(OnlineVoice.EDGE_US_FEMALE, "hello") !=
                TtsOnline.cacheKey(OnlineVoice.YOUDAO_US, "hello"),
        )
    }

    private fun edgeFrameBytes(header: String, payload: ByteArray): ByteArray {
        val headerBytes = header.toByteArray(Charsets.UTF_8)
        val bytes = ByteArray(2 + headerBytes.size + payload.size)
        bytes[0] = ((headerBytes.size shr 8) and 0xFF).toByte()
        bytes[1] = (headerBytes.size and 0xFF).toByte()
        headerBytes.copyInto(bytes, 2)
        payload.copyInto(bytes, 2 + headerBytes.size)
        return bytes
    }

    // ------------------------------------------------------------ 系统音色挑选

    @Test
    fun pickBestEnglishVoice_prefersConfiguredName() {
        val voices = listOf(
            SystemVoiceOption("en-us-x-high", "en-US", quality = 400, latency = 300),
            SystemVoiceOption("en-gb-x-best", "en-GB", quality = 500, latency = 100),
        )
        assertEquals("en-us-x-high", TtsPolicy.pickBestEnglishVoice(voices, "en-us-x-high")?.name)
    }

    @Test
    fun pickBestEnglishVoice_fallsBackToBestQualityThenLatency() {
        val voices = listOf(
            SystemVoiceOption("en-us-normal", "en-US", quality = 300, latency = 100),
            SystemVoiceOption("en-us-high-slow", "en-US", quality = 400, latency = 500),
            SystemVoiceOption("en-us-high-fast", "en-US", quality = 400, latency = 200),
        )
        assertEquals("en-us-high-fast", TtsPolicy.pickBestEnglishVoice(voices)?.name)
    }

    @Test
    fun pickBestEnglishVoice_ignoresNonEnglishAndUnknownName() {
        val onlyChinese = listOf(SystemVoiceOption("zh-cn-x", "zh-CN", quality = 500, latency = 100))
        assertNull(TtsPolicy.pickBestEnglishVoice(onlyChinese))
        assertNull(TtsPolicy.pickBestEnglishVoice(emptyList()))

        val voices = listOf(SystemVoiceOption("en-us-x", "en-US", quality = 400, latency = 200))
        // 指定音色不存在时自动挑选最佳英语音色，而不是回退默认语言
        assertEquals("en-us-x", TtsPolicy.pickBestEnglishVoice(voices, "gone")?.name)
    }

    @Test
    fun qualityAndLatencyLabels_areStable() {
        assertEquals("优", TtsPolicy.qualityLabel(500))
        assertEquals("良", TtsPolicy.qualityLabel(400))
        assertEquals("一般", TtsPolicy.qualityLabel(300))
        assertEquals("较差", TtsPolicy.qualityLabel(100))
        assertEquals("低", TtsPolicy.latencyLabel(100))
        assertEquals("中", TtsPolicy.latencyLabel(300))
        assertEquals("高", TtsPolicy.latencyLabel(500))
    }

    @Test
    fun systemVoiceOption_localeLabelUsesDash() {
        assertEquals("en-US", SystemVoiceOption("v", "en_US", 400, 300).localeLabel)
    }
}
