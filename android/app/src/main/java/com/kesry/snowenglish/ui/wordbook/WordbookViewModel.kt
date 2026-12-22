package com.kesry.snowenglish.ui.wordbook

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 单词本（A-08）：展示服务端同步来的单词（来源、上下文），按状态过滤；
 * 可标记已掌握或加入学习（写入 word_progress 为 new）。
 */
class WordbookViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val items: List<WordbookItem> = emptyList(),
        val filter: String = FILTER_ALL,
        val refreshing: Boolean = false,
        val busyId: Long? = null,
        val message: String? = null,
        val error: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    private val filter = MutableStateFlow(FILTER_ALL)

    init {
        viewModelScope.launch {
            combine(
                container.wordbookRepository.observeAll(),
                filter,
            ) { items, selected ->
                if (selected == FILTER_ALL) items else items.filter { it.status == selected }
            }.collect { visible ->
                _uiState.update { it.copy(items = visible, loading = false) }
            }
        }
        refresh()
    }

    fun setFilter(value: String) {
        filter.value = value
        _uiState.update { it.copy(filter = value) }
    }

    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.refreshing) return@launch
            _uiState.update { it.copy(refreshing = true, error = null) }
            // 走完整同步：先上传本地待同步的单词本状态变更，再拉取服务端单词本，避免本地乐观更新被旧数据覆盖
            val result = container.syncManager.sync()
            _uiState.update { state ->
                when (result) {
                    is AppResult.Success -> state.copy(refreshing = false, error = null)
                    is AppResult.Failure -> state.copy(
                        refreshing = false,
                        error = if (state.items.isEmpty()) result.message else null,
                    )
                }
            }
        }
    }

    fun markMastered(item: WordbookItem) {
        if (_uiState.value.busyId != null) return
        viewModelScope.launch {
            _uiState.update { it.copy(busyId = item.id, message = null, error = null) }
            when (val result = container.wordbookRepository.setStatus(item.id, STATUS_MASTERED)) {
                is AppResult.Success -> _uiState.update {
                    it.copy(busyId = null, message = "已标记为掌握：${item.word}")
                }
                is AppResult.Failure -> _uiState.update {
                    it.copy(busyId = null, error = result.message)
                }
            }
        }
    }

    fun addToLearning(item: WordbookItem) {
        if (_uiState.value.busyId != null) return
        viewModelScope.launch {
            _uiState.update { it.copy(busyId = item.id, message = null, error = null) }
            val added = runCatching {
                container.studyRepository.addWordbookItemToLearning(item)
            }.isSuccess
            if (!added) {
                _uiState.update { it.copy(busyId = null, error = "加入学习失败，请重试") }
                return@launch
            }
            when (val result = container.wordbookRepository.setStatus(item.id, STATUS_LEARNING)) {
                is AppResult.Success -> _uiState.update {
                    it.copy(busyId = null, message = "已加入学习队列：${item.word}")
                }
                is AppResult.Failure -> _uiState.update {
                    it.copy(busyId = null, error = result.message)
                }
            }
        }
    }

    fun clearNotice() = _uiState.update { it.copy(message = null, error = null) }

    companion object {
        const val FILTER_ALL = "all"
        const val FILTER_NEW = "new"
        const val FILTER_LEARNING = "learning"
        const val FILTER_MASTERED = "mastered"
        const val STATUS_LEARNING = "learning"
        const val STATUS_MASTERED = "mastered"
    }
}
