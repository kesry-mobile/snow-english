package com.kesry.snowenglish.ui.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.data.repo.MetaKeys
import com.kesry.snowenglish.data.update.UpdateCheckResult
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.util.AppResult
import com.kesry.snowenglish.util.ServerUrl
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** “关于 → 检查更新”的界面状态。 */
sealed interface UpdateUiState {
    data object Idle : UpdateUiState

    data object Checking : UpdateUiState

    data class UpToDate(val currentVersion: String, val latestVersion: String) : UpdateUiState

    data class Available(
        val currentVersion: String,
        val latestVersion: String,
        val downloadUrl: String?,
        val releaseUrl: String,
        val notes: String,
        val publishedAt: String,
    ) : UpdateUiState

    data class Failed(val message: String) : UpdateUiState
}

/** 设置页（A-11）：服务器地址、每日目标、TTS 语速、立即同步、退出登录、关于。 */
class SettingsViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val serverUrl: String = "",
        val username: String = "",
        val displayName: String = "",
        val dailyGoal: Int = 20,
        val ttsRate: Float = 1.0f,
        val pendingCount: Int = 0,
        val lastSyncAt: Long = 0L,
        val serverVersion: String = "",
        val syncing: Boolean = false,
        val message: String? = null,
        val logoutDialog: Boolean = false,
        val updateState: UpdateUiState = UpdateUiState.Idle,
    )

    private data class Snapshot(
        val serverUrl: String,
        val username: String,
        val displayName: String,
        val dailyGoal: Int,
        val ttsRate: Float,
        val pendingCount: Int,
        val lastSyncAt: Long,
        val serverVersion: String,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            combine(
                container.prefs.prefs,
                container.studyRepository.observePendingCount(),
                container.contentRepository.observeMeta(MetaKeys.LAST_SYNC_AT),
                container.contentRepository.observeMeta(MetaKeys.SERVER_VERSION),
            ) { prefs, pending, lastSync, serverVersion ->
                Snapshot(
                    serverUrl = prefs.serverUrl,
                    username = prefs.username,
                    displayName = prefs.nickname,
                    dailyGoal = prefs.dailyGoal,
                    ttsRate = prefs.ttsRate,
                    pendingCount = pending,
                    lastSyncAt = lastSync?.toLongOrNull() ?: 0L,
                    serverVersion = serverVersion.orEmpty(),
                )
            }.collect { snapshot ->
                _uiState.update {
                    it.copy(
                        serverUrl = snapshot.serverUrl,
                        username = snapshot.username,
                        displayName = snapshot.displayName,
                        dailyGoal = snapshot.dailyGoal,
                        ttsRate = snapshot.ttsRate,
                        pendingCount = snapshot.pendingCount,
                        lastSyncAt = snapshot.lastSyncAt,
                        serverVersion = snapshot.serverVersion,
                    )
                }
            }
        }
    }

    fun updateDailyGoal(goal: Int) {
        val clamped = goal.coerceIn(5, 500)
        _uiState.update { it.copy(dailyGoal = clamped) }
        viewModelScope.launch {
            when (val result = container.authRepository.updateDailyGoal(clamped)) {
                is AppResult.Success -> _uiState.update { it.copy(message = "每日目标已更新为 $clamped 词") }
                is AppResult.Failure -> _uiState.update { it.copy(message = result.message) }
            }
        }
    }

    fun updateTtsRate(rate: Float) {
        val clamped = rate.coerceIn(0.5f, 1.5f)
        _uiState.update { it.copy(ttsRate = clamped) }
        viewModelScope.launch { container.prefs.setTtsRate(clamped) }
    }

    fun testTts() {
        container.tts.speak("Hello! Welcome to Snow English. Keep learning every day.")
    }

    /** 检查更新：请求 GitHub Releases，按 semver 与当前版本比较。 */
    fun checkForUpdate() {
        if (_uiState.value.updateState == UpdateUiState.Checking) return
        _uiState.update { it.copy(updateState = UpdateUiState.Checking) }
        viewModelScope.launch {
            val state = when (val result = container.updateChecker.check()) {
                is UpdateCheckResult.UpdateAvailable -> UpdateUiState.Available(
                    currentVersion = result.currentVersion,
                    latestVersion = result.latestVersion,
                    downloadUrl = result.downloadUrl,
                    releaseUrl = result.releaseUrl,
                    notes = result.notes,
                    publishedAt = result.publishedAt,
                )
                is UpdateCheckResult.UpToDate -> UpdateUiState.UpToDate(
                    currentVersion = result.currentVersion,
                    latestVersion = result.latestVersion,
                )
                is UpdateCheckResult.Failure -> UpdateUiState.Failed(result.message)
            }
            _uiState.update { it.copy(updateState = state) }
        }
    }

    /** 供界面提示使用（例如无法打开下载链接）。 */
    fun showMessage(text: String) {
        _uiState.update { it.copy(message = text) }
    }

    fun syncNow() {
        viewModelScope.launch {
            if (_uiState.value.syncing) return@launch
            _uiState.update { it.copy(syncing = true, message = null) }
            when (val result = container.syncManager.sync()) {
                is AppResult.Success -> {
                    val report = result.data
                    val text = if (report.skipped) {
                        "请先登录后再同步"
                    } else {
                        buildString {
                            append("同步完成：上传 ${report.uploadedTotal} 项")
                            if (report.downloadedPacks > 0) append("，更新 ${report.downloadedPacks} 个词库包")
                            if (report.wordbookCount > 0) append("，单词本 ${report.wordbookCount} 条")
                        }
                    }
                    _uiState.update { it.copy(syncing = false, message = text) }
                }
                is AppResult.Failure -> _uiState.update { it.copy(syncing = false, message = result.message) }
            }
        }
    }

    /**
     * 修改服务器地址。地址变化时清除登录态与本地缓存（需重新登录），返回是否已应用。
     */
    fun changeServer(raw: String): Boolean {
        if (!ServerUrl.isValid(raw)) {
            _uiState.update { it.copy(message = "请输入有效的服务器地址，例如 http://192.168.1.10:18080 或 http://[2001:db8::1]:18080") }
            return false
        }
        val normalized = ServerUrl.normalize(raw)
        if (normalized == _uiState.value.serverUrl) {
            _uiState.update { it.copy(message = "服务器地址未变化") }
            return true
        }
        viewModelScope.launch {
            container.prefs.setServerUrl(normalized)
            // 服务器变更后 token 失效，清空登录态与本地缓存，回到登录页
            container.authRepository.logout()
        }
        return true
    }

    fun requestLogout() = _uiState.update { it.copy(logoutDialog = true) }

    fun dismissLogout() = _uiState.update { it.copy(logoutDialog = false) }

    fun confirmLogout() {
        _uiState.update { it.copy(logoutDialog = false) }
        viewModelScope.launch { container.authRepository.logout() }
    }

    fun clearMessage() = _uiState.update { it.copy(message = null) }
}
