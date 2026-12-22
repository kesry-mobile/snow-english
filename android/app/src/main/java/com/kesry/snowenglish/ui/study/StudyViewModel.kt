package com.kesry.snowenglish.ui.study

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.data.repo.ExampleMerge
import com.kesry.snowenglish.data.repo.SessionMode
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.srs.Rating
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 学习/复习会话：
 * - 队列：到期复习词优先，其次新词（受每日目标限制）；
 * - 自评 忘记/模糊/记得 → SrsScheduler；忘记的词本轮末尾重学（每个词最多 2 次）；
 * - 每个词首次自评计入 learned/reviewed，每次自评计入正确/错误；
 * - 会话结束写入当日时长并生成打卡待同步项。
 * - “更多例句”：卡片出现时先展示本地缓存，再向 GET /examples 拉取（最多 3 条）并刷新缓存；
 *   离线/失败时保留缓存内容。
 */
class StudyViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val mode: SessionMode = SessionMode.AUTO,
        val current: Word? = null,
        val showAnswer: Boolean = false,
        val total: Int = 0,
        val done: Int = 0,
        val learned: Int = 0,
        val reviewed: Int = 0,
        val correct: Int = 0,
        val wrong: Int = 0,
        val finished: Boolean = false,
        val empty: Boolean = false,
        val durationSec: Int = 0,
        val saving: Boolean = false,
        val error: String? = null,
        val examples: List<SentenceExample> = emptyList(),
        val examplesLoading: Boolean = false,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    private val queue = ArrayDeque<Word>()
    private val relearnCounts = mutableMapOf<Long, Int>()
    private val seenWords = mutableSetOf<Long>()
    private var sessionStart = 0L
    private var started = false
    private var examplesJob: Job? = null

    fun start(mode: SessionMode) {
        if (started) return
        started = true
        _uiState.update { it.copy(mode = mode) }
        viewModelScope.launch {
            val words = runCatching { container.studyRepository.buildSession(mode) }.getOrElse { emptyList() }
            queue.clear()
            queue.addAll(words)
            relearnCounts.clear()
            seenWords.clear()
            sessionStart = System.currentTimeMillis()
            val first = queue.removeFirstOrNull()
            _uiState.update {
                it.copy(
                    loading = false,
                    mode = mode,
                    total = words.size,
                    done = 0,
                    learned = 0,
                    reviewed = 0,
                    correct = 0,
                    wrong = 0,
                    current = first,
                    showAnswer = false,
                    finished = first == null,
                    empty = first == null,
                    durationSec = 0,
                    error = null,
                    examples = emptyList(),
                    examplesLoading = false,
                )
            }
            if (first != null) {
                loadExamples(first)
            }
        }
    }

    fun reveal() {
        val state = _uiState.value
        if (state.current != null && !state.showAnswer) {
            _uiState.update { it.copy(showAnswer = true) }
        }
    }

    fun rate(rating: Rating) {
        val state = _uiState.value
        val word = state.current ?: return
        if (!state.showAnswer || state.saving) return
        _uiState.update { it.copy(saving = true, error = null) }
        viewModelScope.launch {
            val now = System.currentTimeMillis()
            val firstExposure = seenWords.add(word.id)
            val outcome = runCatching {
                container.studyRepository.applyReview(word, rating, now, firstExposure)
            }.getOrNull()
            if (outcome == null) {
                seenWords.remove(word.id)
                _uiState.update { it.copy(saving = false, error = "保存学习记录失败，请重试") }
                return@launch
            }
            // 忘记的词本轮末尾重学，每个词最多重学 MAX_RELEARN 次
            var requeued = false
            if (rating == Rating.AGAIN) {
                val count = relearnCounts[word.id] ?: 0
                if (count < MAX_RELEARN) {
                    relearnCounts[word.id] = count + 1
                    queue.addLast(word)
                    requeued = true
                }
            }
            val next = queue.removeFirstOrNull()
            val done = state.done + if (requeued) 0 else 1
            val learned = state.learned + if (firstExposure && outcome.wasNew) 1 else 0
            val reviewed = state.reviewed + if (firstExposure && !outcome.wasNew) 1 else 0
            val correct = state.correct + if (outcome.correct) 1 else 0
            val wrong = state.wrong + if (outcome.correct) 0 else 1

            if (next == null) {
                examplesJob?.cancel()
                val duration = ((now - sessionStart) / 1000L).toInt().coerceAtLeast(0)
                runCatching { container.studyRepository.finishSession(duration) }
                _uiState.update {
                    it.copy(
                        saving = false,
                        showAnswer = false,
                        current = null,
                        finished = true,
                        done = done,
                        learned = learned,
                        reviewed = reviewed,
                        correct = correct,
                        wrong = wrong,
                        durationSec = duration,
                        examples = emptyList(),
                        examplesLoading = false,
                    )
                }
            } else {
                _uiState.update {
                    it.copy(
                        saving = false,
                        showAnswer = false,
                        current = next,
                        done = done,
                        learned = learned,
                        reviewed = reviewed,
                        correct = correct,
                        wrong = wrong,
                    )
                }
                // 换到新词才重新拉取例句；同一个词本轮重学（忘记后再次出现）沿用已加载的例句
                if (next.id != word.id) {
                    loadExamples(next)
                }
            }
        }
    }

    /**
     * 加载“更多例句”：先展示本地缓存（离线可用），再请求网络刷新（成功写缓存）。
     * 结果只在当前词未变化时写回界面，避免快速切换时旧请求覆盖新词。
     */
    private fun loadExamples(word: Word) {
        examplesJob?.cancel()
        _uiState.update { it.copy(examples = emptyList(), examplesLoading = true) }
        examplesJob = viewModelScope.launch {
            val cached = runCatching {
                container.exampleRepository.cachedExamples(word.headword, ExampleMerge.MAX_EXAMPLES)
            }.getOrDefault(emptyList())
            if (cached.isNotEmpty() && _uiState.value.current?.id == word.id) {
                _uiState.update { it.copy(examples = cached) }
            }
            val result = runCatching {
                container.exampleRepository.loadExamples(word.headword, ExampleMerge.MAX_EXAMPLES)
            }.getOrNull()
            if (_uiState.value.current?.id == word.id) {
                _uiState.update {
                    it.copy(
                        examples = (result?.examples ?: cached).take(ExampleMerge.MAX_EXAMPLES),
                        examplesLoading = false,
                    )
                }
            }
        }
    }

    fun restart() {
        val mode = _uiState.value.mode
        started = false
        _uiState.value = UiState(mode = mode)
        start(mode)
    }

    companion object {
        const val MAX_RELEARN = 2
    }
}
