package com.kesry.snowenglish.ui.stats

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.StatsDashboard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 统计页：连续打卡、最长连续、累计学习、已掌握、今日数据、近 7 天趋势。 */
class StatsViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val dashboard: StatsDashboard = StatsDashboard(),
        val syncing: Boolean = false,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            container.statsRepository.observeDashboard().collect { dashboard ->
                _uiState.update { it.copy(loading = false, dashboard = dashboard) }
            }
        }
    }

    /** 进入统计页时拉取一次服务端统计摘要（离线时静默失败，本地统计照常展示）。 */
    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.syncing) return@launch
            _uiState.update { it.copy(syncing = true) }
            runCatching { container.syncManager.sync() }
            _uiState.update { it.copy(syncing = false) }
        }
    }
}
