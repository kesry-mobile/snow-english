package com.kesry.snowenglish

import com.kesry.snowenglish.util.OnlineVoice
import com.kesry.snowenglish.util.SystemVoiceOption
import com.kesry.snowenglish.util.TtsMode
import com.kesry.snowenglish.util.TtsOnline
import com.kesry.snowenglish.util.TtsPolicy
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
        assertEquals(OnlineVoice.YOUDAO_US, OnlineVoice.parse(null))
        assertEquals(OnlineVoice.YOUDAO_US, OnlineVoice.parse("nope"))
        assertEquals(OnlineVoice.YOUDAO_UK, OnlineVoice.parse("youdao_uk"))
        assertEquals(OnlineVoice.BAIDU, OnlineVoice.parse("BAIDU"))
        assertEquals(3, OnlineVoice.selectable.size)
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
