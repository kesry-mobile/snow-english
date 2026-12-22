package com.kesry.snowenglish.ui.study

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.data.repo.ExampleMerge
import com.kesry.snowenglish.data.repo.SessionMode
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.PriorityFeed
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.srs.Rating
import com.kesry.snowenglish.domain.study.SpellingPolicy
import com.kesry.snowenglish.domain.study.StudyNavigator
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 默写通过后要执行的动作（v0.4.0）。 */
enum class SpellingAction { REMEMBER, NEXT }

/** 默写弹窗状态：当前词、待执行动作、是否拼错。 */
data class SpellingPrompt(
    val word: Word,
    val action: SpellingAction,
    val wrong: Boolean = false,
)

/**
 * 学习/复习会话：
 * - 队列（v0.3.0）：到期复习词 → 优先词（GET /priority 重复次数高）→ 新词（受每日目标限制）；
 * - 自评 忘记/模糊/记得 → SrsScheduler；忘记的词本轮末尾重学（每个词最多 2 次）；
 * - 每个词首次自评计入 learned/reviewed，每次自评计入正确/错误；
 * - 会话结束写入当日时长并生成打卡待同步项。
 * - “已记住”：30 天内不再推送（progress/单词本写 snooze + pending），并从本轮移除该词；
 * - “更多例句”：卡片出现时先展示本地缓存，再向 GET /examples 拉取（最多 3 条）并刷新缓存；
 *   离线/失败时保留缓存内容。
 * - v0.4.0 导航：“上一个”回到上一张（当前未完成卡放回队首），“下一个”跳过当前并前进；
 *   跳过不计 learned/reviewed/correct/wrong；回看已评价词禁用评分/已记住，重学词再次出现可评分。
 * - v0.4.0 默写：当前词本轮未拼写过时，点“已记住”或“下一个”先弹出默写对话框，
 *   拼写正确（忽略大小写）后记录 spelledIds 并执行原动作；错误重试；取消不动作。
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
        val remembering: Boolean = false,
        /** 一次性提示（例如“已记住，30 天内不再推送”），由界面以 Snackbar 展示后清空。 */
        val message: String? = null,
        /** v0.4.0：是否有上一张可返回（控制“上一个”按钮禁用）。 */
        val canGoPrevious: Boolean = false,
        /** v0.4.0：当前词本轮已评价/已记住（回看时禁用评分与已记住，避免重复提交/重复计数）。 */
        val currentRated: Boolean = false,
        /** v0.4.0：非空时显示默写对话框。 */
        val spelling: SpellingPrompt? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    private val navigator = StudyNavigator<Word> { it.id }
    private val relearnCounts = mutableMapOf<Long, Int>()
    private val seenWords = mutableSetOf<Long>()
    private val spelledIds = mutableSetOf<Long>()
    private var sessionStart = 0L
    private var started = false
    private var examplesJob: Job? = null

    fun start(mode: SessionMode) {
        if (started) return
        started = true
        _uiState.update { it.copy(mode = mode) }
        viewModelScope.launch {
            // v0.3.0：自动模式先取优先词（网络优先、失败回退缓存），再生成 到期复习 → 优先词 → 新词 队列
            val priorityWords = if (mode == SessionMode.AUTO) {
                runCatching { container.priorityRepository.load() }
                    .getOrDefault(PriorityFeed.EMPTY)
                    .words
            } else {
                emptyList()
            }
            val words = runCatching { container.studyRepository.buildSession(mode, priorityWords) }
                .getOrElse { emptyList() }
            relearnCounts.clear()
            seenWords.clear()
            spelledIds.clear()
            val first = navigator.reset(words)
            sessionStart = System.currentTimeMillis()
            _uiState.update {
                it.copy(
                    loading = false,
                    mode = mode,
                    total = words.size,
                    done = navigator.handledCount,
                    learned = 0,
                    reviewed = 0,
                    correct = 0,
                    wrong = 0,
                    current = first,
                    showAnswer = false,
                    finished = first == null,
                    empty = first == null,
                    durationSec = 0,
                    saving = false,
                    error = null,
                    examples = emptyList(),
                    examplesLoading = false,
                    remembering = false,
                    message = null,
                    canGoPrevious = navigator.canGoPrevious,
                    currentRated = false,
                    spelling = null,
                )
            }
            if (first != null) {
                loadExamples(first)
            }
        }
    }

    fun reveal() {
        val state = _uiState.value
        if (state.current != null && !state.showAnswer && !state.finished && state.spelling == null) {
            _uiState.update { it.copy(showAnswer = true) }
        }
    }

    fun rate(rating: Rating) {
        val state = _uiState.value
        val word = state.current ?: return
        if (!state.showAnswer || state.saving || state.remembering || state.spelling != null) return
        if (state.currentRated) {
            // 已评价词回看：禁止重复提交与重复计数
            _uiState.update { it.copy(message = ALREADY_RATED_MESSAGE) }
            return
        }
        _uiState.update { it.copy(saving = true, error = null, message = null) }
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
            val count = relearnCounts[word.id] ?: 0
            val requeued = rating == Rating.AGAIN && count < MAX_RELEARN
            navigator.markCompleted(word)
            if (requeued) {
                relearnCounts[word.id] = count + 1
                navigator.enqueueLast(word)
            } else {
                navigator.markHandled(word)
            }
            val next = navigator.next()
            val learned = state.learned + if (firstExposure && outcome.wasNew) 1 else 0
            val reviewed = state.reviewed + if (firstExposure && !outcome.wasNew) 1 else 0
            val correct = state.correct + if (outcome.correct) 1 else 0
            val wrong = state.wrong + if (outcome.correct) 0 else 1

            if (next == null) {
                _uiState.update {
                    it.copy(
                        saving = false,
                        showAnswer = false,
                        learned = learned,
                        reviewed = reviewed,
                        correct = correct,
                        wrong = wrong,
                        done = navigator.handledCount,
                        canGoPrevious = navigator.canGoPrevious,
                        currentRated = false,
                    )
                }
                endSession(now)
            } else {
                val changed = next.id != word.id
                _uiState.update {
                    it.copy(
                        saving = false,
                        showAnswer = false,
                        current = next,
                        learned = learned,
                        reviewed = reviewed,
                        correct = correct,
                        wrong = wrong,
                        done = navigator.handledCount,
                        canGoPrevious = navigator.canGoPrevious,
                        currentRated = navigator.currentCompleted,
                        examples = if (changed) emptyList() else it.examples,
                        examplesLoading = if (changed) true else it.examplesLoading,
                    )
                }
                // 换到新词才重新拉取例句；同一个词本轮重学（忘记后再次出现）沿用已加载的例句
                if (changed) {
                    loadExamples(next)
                }
            }
        }
    }

    /**
     * “已记住”（v0.4.0）：点击先检查默写——当前词本轮未拼写过时先弹默写对话框；
     * 已拼写（或默写通过）后保持原语义：30 天内不再推送。
     * 写入本地进度/单词本与待同步队列后，从当前会话移除该词并跳到下一张；
     * 不改变本轮 learned/reviewed/correct/wrong 统计。提示“已记住，30 天内不再推送”。
     */
    fun requestRemember() {
        val state = _uiState.value
        val word = state.current ?: return
        if (state.saving || state.remembering || state.spelling != null) return
        if (state.currentRated) {
            _uiState.update { it.copy(message = ALREADY_RATED_MESSAGE) }
            return
        }
        when (val decision = SpellingPolicy.decide(SpellingPolicy.Action.REMEMBER, word.id, spelledIds)) {
            is SpellingPolicy.Decision.Proceed -> performRemember(word)
            is SpellingPolicy.Decision.NeedsSpelling ->
                _uiState.update { it.copy(spelling = SpellingPrompt(word, SpellingAction.REMEMBER)) }
        }
    }

    private fun performRemember(word: Word) {
        val state = _uiState.value
        if (state.current?.id != word.id || state.saving || state.remembering) return
        if (state.currentRated) {
            _uiState.update { it.copy(message = ALREADY_RATED_MESSAGE) }
            return
        }
        _uiState.update { it.copy(remembering = true, error = null, message = null, spelling = null) }
        viewModelScope.launch {
            val now = System.currentTimeMillis()
            val outcome = runCatching { container.studyRepository.markRemembered(word, now) }.getOrNull()
            if (outcome == null) {
                _uiState.update { it.copy(remembering = false, error = "保存“已记住”失败，请重试") }
                return@launch
            }
            examplesJob?.cancel()
            // 移除该词在本轮队列中的所有待学项（含“忘记”后重学排队的项）与重复历史项
            val wasHandled = navigator.isHandled(word)
            navigator.removeQueued(word)
            navigator.markCompleted(word)
            val next = navigator.next()
            // 未处理过的词被移除时缩减总进度；已跳过（已计入 done）的词不再重复调整，避免 done > total
            val total = if (wasHandled) {
                _uiState.value.total
            } else {
                (_uiState.value.total - 1).coerceAtLeast(navigator.handledCount)
            }
            if (next == null) {
                _uiState.update {
                    it.copy(
                        remembering = false,
                        showAnswer = false,
                        total = total,
                        done = navigator.handledCount,
                        canGoPrevious = navigator.canGoPrevious,
                        currentRated = false,
                        message = REMEMBER_MESSAGE,
                    )
                }
                endSession(now)
            } else {
                _uiState.update {
                    it.copy(
                        remembering = false,
                        showAnswer = false,
                        current = next,
                        total = total,
                        done = navigator.handledCount,
                        examples = emptyList(),
                        examplesLoading = true,
                        canGoPrevious = navigator.canGoPrevious,
                        currentRated = navigator.currentCompleted,
                        message = REMEMBER_MESSAGE,
                    )
                }
                loadExamples(next)
            }
        }
    }

    /**
     * “上一个”（v0.4.0）：回到上一张卡片；当前未完成卡放回队首。
     * 若回到的是已评价词，界面禁用评分/已记住；无历史时不做任何事。
     */
    fun previous() {
        val state = _uiState.value
        if (state.saving || state.remembering || state.spelling != null || state.finished) return
        val beforeId = state.current?.id
        val target = navigator.previous() ?: return
        val changed = target.id != beforeId
        _uiState.update {
            it.copy(
                current = target,
                // 回看已评价词时直接展示释义（评分/已记住禁用）
                showAnswer = navigator.currentCompleted,
                done = navigator.handledCount,
                canGoPrevious = navigator.canGoPrevious,
                currentRated = navigator.currentCompleted,
                error = null,
                examples = if (changed) emptyList() else it.examples,
                examplesLoading = if (changed) true else it.examplesLoading,
            )
        }
        if (changed) {
            loadExamples(target)
        }
    }

    /**
     * “下一个”（v0.4.0）：点击先检查默写——当前词本轮未拼写过时先弹默写对话框；
     * 通过后跳过当前并前进（不把当前放回队列），队列空则结束会话并保存时长。
     * 跳过不计 learned/reviewed/correct/wrong；已评价词回看时再次“下一个”不重复计数。
     */
    fun requestNext() {
        val state = _uiState.value
        val word = state.current ?: return
        if (state.saving || state.remembering || state.spelling != null || state.finished) return
        when (val decision = SpellingPolicy.decide(SpellingPolicy.Action.NEXT, word.id, spelledIds)) {
            is SpellingPolicy.Decision.Proceed -> skipCurrent(word)
            is SpellingPolicy.Decision.NeedsSpelling ->
                _uiState.update { it.copy(spelling = SpellingPrompt(word, SpellingAction.NEXT)) }
        }
    }

    /** 跳过当前卡片并前进；不记 learned/reviewed/correct/wrong。 */
    private fun skipCurrent(word: Word) {
        val state = _uiState.value
        if (state.current?.id != word.id) return
        if (state.saving || state.remembering) return
        // 跳过视为已处理（计入进度），但不动学习统计；已评价词回看时已处理过，不重复计数
        if (!navigator.currentCompleted) {
            navigator.markHandled(word)
        }
        val next = navigator.next()
        if (next == null) {
            _uiState.update {
                it.copy(
                    done = navigator.handledCount,
                    canGoPrevious = navigator.canGoPrevious,
                    currentRated = false,
                    showAnswer = false,
                    error = null,
                )
            }
            endSession(System.currentTimeMillis())
        } else {
            val changed = next.id != word.id
            _uiState.update {
                it.copy(
                    current = next,
                    showAnswer = false,
                    done = navigator.handledCount,
                    canGoPrevious = navigator.canGoPrevious,
                    currentRated = navigator.currentCompleted,
                    error = null,
                    examples = if (changed) emptyList() else it.examples,
                    examplesLoading = if (changed) true else it.examplesLoading,
                )
            }
            if (changed) {
                loadExamples(next)
            }
        }
    }

    /** 默写提交：正确则记录 spelledIds 并执行原动作；错误则保留弹窗并提示重试。 */
    fun submitSpelling(input: String) {
        val state = _uiState.value
        val prompt = state.spelling ?: return
        if (state.saving || state.remembering) return
        if (!SpellingPolicy.isCorrect(input, prompt.word.headword)) {
            _uiState.update { it.copy(spelling = prompt.copy(wrong = true)) }
            return
        }
        spelledIds.add(prompt.word.id)
        _uiState.update { it.copy(spelling = null) }
        val current = _uiState.value.current
        if (current == null || current.id != prompt.word.id) return
        when (prompt.action) {
            SpellingAction.REMEMBER -> performRemember(prompt.word)
            SpellingAction.NEXT -> skipCurrent(prompt.word)
        }
    }

    /** 取消默写：关闭弹窗，不执行任何动作。 */
    fun cancelSpelling() {
        _uiState.update { it.copy(spelling = null) }
    }

    /** 结束会话：计算时长、写当日统计（finishSession）并更新结果页状态。 */
    private fun endSession(now: Long) {
        examplesJob?.cancel()
        val duration = ((now - sessionStart) / 1000L).toInt().coerceAtLeast(0)
        _uiState.update {
            it.copy(
                saving = false,
                remembering = false,
                showAnswer = false,
                current = null,
                finished = true,
                durationSec = duration,
                examples = emptyList(),
                examplesLoading = false,
                currentRated = false,
                canGoPrevious = navigator.canGoPrevious,
                spelling = null,
                done = navigator.handledCount,
            )
        }
        viewModelScope.launch {
            runCatching { container.studyRepository.finishSession(duration) }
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
        examplesJob?.cancel()
        _uiState.value = UiState(mode = mode)
        start(mode)
    }

    fun clearMessage() {
        _uiState.update { it.copy(message = null) }
    }

    companion object {
        const val MAX_RELEARN = 2
        const val REMEMBER_MESSAGE = "已记住，30 天内不再推送"
        const val ALREADY_RATED_MESSAGE = "该词本轮已评价或已记住，可点击“上一个/下一个”浏览"
    }
}
