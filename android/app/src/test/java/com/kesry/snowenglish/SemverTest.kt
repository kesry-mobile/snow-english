package com.kesry.snowenglish

import com.kesry.snowenglish.domain.update.Semver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** 语义化版本解析与比较（检查更新用）。 */
class SemverTest {
    @Test
    fun parse_acceptsThreeNumericPartsWithOptionalVPrefix() {
        assertEquals(Semver(0, 1, 2), Semver.parse("0.1.2"))
        assertEquals(Semver(1, 2, 3), Semver.parse("v1.2.3"))
        assertEquals(Semver(1, 2, 3), Semver.parse("  V1.2.3 "))
        assertEquals(Semver(12, 34, 56), Semver.parse("12.34.56"))
        assertEquals(Semver(0, 0, 0), Semver.parse("0.0.0"))
    }

    @Test
    fun parse_rejectsMalformedVersions() {
        assertNull(Semver.parse(null))
        assertNull(Semver.parse(""))
        assertNull(Semver.parse("1.2"))
        assertNull(Semver.parse("1"))
        assertNull(Semver.parse("1.2.3.4"))
        assertNull(Semver.parse("1.2.3-beta"))
        assertNull(Semver.parse("1.2.x"))
        assertNull(Semver.parse("abc"))
        assertNull(Semver.parse("android-v0.1.2"))
    }

    @Test
    fun compare_ordersByMajorThenMinorThenPatch() {
        assertTrue(Semver.parse("0.1.2")!! > Semver.parse("0.1.1")!!)
        assertTrue(Semver.parse("0.2.0")!! > Semver.parse("0.1.99")!!)
        assertTrue(Semver.parse("1.0.0")!! > Semver.parse("0.99.99")!!)
        assertTrue(Semver.parse("0.1.10")!! > Semver.parse("0.1.2")!!)
        assertEquals(0, Semver.parse("0.1.2")!!.compareTo(Semver.parse("v0.1.2")!!))
        assertTrue(Semver.parse("0.1.2")!! < Semver.parse("0.1.10")!!)
    }

    @Test
    fun isNewer_comparesCandidateAgainstCurrent() {
        assertTrue(Semver.isNewer("0.1.2", "0.1.1"))
        assertTrue(Semver.isNewer("1.0.0", "0.99.99"))
        assertTrue(Semver.isNewer("0.1.10", "0.1.2"))
        assertFalse(Semver.isNewer("0.1.1", "0.1.1"))
        assertFalse(Semver.isNewer("0.1.0", "0.1.1"))
        assertFalse(Semver.isNewer("0.0.0", "0.0.0"))
    }

    @Test
    fun isNewer_handlesUnparseableInputs() {
        assertFalse(Semver.isNewer(null, "0.1.1"))
        assertFalse(Semver.isNewer("bad", "0.1.1"))
        // 当前版本无法解析（如开发构建）时，任何合法版本都视为更新
        assertTrue(Semver.isNewer("0.1.0", "dev"))
        assertTrue(Semver.isNewer("0.1.0", null))
    }

    @Test
    fun toString_roundTrips() {
        assertEquals("1.2.3", Semver(1, 2, 3).toString())
        assertEquals(Semver(1, 2, 3), Semver.parse(Semver(1, 2, 3).toString()))
    }
}
