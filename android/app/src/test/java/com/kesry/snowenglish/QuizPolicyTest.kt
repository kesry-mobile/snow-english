package com.kesry.snowenglish

import com.kesry.snowenglish.domain.model.Definition
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.quiz.QuizBuilder
import com.kesry.snowenglish.domain.quiz.QuizMode
import com.kesry.snowenglish.domain.quiz.QuizPolicy
import com.kesry.snowenglish.domain.quiz.QuizType
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** v0.8.0：做题（选择/默写/填写）的答案判定、例句挖空与出题逻辑。 */
class QuizPolicyTest {
    private fun word(
        id: Long,
        headword: String,
        meaning: String = "$headword 的释义",
        example: String = "",
        pos: String = "v.",
    ) = Word(
        id = id,
        packCode = "test",
        headword = headword,
        partOfSpeech = pos,
        definitions = listOf(Definition(pos = pos, meaning = meaning, example = example)),
    )

    private val pool = listOf(
        word(1, "abandon", "放弃", "They had to abandon the plan."),
        word(2, "benefit", "益处", "The new rule will benefit everyone."),
        word(3, "curious", "好奇的", "She is curious about space."),
        word(4, "determine", "决定", "We must determine the cause."),
        word(5, "eager", "渴望的", "He is eager to learn."),
    )

    @Test
    fun normalizeAnswer_ignoresCaseWhitespaceAndEdgePunctuation() {
        assertEquals("abandon", QuizPolicy.normalizeAnswer("  Abandon.  "))
        assertEquals("look after", QuizPolicy.normalizeAnswer("\"look after\""))
        assertEquals("don't", QuizPolicy.normalizeAnswer(" Don't "))
        assertEquals("", QuizPolicy.normalizeAnswer("   "))
        assertEquals("well-known", QuizPolicy.normalizeAnswer("well-known"))
    }

    @Test
    fun isCorrect_acceptsCaseWhitespaceAndPunctuationVariants() {
        assertTrue(QuizPolicy.isCorrect("abandon", "abandon"))
        assertTrue(QuizPolicy.isCorrect(" ABANDON ", "abandon"))
        assertTrue(QuizPolicy.isCorrect("abandon.", "abandon"))
        assertTrue(QuizPolicy.isCorrect("look after", "look after"))
        assertTrue(QuizPolicy.isCorrect("Look After!", "look after"))
    }

    @Test
    fun isCorrect_rejectsWrongBlankAndPartialAnswers() {
        assertFalse(QuizPolicy.isCorrect("abando", "abandon"))
        assertFalse(QuizPolicy.isCorrect("abandoned", "abandon"))
        assertFalse(QuizPolicy.isCorrect("", "abandon"))
        assertFalse(QuizPolicy.isCorrect("   ", "abandon"))
        assertFalse(QuizPolicy.isCorrect("abandon", ""))
    }

    @Test
    fun blankSentence_replacesWholeWordOnly() {
        assertEquals(
            "They had to ______ the plan.",
            QuizPolicy.blankSentence("They had to abandon the plan.", "abandon"),
        )
        // 大小写不敏感
        assertEquals(
            "______ the plan.",
            QuizPolicy.blankSentence("Abandon the plan.", "abandon"),
        )
        // 不匹配更长单词的一部分
        assertNull(QuizPolicy.blankSentence("They abandoned the plan.", "abandon"))
        // 不匹配子串
        assertNull(QuizPolicy.blankSentence("The abandoned house.", "band"))
        // 短语整词匹配
        assertEquals(
            "I will ______ the baby.",
            QuizPolicy.blankSentence("I will look after the baby.", "look after"),
        )
    }

    @Test
    fun blankSentence_rejectsBlankInputs() {
        assertNull(QuizPolicy.blankSentence("", "abandon"))
        assertNull(QuizPolicy.blankSentence("They abandon it.", ""))
        assertNull(QuizPolicy.blankSentence("They abandon it.", "   "))
    }

    @Test
    fun findExample_returnsFirstBlankableSentence() {
        val sentences = listOf("No target here.", "We abandon it.", "They abandon the plan.")
        assertEquals("We ______ it.", QuizPolicy.findExample(sentences, "abandon"))
        assertNull(QuizPolicy.findExample(sentences, "missing"))
        assertNull(QuizPolicy.findExample(emptyList(), "abandon"))
    }

    @Test
    fun build_choiceMode_hasFourOptionsAndCorrectIndex() {
        val result = QuizBuilder.build(QuizMode.CHOICE, pool)
        assertEquals(5, result.questions.size)
        result.questions.forEach { question ->
            assertTrue(
                question.type == QuizType.WORD_TO_MEANING || question.type == QuizType.MEANING_TO_WORD,
            )
            assertEquals(4, question.options.size)
            assertEquals(question.answerText, question.options[question.correctIndex])
            assertEquals(4, question.options.distinct().size)
        }
    }

    @Test
    fun build_choiceMode_needsAtLeastFourWords() {
        val result = QuizBuilder.build(QuizMode.CHOICE, pool.take(3))
        assertTrue(result.questions.isEmpty())
    }

    @Test
    fun build_dictationMode_usesMeaningAsPrompt() {
        val result = QuizBuilder.build(QuizMode.DICTATION, pool)
        assertEquals(5, result.questions.size)
        result.questions.forEach { question ->
            assertEquals(QuizType.SPELLING, question.type)
            assertEquals(question.word.headword, question.answerText)
            assertEquals(question.word.meaning, question.prompt)
            assertTrue(question.options.isEmpty())
        }
    }

    @Test
    fun build_fillBlankMode_blanksExampleFromDefinitions() {
        val result = QuizBuilder.build(QuizMode.FILL_BLANK, pool)
        assertEquals(5, result.questions.size)
        assertFalse(result.fillBlankFallback)
        result.questions.forEach { question ->
            assertEquals(QuizType.FILL_BLANK, question.type)
            assertTrue(question.prompt.contains(QuizPolicy.BLANK))
            assertEquals(question.word.headword, question.answerText)
            assertFalse(question.prompt.contains(question.word.headword, ignoreCase = true))
        }
    }

    @Test
    fun build_fillBlankMode_usesCachedExampleAndFallsBackForWordWithoutExample() {
        val words = listOf(word(1, "abandon", "放弃"), word(2, "benefit", "益处"))
        val result = QuizBuilder.build(
            mode = QuizMode.FILL_BLANK,
            pool = words,
            examples = mapOf(1L to listOf("They had to abandon the plan.")),
        )
        assertTrue(result.fillBlankFallback)
        assertEquals(2, result.questions.size)
        val filled = result.questions.first { it.word.id == 1L }
        assertEquals(QuizType.FILL_BLANK, filled.type)
        assertEquals("They had to ______ the plan.", filled.prompt)
        val fallback = result.questions.first { it.word.id == 2L }
        assertEquals(QuizType.SPELLING, fallback.type)
    }

    @Test
    fun build_fillBlankMode_fallsBackToDictationWithoutExamples() {
        val words = listOf(word(1, "abandon", "放弃"), word(2, "benefit", "益处"))
        val result = QuizBuilder.build(QuizMode.FILL_BLANK, words)
        assertTrue(result.fillBlankFallback)
        assertEquals(2, result.questions.size)
        result.questions.forEach { assertEquals(QuizType.SPELLING, it.type) }
    }

    @Test
    fun build_mixedMode_includesAllThreePracticeTypes() {
        val result = QuizBuilder.build(QuizMode.MIXED, pool)
        val types = result.questions.map { it.type }.toSet()
        assertTrue(types.contains(QuizType.FILL_BLANK))
        assertTrue(types.contains(QuizType.SPELLING))
        assertTrue(types.contains(QuizType.WORD_TO_MEANING) || types.contains(QuizType.MEANING_TO_WORD))
    }

    @Test
    fun build_limitsQuestionCountAndHandlesEmptyPool() {
        val many = (1L..30L).map { word(it, "word$it", "释义$it", "This is word$it.") }
        assertEquals(10, QuizBuilder.build(QuizMode.DICTATION, many).questions.size)
        assertTrue(QuizBuilder.build(QuizMode.DICTATION, emptyList()).questions.isEmpty())
        assertTrue(QuizBuilder.build(QuizMode.CHOICE, pool, max = 0).questions.isEmpty())
    }
}
