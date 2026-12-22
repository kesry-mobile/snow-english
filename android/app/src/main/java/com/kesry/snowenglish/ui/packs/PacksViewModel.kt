package com.kesry.snowenglish.ui.packs

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 词库页：展示内容清单、下载/更新词库包、选择当前学习包。 */
class PacksViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val packs: List<PackInfo> = emptyList(),
        val currentPack: String = "",
        val loading: Boolean = true,
        val refreshing: Boolean = false,
        val downloading: String? = null,
        val message: String? = null,
        val error: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            combine(
                container.contentRepository.observePacks(),
                container.prefs.prefs,
            ) { packs, prefs -> packs to prefs.currentPack }
                .collect { (packs, current) ->
                    _uiState.update { it.copy(packs = packs, currentPack = current, loading = false) }
                }
        }
        refresh()
    }

    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.refreshing) return@launch
            _uiState.update { it.copy(refreshing = true, error = null) }
            val result = container.contentRepository.refreshManifest()
            _uiState.update { state ->
                when (result) {
                    is AppResult.Success -> state.copy(refreshing = false, error = null)
                    is AppResult.Failure -> state.copy(
                        refreshing = false,
                        error = if (state.packs.isEmpty()) {
                            result.message
                        } else {
                            "刷新清单失败：${result.message}（当前显示本地缓存）"
                        },
                    )
                }
            }
            val state = _uiState.value
            if (state.currentPack.isBlank() && state.packs.isNotEmpty()) {
                val first = state.packs.firstOrNull { it.isDownloaded } ?: state.packs.first()
                container.contentRepository.selectPack(first.code)
            }
        }
    }

    fun download(code: String) {
        viewModelScope.launch {
            if (_uiState.value.downloading != null) return@launch
            _uiState.update { it.copy(downloading = code, message = null, error = null) }
            when (val result = container.contentRepository.downloadPack(code)) {
                is AppResult.Success -> {
                    _uiState.update { it.copy(downloading = null, message = "已下载 ${result.data} 个单词，可离线学习") }
                    if (_uiState.value.currentPack.isBlank()) {
                        container.contentRepository.selectPack(code)
                    }
                }
                is AppResult.Failure -> _uiState.update { it.copy(downloading = null, error = result.message) }
            }
        }
    }

    fun select(code: String) {
        viewModelScope.launch {
            container.contentRepository.selectPack(code)
            _uiState.update { it.copy(message = "已设为当前学习包", error = null) }
        }
    }

    fun clearNotice() = _uiState.update { it.copy(message = null, error = null) }
}
