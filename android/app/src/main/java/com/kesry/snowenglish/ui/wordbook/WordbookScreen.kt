package com.kesry.snowenglish.ui.wordbook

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
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.domain.model.WordbookItem
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.statusLabel
import com.kesry.snowenglish.ui.containerViewModel
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private fun sourceLabel(source: String): String = when (source.trim().lowercase()) {
    "extension" -> "浏览器扩展"
    "app", "android" -> "雪英语 App"
    "" -> "未知来源"
    else -> source
}

/** 已记住静默截止时间的展示文本（M月d日）。 */
private fun formatSnoozeDate(epochMs: Long): String =
    Instant.ofEpochMilli(epochMs).atZone(ZoneId.systemDefault()).format(DateTimeFormatter.ofPattern("M月d日"))

/** 单词本页：服务端同步来的单词（来源、上下文），可标记掌握或加入学习。 */
@Composable
fun WordbookScreen() {
    val viewModel: WordbookViewModel = containerViewModel { WordbookViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHostState = remember { SnackbarHostState() }

    LaunchedEffect(state.message, state.error) {
        val notice = state.message ?: state.error
        if (notice != null) {
            snackbarHostState.showSnackbar(notice)
            viewModel.clearNotice()
        }
    }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "单词本",
                actions = {
                    IconButton(onClick = viewModel::refresh, enabled = !state.refreshing) {
                        if (state.refreshing) {
                            CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新单词本")
                        }
                    }
                },
            )
        },
        snackbarHost = { SnackbarHost(snackbarHostState) },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                val filters = listOf(
                    WordbookViewModel.FILTER_ALL to "全部",
                    WordbookViewModel.FILTER_NEW to "新词",
                    WordbookViewModel.FILTER_LEARNING to "学习中",
                    WordbookViewModel.FILTER_MASTERED to "已掌握",
                )
                filters.forEach { (value, label) ->
                    FilterChip(
                        selected = state.filter == value,
                        onClick = { viewModel.setFilter(value) },
                        label = { Text(label) },
                    )
                }
            }

            when {
                state.loading -> LoadingBox()
                state.items.isEmpty() && state.error != null -> MessageBox(
                    title = "无法加载单词本",
                    message = state.error,
                    actionLabel = "重试",
                    onAction = viewModel::refresh,
                )
                state.items.isEmpty() && state.filter == WordbookViewModel.FILTER_ALL -> MessageBox(
                    title = "单词本还是空的",
                    message = "在浏览器里用雪英语扩展查词时点击「加入单词本」，单词会同步到这里；也可以点击下方按钮刷新。",
                    actionLabel = "刷新",
                    onAction = viewModel::refresh,
                )
                state.items.isEmpty() -> MessageBox(
                    title = "没有符合条件的单词",
                    message = "切换上方筛选条件查看其他单词。",
                )
                else -> LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(state.items, key = { it.id }) { item ->
                        WordbookCard(
                            item = item,
                            busy = state.busyId == item.id,
                            onMarkMastered = { viewModel.markMastered(item) },
                            onAddToLearning = { viewModel.addToLearning(item) },
                            onRemember = { viewModel.markRemembered(item) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun WordbookCard(
    item: WordbookItem,
    busy: Boolean,
    onMarkMastered: () -> Unit,
    onAddToLearning: () -> Unit,
    onRemember: () -> Unit,
) {
    ElevatedCard(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = item.word,
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                    )
                    if (item.phonetic.isNotBlank()) {
                        Text(
                            text = item.phonetic,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Surface(
                    color = when (item.status) {
                        WordbookViewModel.STATUS_MASTERED -> MaterialTheme.colorScheme.tertiaryContainer
                        WordbookViewModel.STATUS_LEARNING -> MaterialTheme.colorScheme.primaryContainer
                        else -> MaterialTheme.colorScheme.secondaryContainer
                    },
                    shape = RoundedCornerShape(8.dp),
                ) {
                    Text(
                        text = statusLabel(item.status),
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        style = MaterialTheme.typography.labelSmall,
                    )
                }
            }
            if (item.translation.isNotBlank()) {
                Spacer(Modifier.height(6.dp))
                Text(text = item.translation, style = MaterialTheme.typography.bodyLarge)
            }
            if (item.context.isNotBlank()) {
                Spacer(Modifier.height(6.dp))
                Text(
                    text = "“${item.context}”",
                    style = MaterialTheme.typography.bodyMedium,
                    fontStyle = FontStyle.Italic,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.height(8.dp))
            Text(
                text = buildString {
                    append("来源：")
                    append(sourceLabel(item.source))
                    if (item.sourceUrl.isNotBlank()) {
                        append(" · ")
                        append(item.sourceUrl)
                    }
                },
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(12.dp))
            // v0.3.0：已记住（30 天内不再推送）
            val now = System.currentTimeMillis()
            if (item.snoozedUntil > now) {
                Text(
                    text = "已记住 · ${formatSnoozeDate(item.snoozedUntil)} 前不再推送",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary,
                )
                Spacer(Modifier.height(6.dp))
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedButton(
                    onClick = onMarkMastered,
                    enabled = !busy && item.status != WordbookViewModel.STATUS_MASTERED,
                    modifier = Modifier.weight(1f),
                ) { Text("标记掌握") }
                Button(
                    onClick = onAddToLearning,
                    enabled = !busy && item.status != WordbookViewModel.STATUS_MASTERED,
                    modifier = Modifier.weight(1f),
                ) {
                    if (busy) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(Modifier.width(8.dp))
                    }
                    Text("加入学习")
                }
            }
            Spacer(Modifier.height(8.dp))
            OutlinedButton(
                onClick = onRemember,
                enabled = !busy && item.status != WordbookViewModel.STATUS_MASTERED,
                modifier = Modifier.fillMaxWidth(),
            ) { Text("已记住（30 天内不再推送）") }
        }
    }
}
