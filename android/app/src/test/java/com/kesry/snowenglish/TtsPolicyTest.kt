package com.kesry.snowenglish

import com.kesry.snowenglish.util.TtsPolicy
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * v0.4.0：TTS 纯逻辑测试（语速/音调范围、Locale 回退判定、待朗读文本清理）。
 */
class TtsPolicyTest {
    @Test
    fun clampRate_keepsSettingsRange() {
        assertEquals(0.5f, TtsPolicy.clampRate(0.1f), 0.0001f)
        assertEquals(1.5f, TtsPolicy.clampRate(2.5f), 0.0001f)
        assertEquals(0.5f, TtsPolicy.clampRate(0.5f), 0.0001f)
        assertEquals(1.5f, TtsPolicy.clampRate(1.5f), 0.0001f)
        assertEquals(1.25f, TtsPolicy.clampRate(1.25f), 0.0001f)
        assertEquals(TtsPolicy.DEFAULT_RATE, TtsPolicy.clampRate(Float.NaN), 0.0001f)
    }

    @Test
    fun clampPitch_keepsReasonableRange() {
        assertEquals(0.5f, TtsPolicy.clampPitch(0.0f), 0.0001f)
        assertEquals(2.0f, TtsPolicy.clampPitch(3.0f), 0.0001f)
        assertEquals(1.0f, TtsPolicy.clampPitch(1.0f), 0.0001f)
        assertEquals(TtsPolicy.DEFAULT_PITCH, TtsPolicy.clampPitch(Float.NaN), 0.0001f)
    }

    @Test
    fun needsLanguageFallback_matchesTextToSpeechResults() {
        // LANG_MISSING_DATA = -1, LANG_NOT_SUPPORTED = -2
        assertTrue(TtsPolicy.needsLanguageFallback(TtsPolicy.LANG_MISSING_DATA))
        assertTrue(TtsPolicy.needsLanguageFallback(TtsPolicy.LANG_NOT_SUPPORTED))
        assertTrue(TtsPolicy.needsLanguageFallback(-3))
        // LANG_AVAILABLE = 0, LANG_COUNTRY_AVAILABLE = 1, LANG_COUNTRY_VAR_AVAILABLE = 2
        assertFalse(TtsPolicy.needsLanguageFallback(0))
        assertFalse(TtsPolicy.needsLanguageFallback(1))
        assertFalse(TtsPolicy.needsLanguageFallback(2))
    }

    @Test
    fun sanitize_trimsAndDropsBlankText() {
        assertEquals("hello", TtsPolicy.sanitize("  hello  "))
        assertNull(TtsPolicy.sanitize(""))
        assertNull(TtsPolicy.sanitize("   \t\n"))
    }
}
