package com.kesry.snowenglish.ui.settings

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.BuildConfig
import com.kesry.snowenglish.ui.components.InfoCard
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.util.OnlineVoice
import com.kesry.snowenglish.util.SystemVoiceOption
import com.kesry.snowenglish.util.TtsMode
import com.kesry.snowenglish.util.TtsPolicy
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlin.math.roundToInt

private fun formatLastSync(epochMs: Long): String {
    if (epochMs <= 0L) return "尚未同步"
    val formatter = DateTimeFormatter.ofPattern("M月d日 HH:mm")
    return Instant.ofEpochMilli(epochMs).atZone(ZoneId.systemDefault()).format(formatter)
}

/** 设置页（v0.7.0）：服务器地址、修改密码（v0.9.1）、每日目标、TTS 发声方式/在线音色/系统音色/语速/音调、立即同步、退出登录、关于。 */
@Composable
fun SettingsScreen() {
    val viewModel: SettingsViewModel = containerViewModel { SettingsViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHostState = remember { SnackbarHostState() }
    val context = LocalContext.current

    var showServerDialog by remember { mutableStateOf(false) }
    var serverInput by remember { mutableStateOf(state.serverUrl) }
    var goalValue by remember { mutableFloatStateOf(state.dailyGoal.toFloat()) }
    var rateValue by remember { mutableFloatStateOf(state.ttsRate) }
    var pitchValue by remember { mutableFloatStateOf(state.ttsPitch) }
    var showSystemVoiceDialog by remember { mutableStateOf(false) }
    var showOnlineVoiceDialog by remember { mutableStateOf(false) }
    var onlineVoiceFilter by remember { mutableStateOf(OnlineVoiceFilter.ALL) }

    LaunchedEffect(state.dailyGoal) { goalValue = state.dailyGoal.toFloat() }
    LaunchedEffect(state.ttsRate) { rateValue = state.ttsRate }
    LaunchedEffect(state.ttsPitch) { pitchValue = state.ttsPitch }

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
                // v0.9.1：修改密码（当前密码 + 新密码 + 确认新密码）
                OutlinedButton(onClick = viewModel::requestChangePassword) { Text("修改密码") }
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

            // TTS：发声方式 / 音色 / 语速 / 音调
            InfoCard {
                Text("发音（TTS）", style = MaterialTheme.typography.titleMedium)
                Text(
                    text = "系统 TTS 听感发糊时，可改用免费在线音色。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 2.dp),
                )

                Spacer(Modifier.height(12.dp))
                Text("发声方式", style = MaterialTheme.typography.titleSmall)
                Spacer(Modifier.height(4.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = state.ttsMode == TtsMode.AUTO,
                        onClick = { viewModel.updateTtsMode(TtsMode.AUTO) },
                        label = { Text("自动") },
                    )
                    FilterChip(
                        selected = state.ttsMode == TtsMode.SYSTEM,
                        onClick = { viewModel.updateTtsMode(TtsMode.SYSTEM) },
                        label = { Text("系统") },
                    )
                    FilterChip(
                        selected = state.ttsMode == TtsMode.ONLINE,
                        onClick = { viewModel.updateTtsMode(TtsMode.ONLINE) },
                        label = { Text("在线") },
                    )
                }
                Text(
                    text = when (state.ttsMode) {
                        TtsMode.AUTO -> "在线优先，离线或请求失败时自动回退系统。"
                        TtsMode.SYSTEM -> "只使用手机系统 TTS 引擎。"
                        TtsMode.ONLINE -> "免费在线 TTS，失败自动回退系统。"
                    },
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 2.dp),
                )

                if (state.ttsMode != TtsMode.SYSTEM) {
                    Spacer(Modifier.height(10.dp))
                    Text("在线音色", style = MaterialTheme.typography.titleSmall)
                    Spacer(Modifier.height(4.dp))
                    OutlinedButton(
                        onClick = { showOnlineVoiceDialog = true },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = "选择在线音色（${state.ttsOnlineVoice.label}）",
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    Text(
                        text = "Edge 为微软神经网络语音（男声/女声可选），失败自动回退系统。",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }

                Spacer(Modifier.height(10.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "系统音色",
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(onClick = viewModel::refreshSystemVoices) { Text("刷新") }
                }
                OutlinedButton(
                    onClick = { showSystemVoiceDialog = true },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = "选择系统音色（${systemVoiceSummary(state.ttsSystemVoice, state.ttsSystemVoices)}）",
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Text(
                    text = "自动模式回退或系统模式时使用；默认自动挑选质量最佳的英语音色。",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 2.dp),
                )

                Spacer(Modifier.height(12.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "语速",
                        style = MaterialTheme.typography.titleSmall,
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
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "音调",
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = String.format("%.1f", pitchValue),
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Slider(
                    value = pitchValue,
                    onValueChange = { pitchValue = it },
                    onValueChangeFinished = { viewModel.updateTtsPitch(pitchValue) },
                    valueRange = 0.5f..2.0f,
                    steps = 14,
                )
                Spacer(Modifier.height(4.dp))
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
                Spacer(Modifier.height(12.dp))
                HorizontalDivider()
                Spacer(Modifier.height(12.dp))
                UpdateSection(
                    state = state.updateState,
                    onCheck = viewModel::checkForUpdate,
                    onOpenUrl = { url ->
                        openUrl(context, url) { message -> viewModel.showMessage(message) }
                    },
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

    // v0.9.1：修改密码弹窗（当前密码 / 新密码 / 确认新密码），校验与服务端错误都显示在弹窗内
    if (state.changePasswordDialog) {
        AlertDialog(
            onDismissRequest = viewModel::dismissChangePassword,
            title = { Text("修改密码") },
            text = {
                Column {
                    OutlinedTextField(
                        value = state.currentPassword,
                        onValueChange = viewModel::onCurrentPasswordChange,
                        label = { Text("当前密码") },
                        singleLine = true,
                        enabled = !state.changingPassword,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = state.newPassword,
                        onValueChange = viewModel::onNewPasswordChange,
                        label = { Text("新密码") },
                        supportingText = { Text("8–128 位") },
                        singleLine = true,
                        enabled = !state.changingPassword,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = state.confirmPassword,
                        onValueChange = viewModel::onConfirmPasswordChange,
                        label = { Text("确认新密码") },
                        singleLine = true,
                        enabled = !state.changingPassword,
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        modifier = Modifier.fillMaxWidth(),
                    )
                    val error = state.passwordError
                    if (error != null) {
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = error,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "修改成功后需要使用新密码登录，本机会保持登录状态。",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            },
            confirmButton = {
                TextButton(
                    onClick = viewModel::submitChangePassword,
                    enabled = !state.changingPassword,
                ) {
                    if (state.changingPassword) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(8.dp))
                        Text("提交中…")
                    } else {
                        Text("确认修改")
                    }
                }
            },
            dismissButton = {
                TextButton(
                    onClick = viewModel::dismissChangePassword,
                    enabled = !state.changingPassword,
                ) { Text("取消") }
            },
        )
    }

    if (showOnlineVoiceDialog) {
        val visibleVoices = OnlineVoice.selectable.filter { voice ->
            when (onlineVoiceFilter) {
                OnlineVoiceFilter.ALL -> true
                OnlineVoiceFilter.MALE -> voice.gender == "男"
                OnlineVoiceFilter.FEMALE -> voice.gender == "女"
            }
        }
        AlertDialog(
            onDismissRequest = { showOnlineVoiceDialog = false },
            title = { Text("在线音色（${visibleVoices.size}）") },
            text = {
                Column(
                    modifier = Modifier
                        .heightIn(max = 420.dp)
                        .verticalScroll(rememberScrollState()),
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OnlineVoiceFilter.entries.forEach { filter ->
                            FilterChip(
                                selected = onlineVoiceFilter == filter,
                                onClick = { onlineVoiceFilter = filter },
                                label = { Text(filter.label) },
                            )
                        }
                    }
                    Spacer(Modifier.height(4.dp))
                    if (visibleVoices.isEmpty()) {
                        Text(
                            text = "没有匹配的在线音色。",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(vertical = 8.dp),
                        )
                    }
                    visibleVoices.forEach { voice ->
                        VoiceRow(
                            title = voice.label,
                            subtitle = onlineVoiceSubtitle(voice),
                            selected = state.ttsOnlineVoice == voice,
                        ) {
                            viewModel.updateTtsOnlineVoice(voice)
                            showOnlineVoiceDialog = false
                        }
                    }
                    Text(
                        text = "Edge 为微软神经网络语音（46 个英文音色，最自然）；有道/百度为备用免费音源。",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = { showOnlineVoiceDialog = false }) { Text("取消") }
            },
        )
    }

    if (showSystemVoiceDialog) {
        AlertDialog(
            onDismissRequest = { showSystemVoiceDialog = false },
            title = { Text("系统音色") },
            text = {
                Column(
                    modifier = Modifier
                        .heightIn(max = 420.dp)
                        .verticalScroll(rememberScrollState()),
                ) {
                    VoiceRow(
                        title = "自动（最佳英语音色）",
                        subtitle = "推荐：自动挑选质量最高的英语音色",
                        selected = state.ttsSystemVoice.isBlank(),
                    ) {
                        viewModel.updateTtsSystemVoice("")
                        showSystemVoiceDialog = false
                    }
                    if (state.ttsVoicesLoading) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(vertical = 8.dp),
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(8.dp))
                            Text("正在读取系统音色…", style = MaterialTheme.typography.bodySmall)
                        }
                    }
                    state.ttsSystemVoices.forEach { option ->
                        VoiceRow(
                            title = option.name,
                            subtitle = "${option.localeLabel} · 质量${TtsPolicy.qualityLabel(option.quality)} · " +
                                "延迟${TtsPolicy.latencyLabel(option.latency)}",
                            selected = state.ttsSystemVoice == option.name,
                        ) {
                            viewModel.updateTtsSystemVoice(option.name)
                            showSystemVoiceDialog = false
                        }
                    }
                    if (!state.ttsVoicesLoading && state.ttsSystemVoices.isEmpty()) {
                        Text(
                            text = "未读取到英语系统音色。可尝试刷新，或在系统设置中安装 TTS 英语语音数据；" +
                                "也可以直接使用在线音色。",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(vertical = 8.dp),
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showSystemVoiceDialog = false }) { Text("取消") }
            },
            dismissButton = {
                TextButton(onClick = { viewModel.refreshSystemVoices() }) { Text("刷新") }
            },
        )
    }
}

/** 系统音色选择弹窗中的一行（名称 + 地区/质量/延迟）。 */
@Composable
private fun VoiceRow(
    title: String,
    subtitle: String,
    selected: Boolean,
    onSelect: () -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onSelect)
            .padding(vertical = 6.dp),
    ) {
        RadioButton(selected = selected, onClick = onSelect)
        Column(modifier = Modifier.weight(1f)) {
            Text(text = title, style = MaterialTheme.typography.bodyMedium)
            Text(
                text = subtitle,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** 当前系统音色的简短说明（设置页按钮文案）。 */
private fun systemVoiceSummary(selected: String, voices: List<SystemVoiceOption>): String {
    if (selected.isBlank()) return "自动"
    val option = voices.firstOrNull { it.name == selected }
    return option?.let { "${it.localeLabel} · 质量${TtsPolicy.qualityLabel(it.quality)}" } ?: selected
}

/** 在线音色弹窗的性别筛选（本地状态，不持久化）。 */
private enum class OnlineVoiceFilter(val label: String) {
    ALL("全部"),
    MALE("男声"),
    FEMALE("女声"),
}

/** 在线音色的说明文案：Edge 显示神经语音名/地区，有道/百度显示“免费音源”。 */
private fun onlineVoiceSubtitle(voice: OnlineVoice): String =
    if (voice.isEdge) {
        "微软 Edge 神经语音 · ${voice.localeTag} · ${voice.synthVoice}"
    } else {
        "${voice.provider.replaceFirstChar { it.uppercase() }} 免费音源"
    }

/**
 * “关于”卡片内的检查更新区域：
 * 检查中 / 已是最新 / 发现新版本（下载更新 + 查看发布页）/ 失败原因。
 */
@Composable
private fun UpdateSection(
    state: UpdateUiState,
    onCheck: () -> Unit,
    onOpenUrl: (String) -> Unit,
) {
    val checking = state == UpdateUiState.Checking
    Text("应用更新", style = MaterialTheme.typography.titleSmall)
    Spacer(Modifier.height(4.dp))
    when (state) {
        UpdateUiState.Idle -> Text(
            text = "从 GitHub Releases 检查是否有新的 Android 版本。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        UpdateUiState.Checking -> Row(verticalAlignment = Alignment.CenterVertically) {
            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
            Spacer(Modifier.width(8.dp))
            Text(
                text = "正在检查更新…",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        is UpdateUiState.UpToDate -> Text(
            text = "已是最新版本（当前 v${state.currentVersion}）。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.primary,
        )
        is UpdateUiState.Failed -> Text(
            text = "检查更新失败：${state.message}",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
        )
        is UpdateUiState.Available -> Column {
            Text(
                text = "发现新版本 v${state.latestVersion}（当前 v${state.currentVersion}）",
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.primary,
            )
            if (state.notes.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = state.notes,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 4,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (state.downloadUrl == null) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "该版本暂未提供 APK 安装包，请前往发布页查看。",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                val downloadUrl = state.downloadUrl
                if (downloadUrl != null) {
                    Button(
                        onClick = { onOpenUrl(downloadUrl) },
                        modifier = Modifier.weight(1f),
                    ) { Text("下载更新") }
                }
                OutlinedButton(
                    onClick = { onOpenUrl(state.releaseUrl) },
                    modifier = Modifier.weight(1f),
                ) { Text("查看发布页") }
            }
        }
    }
    Spacer(Modifier.height(10.dp))
    OutlinedButton(
        onClick = onCheck,
        enabled = !checking,
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (checking) {
            CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                strokeWidth = 2.dp,
                color = MaterialTheme.colorScheme.primary,
            )
            Spacer(Modifier.width(8.dp))
            Text("检查中…")
        } else {
            Text(
                if (state is UpdateUiState.Failed || state is UpdateUiState.UpToDate) {
                    "重新检查更新"
                } else {
                    "检查更新"
                },
            )
        }
    }
    Spacer(Modifier.height(4.dp))
    Text(
        text = "新版本 APK 由 GitHub Releases 提供，将通过浏览器下载，下载完成后点击安装。",
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

/** 用系统浏览器打开链接（下载 APK / 查看发布页）；失败时回调可读提示。 */
private fun openUrl(context: Context, url: String, onError: (String) -> Unit) {
    val target = url.trim()
    if (target.isBlank()) {
        onError("链接无效，无法打开")
        return
    }
    try {
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(target)).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(intent)
    } catch (e: ActivityNotFoundException) {
        onError("没有可以打开链接的浏览器")
    } catch (e: Exception) {
        onError("无法打开链接：${e.message ?: "未知错误"}")
    }
}
