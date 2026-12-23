package com.kesry.snowenglish.ui.quiz

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.quiz.QuizBuilder
import com.kesry.snowenglish.domain.quiz.QuizMode
import com.kesry.snowenglish.domain.quiz.QuizPolicy
import com.kesry.snowenglish.domain.quiz.QuizQuestion
import com.kesry.snowenglish.domain.quiz.QuizType
import com.kesry.snowenglish.domain.quiz.QuizWrong
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 做题（A-06）：选择、默写、填写（例句填空）、听力，以及三种混合。
 * 题目优先从已学词抽取（不足时回退词库全部单词），每套最多 10 题，答错计入当日统计。
 */
class QuizViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = false,
        val mode: QuizMode? = null,
        val questions: List<QuizQuestion> = emptyList(),
        val index: Int = 0,
        val selectedOption: Int? = null,
        val input: String = "",
        val answered: Boolean = false,
        val wasCorrect: Boolean = false,
        val correctCount: Int = 0,
        val wrongAnswers: List<QuizWrong> = emptyList(),
        val finished: Boolean = false,
        val empty: Boolean = false,
        val notice: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    fun start(mode: QuizMode) {
        _uiState.value = UiState(loading = true, mode = mode)
        viewModelScope.launch {
            val pool = runCatching {
                val learned = container.studyRepository.learnedWords(200)
                if (learned.count { it.meaning.isNotBlank() } >= 4) learned else container.studyRepository.allWords()
            }.getOrElse { emptyList() }
            // 只从候选词里取例句，避免对全词库做查询；选择题干扰项仍从候选池中取。
            val candidates = pool.shuffled().take(CANDIDATE_LIMIT)
            val examples = runCatching {
                candidates.associate { word ->
                    word.id to container.exampleRepository
                        .cachedExamples(word.headword, EXAMPLE_LIMIT)
                        .map { it.text }
                }
            }.getOrElse { emptyMap() }
            val result = QuizBuilder.build(
                mode = mode,
                pool = candidates,
                examples = examples,
                max = MAX_QUESTIONS,
            )
            _uiState.update {
                it.copy(
                    loading = false,
                    questions = result.questions,
                    empty = result.questions.isEmpty(),
                    notice = if (result.fillBlankFallback) "暂无合适例句，填空题已改为默写" else null,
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
                wrongAnswers = it.wrongAnswers + if (!correct) listOf(wrongOf(question)) else emptyList(),
            )
        }
        record(correct)
    }

    fun onInputChange(value: String) {
        if (_uiState.value.answered) return
        _uiState.update { it.copy(input = value) }
    }

    fun submitInput() {
        val state = _uiState.value
        val question = state.questions.getOrNull(state.index) ?: return
        if (state.answered || state.input.isBlank()) return
        val correct = QuizPolicy.isCorrect(state.input, question.answerText)
        _uiState.update {
            it.copy(
                answered = true,
                wasCorrect = correct,
                correctCount = it.correctCount + if (correct) 1 else 0,
                wrongAnswers = it.wrongAnswers + if (!correct) listOf(wrongOf(question)) else emptyList(),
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
                    input = "",
                    answered = false,
                    wasCorrect = false,
                    notice = null,
                )
            }
        }
    }

    fun restart() {
        _uiState.value.mode?.let { start(it) }
    }

    /** 回到题型选择页。 */
    fun chooseMode() {
        _uiState.value = UiState()
    }

    private fun wrongOf(question: QuizQuestion): QuizWrong = when (question.type) {
        QuizType.WORD_TO_MEANING -> QuizWrong(term = question.word.headword, answer = question.answerText)
        QuizType.MEANING_TO_WORD, QuizType.LISTENING, QuizType.SPELLING, QuizType.FILL_BLANK ->
            QuizWrong(term = question.word.meaning, answer = question.answerText)
    }

    private fun record(correct: Boolean) {
        viewModelScope.launch {
            runCatching { container.studyRepository.recordQuizAnswer(correct) }
        }
    }

    companion object {
        const val MAX_QUESTIONS = 10
        private const val CANDIDATE_LIMIT = 20
        private const val EXAMPLE_LIMIT = 3
    }
}
