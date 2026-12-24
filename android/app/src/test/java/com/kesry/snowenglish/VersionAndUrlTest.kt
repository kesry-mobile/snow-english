package com.kesry.snowenglish

import com.kesry.snowenglish.util.ServerUrl
import com.kesry.snowenglish.util.VersionUtils
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class VersionUtilsTest {
    @Test
    fun parse_splitsMajorMinorPatch() {
        assertEquals(Triple(0, 1, 0), VersionUtils.parse("0.1.0"))
        assertEquals(Triple(1, 2, 3), VersionUtils.parse("1.2.3"))
        assertEquals(Triple(12, 34, 56), VersionUtils.parse("12.34.56"))
        assertEquals(Triple(2, 0, 0), VersionUtils.parse("v2.0.0"))
    }

    @Test
    fun parse_toleratesMissingOrInvalidParts() {
        assertEquals(Triple(1, 2, 0), VersionUtils.parse("1.2"))
        assertEquals(Triple(1, 0, 0), VersionUtils.parse("1"))
        assertEquals(Triple(0, 0, 0), VersionUtils.parse("bad"))
        assertEquals(Triple(0, 0, 0), VersionUtils.parse(""))
    }

    @Test
    fun versionCode_formulaIsMajor10000Minor100Patch() {
        assertEquals(100, VersionUtils.versionCodeOf("0.1.0"))
        assertEquals(10203, VersionUtils.versionCodeOf("1.2.3"))
        assertEquals(20000, VersionUtils.versionCodeOf("2.0.0"))
        assertEquals(123456, VersionUtils.versionCodeOf("12.34.56"))
        assertEquals(10000, VersionUtils.versionCodeOf("v1.0.0"))
        assertEquals(0, VersionUtils.versionCodeOf("invalid"))
    }

    @Test
    fun buildConfigVersionCode_matchesVersionUtilsFormula() {
        // 校验 Gradle 计算出的 versionCode 与 Kotlin 工具函数一致（VERSION 文件驱动）
        assertEquals(
            BuildConfig.VERSION_CODE,
            VersionUtils.versionCodeOf(BuildConfig.VERSION_NAME),
        )
    }

    @Test
    fun buildConfig_hasDefaultApiBaseUrl() {
        assertTrue(BuildConfig.API_BASE_URL.startsWith("http"))
    }
}

class ServerUrlTest {
    @Test
    fun normalize_trimsAndAddsScheme() {
        assertEquals("http://192.168.1.10:8080", ServerUrl.normalize("192.168.1.10:8080"))
        assertEquals("http://192.168.1.10:8080", ServerUrl.normalize("  http://192.168.1.10:8080/  "))
        assertEquals("https://api.snow-english.example", ServerUrl.normalize("https://api.snow-english.example/"))
        assertEquals("", ServerUrl.normalize("   "))
    }

    @Test
    fun normalize_stripsApiV1Suffix() {
        assertEquals("http://192.168.1.10:8080", ServerUrl.normalize("http://192.168.1.10:8080/api/v1"))
        assertEquals("http://192.168.1.10:8080", ServerUrl.normalize("http://192.168.1.10:8080/api/v1/"))
        assertEquals("https://example.com/snow", ServerUrl.normalize("https://example.com/snow/api/v1"))
    }

    @Test
    fun apiBase_appendsApiV1() {
        assertEquals("http://192.168.1.10:8080/api/v1", ServerUrl.apiBase("http://192.168.1.10:8080"))
        assertEquals("http://192.168.1.10:8080/api/v1", ServerUrl.apiBase("http://192.168.1.10:8080/"))
        assertEquals("http://192.168.1.10:8080/api/v1", ServerUrl.apiBase("http://192.168.1.10:8080/api/v1"))
        assertEquals("https://example.com/snow/api/v1", ServerUrl.apiBase("https://example.com/snow"))
        assertEquals("https://api.snow-english.example/api/v1", ServerUrl.apiBase(""))
    }

    @Test
    fun isValid_acceptsHttpAndHttpsHosts() {
        assertTrue(ServerUrl.isValid("http://192.168.1.10:8080"))
        assertTrue(ServerUrl.isValid("https://snow.example.com"))
        assertTrue(ServerUrl.isValid("192.168.1.10:8080"))
        assertTrue(ServerUrl.isValid("http://localhost:8080/api/v1"))
        assertTrue(ServerUrl.isValid("https://example.com/snow"))
    }

    @Test
    fun supportsIpv6LiteralHosts() {
        assertTrue(ServerUrl.isValid("http://[2001:db8::1]:18080"))
        assertTrue(ServerUrl.isValid("http://[2001:db8::1]"))
        assertTrue(ServerUrl.isValid("https://[2408:820c:a90b:d21::1]:18080"))
        assertTrue(ServerUrl.isValid("[2001:db8::1]:18080"))
        assertEquals("http://[2001:db8::1]:18080", ServerUrl.normalize(" [2001:db8::1]:18080/ "))
        assertEquals("http://[2001:db8::1]:18080", ServerUrl.normalize("http://[2001:db8::1]:18080/api/v1"))
        assertEquals("http://[2001:db8::1]:18080/api/v1", ServerUrl.apiBase("http://[2001:db8::1]:18080"))
        assertFalse(ServerUrl.isValid("http://[not-ipv6]:18080"))
    }

    @Test
    fun isValid_acceptsUppercaseScheme() {
        // v0.9.1：scheme 不区分大小写（与 normalize 的识别规则一致）
        assertTrue(ServerUrl.isValid("HTTP://192.168.1.10:8080"))
        assertTrue(ServerUrl.isValid("Https://snow.example.com"))
        assertTrue(ServerUrl.isValid("HTTPS://[2001:db8::1]:18080/api/v1"))
        assertEquals("HTTP://192.168.1.10:8080", ServerUrl.normalize("HTTP://192.168.1.10:8080/"))
        assertEquals("HTTP://192.168.1.10:8080/api/v1", ServerUrl.apiBase("HTTP://192.168.1.10:8080"))
    }

    @Test
    fun isValid_rejectsGarbage() {
        assertFalse(ServerUrl.isValid(""))
        assertFalse(ServerUrl.isValid("   "))
        assertFalse(ServerUrl.isValid("ftp://example.com"))
        assertFalse(ServerUrl.isValid("FTP://example.com"))
        assertFalse(ServerUrl.isValid("http://"))
        assertFalse(ServerUrl.isValid("HTTP://"))
        assertFalse(ServerUrl.isValid("http://exa mple.com"))
        assertFalse(ServerUrl.isValid("not a url"))
    }
}
