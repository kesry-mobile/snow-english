package com.kesry.snowenglish.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.data.prefs.AppPrefs
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * 应用级状态：登录态（由 DataStore token 驱动）、启动/登录后同步、同步提示。
 */
class AppViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val ready: Boolean = false,
        val loggedIn: Boolean = false,
        val prefs: AppPrefs = AppPrefs(),
        val syncing: Boolean = false,
        val message: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    private var previousLoggedIn: Boolean? = null

    init {
        viewModelScope.launch {
            container.prefs.prefs.collect { value ->
                val wasLoggedIn = previousLoggedIn
                previousLoggedIn = value.loggedIn
                _uiState.update { it.copy(ready = true, loggedIn = value.loggedIn, prefs = value) }
                if (value.loggedIn && wasLoggedIn == false) {
                    // 刚登录成功：刷新用户信息并触发同步（登录后自动拉取清单/内容）
                    onLoggedIn()
                }
            }
        }
        viewModelScope.launch {
            val current = container.prefs.current()
            if (current.loggedIn) {
                // 启动时已登录：校验 token 并同步
                container.authRepository.refreshMe()
                syncNow()
            }
        }
    }

    private fun onLoggedIn() {
        viewModelScope.launch {
            container.authRepository.refreshMe()
            syncNow()
        }
    }

    fun syncNow() {
        viewModelScope.launch {
            if (_uiState.value.syncing) return@launch
            _uiState.update { it.copy(syncing = true) }
            val result = container.syncManager.sync()
            _uiState.update {
                it.copy(
                    syncing = false,
                    message = when (result) {
                        is AppResult.Failure -> if (result.retryable) {
                            "当前无法连接服务器，学习记录已保存在本地，联网后会自动同步"
                        } else {
                            result.message
                        }
                        is AppResult.Success -> null
                    },
                )
            }
        }
    }

    fun clearMessage() {
        _uiState.update { it.copy(message = null) }
    }
}
