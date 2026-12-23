package com.kesry.snowenglish.domain.quiz

import com.kesry.snowenglish.domain.model.Word
import java.util.Locale

/** 做题方式：选择、默写、填写（例句填空），另保留听力与三种混合。 */
enum class QuizMode { CHOICE, DICTATION, FILL_BLANK, MIXED, LISTENING }

/** 单题呈现类型。 */
enum class QuizType { WORD_TO_MEANING, MEANING_TO_WORD, SPELLING, LISTENING, FILL_BLANK }

/** 一道题：prompt 为主提示（单词/释义/挖空例句），hint 为补充提示。 */
data class QuizQuestion(
    val type: QuizType,
    val word: Word,
    val prompt: String,
    val hint: String,
    val options: List<String>,
    val correctIndex: Int,
    val answerText: String,
)

/** 错题：term 为题目提示，answer 为正确答案。 */
data class QuizWrong(val term: String, val answer: String)

data class QuizBuildResult(
    val questions: List<QuizQuestion>,
    /** 填空题因缺少例句回退为默写。 */
    val fillBlankFallback: Boolean = false,
)

/**
 * 做题纯逻辑（v0.8.0）：答案归一化、例句挖空、按模式出题。
 * 不依赖 Android/Room，便于单元测试（QuizPolicyTest）。
 */
object QuizPolicy {
    const val BLANK = "______"

    /** 去首尾空白 + 小写。 */
    fun normalize(input: String): String = input.trim().lowercase(Locale.ROOT)

    /** 答案归一化：去首尾空白/小写，并去掉首尾标点（保留词内连字符与撇号）。 */
    fun normalizeAnswer(input: String): String =
        normalize(input)
            .replace(Regex("^[^a-z0-9']+"), "")
            .replace(Regex("[^a-z0-9']+$"), "")

    /** 默写/填空判定：忽略大小写、首尾空白与首尾标点；空输入或空答案均为错。 */
    fun isCorrect(input: String, expected: String): Boolean {
        val actual = normalizeAnswer(input)
        val target = normalizeAnswer(expected)
        return actual.isNotEmpty() && target.isNotEmpty() && actual == target
    }

    /**
     * 在例句中定位目标词并挖空（整词匹配，忽略大小写；目标词可含空格/连字符）。
     * 找不到目标词返回 null。
     */
    fun blankSentence(sentence: String, word: String): String? {
        val text = sentence.trim()
        val target = word.trim()
        if (text.isEmpty() || target.isEmpty()) return null
        val pattern = Regex(
            "(?<![A-Za-z0-9])${Regex.escape(target)}(?![A-Za-z0-9])",
            RegexOption.IGNORE_CASE,
        )
        val match = pattern.find(text) ?: return null
        return text.substring(0, match.range.first) + BLANK + text.substring(match.range.last + 1)
    }

    /** 依次尝试候选例句，返回第一条成功挖空的句子。 */
    fun findExample(sentences: List<String>, word: String): String? =
        sentences.asSequence()
            .mapNotNull { blankSentence(it, word) }
            .firstOrNull()
}

/** 按做题方式生成题目；题目优先从已学词抽取，不足时由调用方回退全词库。 */
object QuizBuilder {
    fun build(
        mode: QuizMode,
        pool: List<Word>,
        examples: Map<Long, List<String>> = emptyMap(),
        max: Int = 10,
    ): QuizBuildResult {
        val words = pool.filter { it.meaning.isNotBlank() && it.headword.isNotBlank() }
        if (words.isEmpty() || max <= 0) return QuizBuildResult(emptyList())

        val types = when (mode) {
            QuizMode.CHOICE -> listOf(QuizType.WORD_TO_MEANING, QuizType.MEANING_TO_WORD)
            QuizMode.DICTATION -> listOf(QuizType.SPELLING)
            QuizMode.FILL_BLANK -> listOf(QuizType.FILL_BLANK)
            QuizMode.LISTENING -> listOf(QuizType.LISTENING)
            QuizMode.MIXED -> listOf(
                QuizType.WORD_TO_MEANING,
                QuizType.MEANING_TO_WORD,
                QuizType.SPELLING,
                QuizType.FILL_BLANK,
            )
        }

        var fallback = false
        val chosen = words.shuffled().take(minOf(max, words.size))
        val questions = chosen.mapIndexedNotNull { index, word ->
            var type = types[index % types.size]
            if (type == QuizType.FILL_BLANK) {
                val sentences = (examples[word.id] ?: emptyList()) + word.definitions.map { it.example }
                val blanked = QuizPolicy.findExample(sentences, word.headword)
                if (blanked == null) {
                    fallback = true
                    type = QuizType.SPELLING
                } else {
                    return@mapIndexedNotNull QuizQuestion(
                        type = type,
                        word = word,
                        prompt = blanked,
                        hint = word.meaning,
                        options = emptyList(),
                        correctIndex = -1,
                        answerText = word.headword,
                    )
                }
            }
            when (type) {
                QuizType.WORD_TO_MEANING -> choiceQuestion(
                    type, word, words, prompt = word.headword, hint = "选择正确的中文释义",
                    optionOf = { it.meaning },
                )
                QuizType.MEANING_TO_WORD -> choiceQuestion(
                    type, word, words, prompt = word.meaning, hint = "选择对应的英文单词",
                    optionOf = { it.headword },
                )
                QuizType.LISTENING -> choiceQuestion(
                    type, word, words, prompt = "听发音，选择正确释义", hint = "点击播放发音",
                    optionOf = { it.meaning },
                )
                QuizType.SPELLING -> QuizQuestion(
                    type = type,
                    word = word,
                    prompt = word.meaning,
                    hint = "根据释义拼写英文单词",
                    options = emptyList(),
                    correctIndex = -1,
                    answerText = word.headword,
                )
                QuizType.FILL_BLANK -> null
            }
        }
        return QuizBuildResult(questions = questions, fillBlankFallback = fallback)
    }

    private fun choiceQuestion(
        type: QuizType,
        word: Word,
        words: List<Word>,
        prompt: String,
        hint: String,
        optionOf: (Word) -> String,
    ): QuizQuestion? {
        val answer = optionOf(word)
        if (answer.isBlank()) return null
        val distractors = words.asSequence()
            .filter { it.id != word.id }
            .map(optionOf)
            .filter { it.isNotBlank() && it != answer }
            .distinct()
            .shuffled()
            .take(3)
            .toList()
        if (distractors.size < 3) return null
        val options = (distractors + answer).shuffled()
        return QuizQuestion(
            type = type,
            word = word,
            prompt = prompt,
            hint = hint,
            options = options,
            correctIndex = options.indexOf(answer),
            answerText = answer,
        )
    }
}
