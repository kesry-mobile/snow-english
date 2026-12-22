package com.kesry.snowenglish.ui.grammar

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.GrammarPoint
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 语法列表：按等级（小学/初中/高中/CET-4）分组，内容来自本地 Room 缓存。 */
class GrammarListViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val groups: List<Pair<String, List<GrammarPoint>>> = emptyList(),
        val refreshing: Boolean = false,
        val error: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            container.contentRepository.observeGrammar().collect { items ->
                val order = listOf("primary", "junior", "senior", "cet4")
                val groups = items
                    .groupBy { it.level.trim().lowercase() }
                    .toList()
                    .sortedBy { (level, _) -> order.indexOf(level).let { if (it < 0) Int.MAX_VALUE else it } }
                    .map { (level, list) -> level to list.sortedBy { it.id } }
                _uiState.update { it.copy(loading = false, groups = groups) }
            }
        }
        refresh()
    }

    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.refreshing) return@launch
            _uiState.update { it.copy(refreshing = true, error = null) }
            val result = container.contentRepository.refreshGrammar()
            _uiState.update { state ->
                when (result) {
                    is AppResult.Success -> state.copy(refreshing = false, error = null)
                    is AppResult.Failure -> state.copy(
                        refreshing = false,
                        error = if (state.groups.isEmpty()) result.message else null,
                    )
                }
            }
        }
    }
}

/** 语法详情：本地有缓存直接渲染；否则联网拉取 /grammar/{id} 并缓存。 */
class GrammarDetailViewModel(
    private val container: AppContainer,
    private val id: Long,
) : ViewModel() {
    data class UiState(
        val loading: Boolean = true,
        val grammar: GrammarPoint? = null,
        val error: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            container.contentRepository.observeGrammarDetail(id).collect { point ->
                if (point != null) {
                    _uiState.update { it.copy(grammar = point, loading = false) }
                }
            }
        }
        load()
    }

    fun load() {
        viewModelScope.launch {
            val cached = _uiState.value.grammar
            if (cached != null && cached.detailLoaded) {
                _uiState.update { it.copy(loading = false, error = null) }
                return@launch
            }
            _uiState.update { it.copy(error = null) }
            when (val result = container.contentRepository.ensureGrammarDetail(id)) {
                is AppResult.Success -> _uiState.update {
                    it.copy(loading = false, grammar = result.data, error = null)
                }
                is AppResult.Failure -> _uiState.update {
                    it.copy(loading = false, error = result.message)
                }
            }
        }
    }
}
