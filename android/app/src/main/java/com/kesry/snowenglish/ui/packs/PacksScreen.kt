package com.kesry.snowenglish.ui.packs

import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.ui.components.ErrorBanner
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.levelLabel
import com.kesry.snowenglish.ui.containerViewModel

/** 词库页（A-03）：下载/更新词库到 Room，选择当前学习包。 */
@Composable
fun PacksScreen() {
    val viewModel: PacksViewModel = containerViewModel { PacksViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "词库",
                actions = {
                    IconButton(onClick = viewModel::refresh, enabled = !state.refreshing) {
                        if (state.refreshing) {
                            CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新词库清单")
                        }
                    }
                },
            )
        },
    ) { padding ->
        when {
            state.loading -> LoadingBox(modifier = Modifier.padding(padding))
            state.packs.isEmpty() && state.error != null -> MessageBox(
                title = "无法获取词库清单",
                message = state.error,
                actionLabel = "重试",
                onAction = viewModel::refresh,
                modifier = Modifier.padding(padding),
            )
            state.packs.isEmpty() -> MessageBox(
                title = "暂无词库",
                message = "服务端还没有可用的词库包，请稍后再试。",
                actionLabel = "刷新",
                onAction = viewModel::refresh,
                modifier = Modifier.padding(padding),
            )
            else -> LazyColumn(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (state.error != null) {
                    item { ErrorBanner(message = state.error, onRetry = viewModel::refresh) }
                }
                if (state.message != null) {
                    item {
                        Surface(
                            color = MaterialTheme.colorScheme.primaryContainer,
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Text(
                                text = state.message.orEmpty(),
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                            )
                        }
                    }
                }
                item {
                    Text(
                        text = "下载词库后即可离线学习；设为「当前学习包」后，新学单词将从此包中抽取。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                items(state.packs, key = { it.code }) { pack ->
                    PackCard(
                        pack = pack,
                        isCurrent = pack.code == state.currentPack,
                        downloading = state.downloading == pack.code,
                        busy = state.downloading != null,
                        onDownload = { viewModel.download(pack.code) },
                        onSelect = { viewModel.select(pack.code) },
                    )
                }
            }
        }
    }
}

@Composable
private fun PackCard(
    pack: PackInfo,
    isCurrent: Boolean,
    downloading: Boolean,
    busy: Boolean,
    onDownload: () -> Unit,
    onSelect: () -> Unit,
) {
    ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = pack.name.ifBlank { pack.code },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.weight(1f),
                )
                Surface(
                    color = MaterialTheme.colorScheme.secondaryContainer,
                    shape = RoundedCornerShape(8.dp),
                ) {
                    Text(
                        text = levelLabel(pack.level),
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                    )
                }
                if (isCurrent) {
                    Spacer(Modifier.width(6.dp))
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        shape = RoundedCornerShape(8.dp),
                    ) {
                        Text(
                            text = "当前",
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                }
            }
            if (pack.description.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = pack.description,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(6.dp))
            Text(
                text = "共 ${pack.wordCount} 词 · 版本 ${pack.version.ifBlank { "-" }}",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = when {
                    pack.isDownloaded && pack.hasUpdate -> "已下载 ${pack.downloadedCount} 词，有新版本可更新"
                    pack.isDownloaded -> "已下载 ${pack.downloadedCount} 词，可离线学习"
                    else -> "未下载"
                },
                style = MaterialTheme.typography.labelMedium,
                color = if (pack.isDownloaded) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Button(
                    onClick = onDownload,
                    enabled = !busy && !(pack.isDownloaded && !pack.hasUpdate),
                    modifier = Modifier.weight(1f),
                ) {
                    if (downloading) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(Modifier.width(8.dp))
                        Text("下载中…")
                    } else {
                        Text(
                            when {
                                !pack.isDownloaded -> "下载"
                                pack.hasUpdate -> "更新"
                                else -> "已是最新"
                            },
                        )
                    }
                }
                if (isCurrent) {
                    FilledTonalButton(onClick = {}, enabled = false, modifier = Modifier.weight(1f)) {
                        Text("当前学习包")
                    }
                } else {
                    OutlinedButton(
                        onClick = onSelect,
                        enabled = !busy && pack.isDownloaded,
                        modifier = Modifier.weight(1f),
                    ) { Text("设为当前") }
                }
            }
        }
    }
}
