package com.kesry.snowenglish.ui.login

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.util.AppResult
import com.kesry.snowenglish.util.ServerUrl
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** 登录/注册 + 服务器地址配置。登录成功后 token 写入 DataStore，AppRoot 自动切换到主界面。 */
class LoginViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val serverUrl: String = "",
        val username: String = "",
        val password: String = "",
        val displayName: String = "",
        val registerMode: Boolean = false,
        val loading: Boolean = false,
        val error: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            val current = container.prefs.current()
            _uiState.update { it.copy(serverUrl = current.serverUrl) }
        }
    }

    fun onServerUrlChange(value: String) = _uiState.update { it.copy(serverUrl = value, error = null) }

    fun onUsernameChange(value: String) = _uiState.update { it.copy(username = value, error = null) }

    fun onPasswordChange(value: String) = _uiState.update { it.copy(password = value, error = null) }

    fun onDisplayNameChange(value: String) = _uiState.update { it.copy(displayName = value, error = null) }

    fun toggleMode() = _uiState.update { it.copy(registerMode = !it.registerMode, error = null) }

    fun submit() {
        val state = _uiState.value
        if (state.loading) return
        if (!ServerUrl.isValid(state.serverUrl)) {
            _uiState.update { it.copy(error = "请输入有效的服务器地址，例如 http://192.168.1.10:18080 或 http://[2001:db8::1]:18080") }
            return
        }
        val username = state.username.trim()
        if (!USERNAME_REGEX.matches(username)) {
            _uiState.update { it.copy(error = "用户名需为 3–32 位字母、数字或下划线") }
            return
        }
        if (state.password.length < 8) {
            _uiState.update { it.copy(error = "密码长度至少 8 位") }
            return
        }
        if (state.password.length > 128) {
            _uiState.update { it.copy(error = "密码长度不能超过 128 位") }
            return
        }
        val server = ServerUrl.normalize(state.serverUrl)
        viewModelScope.launch {
            _uiState.update { it.copy(loading = true, error = null) }
            container.prefs.setServerUrl(server)
            val result = if (state.registerMode) {
                container.authRepository.register(username, state.password, state.displayName)
            } else {
                container.authRepository.login(username, state.password)
            }
            when (result) {
                is AppResult.Success -> _uiState.update { it.copy(loading = false) }
                is AppResult.Failure -> _uiState.update { it.copy(loading = false, error = result.message) }
            }
        }
    }

    companion object {
        private val USERNAME_REGEX = Regex("^[A-Za-z0-9_]{3,32}$")
    }
}
