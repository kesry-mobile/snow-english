package com.kesry.snowenglish.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.domain.model.PriorityFeed
import com.kesry.snowenglish.domain.model.PrioritySentence
import com.kesry.snowenglish.domain.srs.CardState
import com.kesry.snowenglish.domain.stats.GoalCalculator
import com.kesry.snowenglish.util.DateUtils
import com.kesry.snowenglish.util.DateUtils.reEmitAtMidnight
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.format.DateTimeFormatter
import java.util.Locale

/** 首页：今日新学/复习、目标进度、连续打卡、高频句子（v0.3.0）、待学数量与快捷入口。 */
class HomeViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val nickname: String = "",
        val dateLabel: String = "",
        val dailyGoal: Int = 20,
        val today: DailyStats = DailyStats.empty(""),
        val dueCount: Int = 0,
        val availableNew: Int = 0,
        val newToLearn: Int = 0,
        val totalWords: Int = 0,
        val streak: Int = 0,
        val pendingCount: Int = 0,
        val syncing: Boolean = false,
        /** v0.3.0：GET /priority 的 sentences 前 3 条（首页“高频句子”卡片）。 */
        val prioritySentences: List<PrioritySentence> = emptyList(),
        /** v0.3.0：优先词数量（用于判断是否还有可学的优先词）。 */
        val priorityWordCount: Int = 0,
    )

    private data class Snapshot(
        val nickname: String,
        val dateLabel: String,
        val dailyGoal: Int,
        val today: DailyStats,
        val dueCount: Int,
        val availableNew: Int,
        val newToLearn: Int,
        val totalWords: Int,
        val pendingCount: Int,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        _uiState.update { it.copy(dateLabel = formatDateLabel(System.currentTimeMillis())) }
        // 先展示上次缓存的优先推送结果（离线可用），进入首页后 refresh() 再拉取最新
        viewModelScope.launch {
            val cached = runCatching { container.priorityRepository.cached() }.getOrNull()
            if (cached != null) {
                _uiState.update {
                    it.copy(
                        prioritySentences = cached.sentences.take(MAX_HIGH_FREQ_SENTENCES),
                        priorityWordCount = cached.words.size,
                    )
                }
            }
        }
        viewModelScope.launch {
            combine(
                container.prefs.prefs,
                // v0.9.1：跨过本地午夜后重新发射，“今天”的进度不会停留在昨天
                container.studyRepository.observeDailyStats().reEmitAtMidnight(),
                container.studyRepository.observeProgress(),
                container.studyRepository.observeWords(),
                container.studyRepository.observePendingCount(),
            ) { prefs, stats, progress, words, pending ->
                // “今天”在每次发射时重新计算（数据变化或跨过午夜），而不是在 init 里固定
                val now = System.currentTimeMillis()
                val todayDate = DateUtils.todayLocal(now)
                val today = stats.firstOrNull { it.date == todayDate } ?: DailyStats.empty(todayDate)
                val due = progress.count {
                    it.state != CardState.NEW && it.dueAt <= now && it.snoozedUntil <= now
                }
                val progressById = progress.associateBy { it.wordId }
                val currentPack = prefs.currentPack
                val availableNew = words.count { word ->
                    val row = progressById[word.id]
                    if (row != null) {
                        row.state == CardState.NEW
                    } else {
                        currentPack.isBlank() || word.packCode == currentPack
                    }
                }
                Snapshot(
                    nickname = prefs.nickname,
                    dateLabel = formatDateLabel(now),
                    dailyGoal = prefs.dailyGoal,
                    today = today,
                    dueCount = due,
                    availableNew = availableNew,
                    newToLearn = GoalCalculator.newToLearn(availableNew, today.learned, prefs.dailyGoal),
                    totalWords = words.size,
                    pendingCount = pending,
                )
            }.collect { snapshot ->
                _uiState.update {
                    it.copy(
                        loading = false,
                        nickname = snapshot.nickname,
                        dateLabel = snapshot.dateLabel,
                        dailyGoal = snapshot.dailyGoal,
                        today = snapshot.today,
                        dueCount = snapshot.dueCount,
                        availableNew = snapshot.availableNew,
                        newToLearn = snapshot.newToLearn,
                        totalWords = snapshot.totalWords,
                        pendingCount = snapshot.pendingCount,
                    )
                }
            }
        }
        viewModelScope.launch {
            container.statsRepository.observeDashboard().collect { dashboard ->
                _uiState.update { it.copy(streak = dashboard.streak) }
            }
        }
    }

    /** 进入首页时后台同步一次（离线时静默失败，不打断学习）。 */
    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.syncing) return@launch
            _uiState.update { it.copy(syncing = true) }
            runCatching { container.syncManager.sync() }
            // v0.3.0：拉取优先推送（网络优先，失败回退缓存），用于“高频句子”卡片与主按钮状态
            val feed = runCatching { container.priorityRepository.load() }.getOrDefault(PriorityFeed.EMPTY)
            _uiState.update {
                it.copy(
                    syncing = false,
                    loading = false,
                    prioritySentences = feed.sentences.take(MAX_HIGH_FREQ_SENTENCES),
                    priorityWordCount = feed.words.size,
                )
            }
        }
    }

    companion object {
        /** 首页“高频句子”最多展示条数。 */
        const val MAX_HIGH_FREQ_SENTENCES = 3

        private val DATE_LABEL_FORMATTER: DateTimeFormatter = DateTimeFormatter.ofPattern("M月d日 EEEE", Locale.CHINA)

        /** 顶部日期（如“12月22日 星期二”），按给定时钟所在的本地日期计算。 */
        private fun formatDateLabel(now: Long): String = DateUtils.localDateOf(now).format(DATE_LABEL_FORMATTER)
    }
}
