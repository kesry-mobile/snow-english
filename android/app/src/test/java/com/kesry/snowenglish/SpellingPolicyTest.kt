package com.kesry.snowenglish

import com.kesry.snowenglish.domain.study.SpellingPolicy
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * v0.4.0：默写弹窗策略（已拼写不再弹窗、拼写忽略大小写、错误重试）纯逻辑测试。
 */
class SpellingPolicyTest {
    @Test
    fun decide_requiresSpellingUntilWordIsSpelledInSession() {
        val spelled = mutableSetOf<Long>()
        assertEquals(
            SpellingPolicy.Decision.NeedsSpelling(SpellingPolicy.Action.REMEMBER),
            SpellingPolicy.decide(SpellingPolicy.Action.REMEMBER, wordId = 5L, spelledIds = spelled),
        )
        assertEquals(
            SpellingPolicy.Decision.NeedsSpelling(SpellingPolicy.Action.NEXT),
            SpellingPolicy.decide(SpellingPolicy.Action.NEXT, wordId = 5L, spelledIds = spelled),
        )

        spelled.add(5L)
        assertEquals(
            SpellingPolicy.Decision.Proceed(SpellingPolicy.Action.REMEMBER),
            SpellingPolicy.decide(SpellingPolicy.Action.REMEMBER, wordId = 5L, spelledIds = spelled),
        )
        assertEquals(
            SpellingPolicy.Decision.Proceed(SpellingPolicy.Action.NEXT),
            SpellingPolicy.decide(SpellingPolicy.Action.NEXT, wordId = 5L, spelledIds = spelled),
        )
        // 其他词未拼写过仍需要默写
        assertEquals(
            SpellingPolicy.Decision.NeedsSpelling(SpellingPolicy.Action.NEXT),
            SpellingPolicy.decide(SpellingPolicy.Action.NEXT, wordId = 6L, spelledIds = spelled),
        )
    }

    @Test
    fun needsSpelling_matchesDecision() {
        assertTrue(SpellingPolicy.needsSpelling(1L, emptySet()))
        assertTrue(SpellingPolicy.needsSpelling(2L, setOf(1L)))
        assertFalse(SpellingPolicy.needsSpelling(1L, setOf(1L)))
    }

    @Test
    fun isCorrect_ignoresCaseAndSurroundingWhitespace() {
        assertTrue(SpellingPolicy.isCorrect("abandon", "abandon"))
        assertTrue(SpellingPolicy.isCorrect("ABANDON", "abandon"))
        assertTrue(SpellingPolicy.isCorrect("  Abandon  ", "abandon"))
        assertTrue(SpellingPolicy.isCorrect("Abandon", " Abandon "))
        assertTrue(SpellingPolicy.isCorrect("LOOK AFTER", "look after"))
    }

    @Test
    fun isCorrect_rejectsWrongInputAndBlankValues() {
        assertFalse(SpellingPolicy.isCorrect("abando", "abandon"))
        assertFalse(SpellingPolicy.isCorrect("abandoned", "abandon"))
        assertFalse(SpellingPolicy.isCorrect("", "abandon"))
        assertFalse(SpellingPolicy.isCorrect("   ", "abandon"))
        assertFalse(SpellingPolicy.isCorrect("abandon", ""))
        assertFalse(SpellingPolicy.isCorrect("", ""))
    }

    @Test
    fun normalize_trimsAndLowercases() {
        assertEquals("abandon", SpellingPolicy.normalize("  AbAnDoN  "))
        assertEquals("", SpellingPolicy.normalize("   "))
    }

    @Test
    fun flow_correctSpellingUnlocksActionAndWrongInputDoesNotRecord() {
        val spelled = mutableSetOf<Long>()
        val wordId = 42L
        // 错误：不记录 spelledIds，需要重试
        assertFalse(SpellingPolicy.isCorrect("wrong", "abandon"))
        assertEquals(
            SpellingPolicy.Decision.NeedsSpelling(SpellingPolicy.Action.REMEMBER),
            SpellingPolicy.decide(SpellingPolicy.Action.REMEMBER, wordId, spelled),
        )
        // 正确：记录后动作直接放行
        if (SpellingPolicy.isCorrect("Abandon", "abandon")) spelled.add(wordId)
        assertEquals(
            SpellingPolicy.Decision.Proceed(SpellingPolicy.Action.REMEMBER),
            SpellingPolicy.decide(SpellingPolicy.Action.REMEMBER, wordId, spelled),
        )
    }
}
