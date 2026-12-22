package com.kesry.snowenglish.ui.quiz

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.Word
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

enum class QuizType { WORD_TO_MEANING, MEANING_TO_WORD, SPELLING, LISTENING }

data class QuizQuestion(
    val type: QuizType,
    val word: Word,
    val prompt: String,
    val options: List<String>,
    val correctIndex: Int,
    val answerText: String,
)

/**
 * 测验（A-06）：看词选义、看义选词、拼写、听力（TTS）。
 * 题目优先从已学词抽取（不足 4 个时回退到词库全部单词），每套最多 10 题，答错计入当日统计。
 */
class QuizViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val questions: List<QuizQuestion> = emptyList(),
        val index: Int = 0,
        val selectedOption: Int? = null,
        val spellingInput: String = "",
        val answered: Boolean = false,
        val wasCorrect: Boolean = false,
        val correctCount: Int = 0,
        val finished: Boolean = false,
        val empty: Boolean = false,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    fun start() {
        _uiState.value = UiState(loading = true)
        viewModelScope.launch {
            val pool = runCatching {
                val learned = container.studyRepository.learnedWords(200)
                if (learned.count { it.meaning.isNotBlank() } >= 4) learned else container.studyRepository.allWords()
            }.getOrElse { emptyList() }
            val questions = buildQuestions(pool)
            _uiState.update {
                it.copy(
                    loading = false,
                    questions = questions,
                    empty = questions.isEmpty(),
                )
            }
        }
    }

    fun selectOption(index: Int) {
        val state = _uiState.value
        val question = state.questions.getOrNull(state.index) ?: return
        if (state.answered) return
        val correct = index == question.correctIndex
        _uiState.update {
            it.copy(
                selectedOption = index,
                answered = true,
                wasCorrect = correct,
                correctCount = it.correctCount + if (correct) 1 else 0,
            )
        }
        record(correct)
    }

    fun onSpellingChange(value: String) {
        if (_uiState.value.answered) return
        _uiState.update { it.copy(spellingInput = value) }
    }

    fun submitSpelling() {
        val state = _uiState.value
        val question = state.questions.getOrNull(state.index) ?: return
        if (state.answered || state.spellingInput.isBlank()) return
        val correct = state.spellingInput.trim().equals(question.answerText.trim(), ignoreCase = true)
        _uiState.update {
            it.copy(
                answered = true,
                wasCorrect = correct,
                correctCount = it.correctCount + if (correct) 1 else 0,
            )
        }
        record(correct)
    }

    fun next() {
        val state = _uiState.value
        if (!state.answered) return
        val nextIndex = state.index + 1
        if (nextIndex >= state.questions.size) {
            _uiState.update { it.copy(finished = true) }
        } else {
            _uiState.update {
                it.copy(
                    index = nextIndex,
                    selectedOption = null,
                    spellingInput = "",
                    answered = false,
                    wasCorrect = false,
                )
            }
        }
    }

    fun restart() = start()

    private fun record(correct: Boolean) {
        viewModelScope.launch {
            runCatching { container.studyRepository.recordQuizAnswer(correct) }
        }
    }

    private fun buildQuestions(pool: List<Word>): List<QuizQuestion> {
        val words = pool.filter { it.meaning.isNotBlank() && it.headword.isNotBlank() }
        if (words.size < 4) return emptyList()
        val types = listOf(
            QuizType.WORD_TO_MEANING,
            QuizType.MEANING_TO_WORD,
            QuizType.SPELLING,
            QuizType.LISTENING,
        )
        val chosen = words.shuffled().take(minOf(MAX_QUESTIONS, words.size))
        return chosen.mapIndexedNotNull { index, word ->
            when (val type = types[index % types.size]) {
                QuizType.WORD_TO_MEANING -> choiceQuestion(type, word, words, prompt = word.headword, optionOf = { it.meaning })
                QuizType.MEANING_TO_WORD -> choiceQuestion(type, word, words, prompt = word.meaning, optionOf = { it.headword })
                QuizType.LISTENING -> choiceQuestion(type, word, words, prompt = "听发音，选择正确释义", optionOf = { it.meaning })
                QuizType.SPELLING -> QuizQuestion(
                    type = type,
                    word = word,
                    prompt = word.meaning,
                    options = emptyList(),
                    correctIndex = -1,
                    answerText = word.headword,
                )
            }
        }
    }

    private fun choiceQuestion(
        type: QuizType,
        word: Word,
        words: List<Word>,
        prompt: String,
        optionOf: (Word) -> String,
    ): QuizQuestion? {
        val answer = optionOf(word)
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
            options = options,
            correctIndex = options.indexOf(answer),
            answerText = answer,
        )
    }

    companion object {
        const val MAX_QUESTIONS = 10
    }
}
