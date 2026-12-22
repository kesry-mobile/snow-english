package com.kesry.snowenglish.ui.settings

import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.BuildConfig
import com.kesry.snowenglish.ui.components.InfoCard
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.containerViewModel
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlin.math.roundToInt

private fun formatLastSync(epochMs: Long): String {
    if (epochMs <= 0L) return "尚未同步"
    val formatter = DateTimeFormatter.ofPattern("M月d日 HH:mm")
    return Instant.ofEpochMilli(epochMs).atZone(ZoneId.systemDefault()).format(formatter)
}

/** 设置页：服务器地址、每日目标、TTS 语速、立即同步、退出登录、关于。 */
@Composable
fun SettingsScreen() {
    val viewModel: SettingsViewModel = containerViewModel { SettingsViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHostState = remember { SnackbarHostState() }

    var showServerDialog by remember { mutableStateOf(false) }
    var serverInput by remember { mutableStateOf(state.serverUrl) }
    var goalValue by remember { mutableFloatStateOf(state.dailyGoal.toFloat()) }
    var rateValue by remember { mutableFloatStateOf(state.ttsRate) }

    LaunchedEffect(state.dailyGoal) { goalValue = state.dailyGoal.toFloat() }
    LaunchedEffect(state.ttsRate) { rateValue = state.ttsRate }

    LaunchedEffect(state.message) {
        val message = state.message
        if (message != null) {
            snackbarHostState.showSnackbar(message)
            viewModel.clearMessage()
        }
    }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = { SnowTopBar(title = "设置") },
        snackbarHost = { SnackbarHost(snackbarHostState) },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 账号与服务器
            InfoCard {
                Text("账号", style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(4.dp))
                Text(
                    text = state.displayName.ifBlank { state.username.ifBlank { "未登录" } } +
                        if (state.username.isNotBlank()) "（@${state.username}）" else "",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(12.dp))
                Text("服务器地址", style = MaterialTheme.typography.titleSmall)
                Spacer(Modifier.height(2.dp))
                Text(
                    text = state.serverUrl,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.primary,
                )
                Spacer(Modifier.height(8.dp))
                OutlinedButton(
                    onClick = {
                        serverInput = state.serverUrl
                        showServerDialog = true
                    },
                ) { Text("修改服务器地址") }
                Text(
                    text = "修改服务器地址会清除本地缓存并需要重新登录。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }

            // 每日目标
            InfoCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "每日目标",
                        style = MaterialTheme.typography.titleMedium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "${goalValue.roundToInt()} 词",
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Slider(
                    value = goalValue,
                    onValueChange = { goalValue = it },
                    onValueChangeFinished = { viewModel.updateDailyGoal(goalValue.roundToInt()) },
                    valueRange = 5f..500f,
                    steps = 98,
                )
                Text(
                    text = "范围 5–500 词；新学数量 = 每日目标 − 今日已新学。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            // TTS 语速
            InfoCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "TTS 语速",
                        style = MaterialTheme.typography.titleMedium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = String.format("%.1fx", rateValue),
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Slider(
                    value = rateValue,
                    onValueChange = { rateValue = it },
                    onValueChangeFinished = { viewModel.updateTtsRate(rateValue) },
                    valueRange = 0.5f..1.5f,
                    steps = 9,
                )
                OutlinedButton(onClick = viewModel::testTts) { Text("试听") }
            }

            // 同步
            InfoCard {
                Text("同步", style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(6.dp))
                Text(
                    text = "待同步 ${state.pendingCount} 项 · 上次同步：${formatLastSync(state.lastSyncAt)}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(10.dp))
                Button(
                    onClick = viewModel::syncNow,
                    enabled = !state.syncing,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (state.syncing) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(Modifier.width(8.dp))
                        Text("同步中…")
                    } else {
                        Text("立即同步")
                    }
                }
                Text(
                    text = "学习记录离线保存在手机本地，联网后自动上传；后台每 6 小时同步一次。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 6.dp),
                )
            }

            // 退出登录
            OutlinedButton(
                onClick = viewModel::requestLogout,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp),
            ) { Text("退出登录") }

            // 关于
            InfoCard {
                Text("关于", style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(6.dp))
                Text(
                    text = "雪英语 v${BuildConfig.VERSION_NAME}（构建 ${BuildConfig.VERSION_CODE}）",
                    style = MaterialTheme.typography.bodyMedium,
                )
                Text(
                    text = "服务端版本：${state.serverVersion.ifBlank { "未知" }}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(6.dp))
                Text(
                    text = "浏览器扩展查词 / 整页翻译 → 服务端沉淀 → 手机按记忆曲线复习。",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(8.dp))
        }
    }

    if (showServerDialog) {
        AlertDialog(
            onDismissRequest = { showServerDialog = false },
            title = { Text("修改服务器地址") },
            text = {
                Column {
                    OutlinedTextField(
                        value = serverInput,
                        onValueChange = { serverInput = it },
                        label = { Text("服务器地址") },
                        supportingText = { Text("例如 http://192.168.1.10:18080 或 http://[2001:db8::1]:18080（自动追加 /api/v1）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = "保存后将清除本地缓存并返回登录页，请使用新服务器上的账号重新登录。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        if (viewModel.changeServer(serverInput)) {
                            showServerDialog = false
                        }
                    },
                ) { Text("保存并重新登录") }
            },
            dismissButton = {
                TextButton(onClick = { showServerDialog = false }) { Text("取消") }
            },
        )
    }

    if (state.logoutDialog) {
        AlertDialog(
            onDismissRequest = viewModel::dismissLogout,
            title = { Text("退出登录") },
            text = {
                Text(
                    if (state.pendingCount > 0) {
                        "当前还有 ${state.pendingCount} 项学习记录未同步，退出登录会清除本地缓存，这些记录将丢失。建议先「立即同步」。仍要退出吗？"
                    } else {
                        "退出后会清除本地缓存的学习数据（词库、进度、单词本），需要重新登录才能继续学习。"
                    },
                )
            },
            confirmButton = {
                TextButton(onClick = viewModel::confirmLogout) { Text("退出登录") }
            },
            dismissButton = {
                TextButton(onClick = viewModel::dismissLogout) { Text("取消") }
            },
        )
    }
}
