package com.kesry.snowenglish.ui.knowledge

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ElevatedCard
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
import com.kesry.snowenglish.data.remote.KnowledgeImportDto
import com.kesry.snowenglish.data.remote.KnowledgeSentenceDto
import com.kesry.snowenglish.domain.knowledge.KnowledgeFormat
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.ui.components.ErrorBanner
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.containerViewModel

private val KNOWLEDGE_FILTERS = listOf(
    "" to "全部",
    "short" to "短句",
    "long" to "长句",
    "hard" to "长难句",
)

/**
 * 知识资料列表（在线）：展示已发布导入的标题、级别/领域、说明、句数分布、词数与词库包下载状态；
 * 可下载单词（复用 downloadPack 缓存到 Room）或进入句子详情。
 */
@Composable
fun KnowledgeScreen(
    onOpenDetail: (id: Long, title: String) -> Unit,
    onBack: () -> Unit,
) {
    val viewModel: KnowledgeListViewModel = containerViewModel { KnowledgeListViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "资料",
                onBack = onBack,
                actions = {
                    IconButton(onClick = viewModel::refresh, enabled = !state.refreshing) {
                        if (state.refreshing) {
                            CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新资料")
                        }
                    }
                },
            )
        },
    ) { padding ->
        when {
            state.loading -> LoadingBox(modifier = Modifier.padding(padding))
            state.items.isEmpty() && state.error != null -> MessageBox(
                title = "无法加载资料",
                message = state.error,
                actionLabel = "重试",
                onAction = viewModel::refresh,
                modifier = Modifier.padding(padding),
            )
            state.items.isEmpty() -> MessageBox(
                title = "暂无资料",
                message = "服务端还没有已发布的资料，请稍后再试。",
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
                        text = "资料与句子需联网加载；下载单词后，可在词库、学习与复习中离线使用。",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                items(state.items, key = { item -> item.id }) { item ->
                    KnowledgeCard(
                        item = item,
                        pack = state.packs[KnowledgeFormat.packCodeOf(item.id, item.packCode)],
                        downloading = state.downloadingId == item.id,
                        busy = state.downloadingId != null,
                        onDownload = { viewModel.download(item) },
                        onOpenDetail = { onOpenDetail(item.id, item.title) },
                    )
                }
                if (state.nextCursor.isNotBlank()) {
                    item {
                        LoadMoreButton(loading = state.loadingMore, onClick = viewModel::loadMore)
                    }
                }
            }
        }
    }
}

@Composable
private fun KnowledgeCard(
    item: KnowledgeImportDto,
    pack: PackInfo?,
    downloading: Boolean,
    busy: Boolean,
    onDownload: () -> Unit,
    onOpenDetail: () -> Unit,
) {
    val downloaded = pack?.isDownloaded == true
    val hasUpdate = downloaded && (
        pack?.hasUpdate == true ||
            KnowledgeFormat.packNeedsUpdate(
                downloadedVersion = pack?.downloadedVersion.orEmpty(),
                latestVersion = item.version,
            )
    )
    ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = item.title.ifBlank { "未命名资料" },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                Surface(
                    color = MaterialTheme.colorScheme.secondaryContainer,
                    shape = RoundedCornerShape(8.dp),
                ) {
                    Text(
                        text = KnowledgeFormat.levelAndDomain(item.level, item.domain),
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSecondaryContainer,
                    )
                }
            }
            if (item.description.isNotBlank()) {
                Spacer(Modifier.height(6.dp))
                Text(
                    text = item.description,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(8.dp))
            Text(
                text = KnowledgeFormat.statsText(
                    sentenceCount = item.sentenceCount,
                    shortCount = item.shortCount,
                    longCount = item.longCount,
                    hardCount = item.hardCount,
                    wordCount = item.wordCount,
                ),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = KnowledgeFormat.packStatusText(
                    isDownloaded = downloaded,
                    hasUpdate = hasUpdate,
                    downloadedCount = pack?.downloadedCount ?: 0,
                ),
                style = MaterialTheme.typography.labelMedium,
                color = if (downloaded) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(12.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Button(
                    onClick = onDownload,
                    enabled = !busy && !(downloaded && !hasUpdate),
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
                                !downloaded -> "下载单词"
                                hasUpdate -> "更新单词"
                                else -> "已下载"
                            },
                        )
                    }
                }
                OutlinedButton(
                    onClick = onOpenDetail,
                    modifier = Modifier.weight(1f),
                ) { Text("查看句子") }
            }
        }
    }
}

/**
 * 知识资料详情（在线）：全部 / 短句 / 长句 / 长难句 筛选，展示英文、语法标签与内容词，支持加载更多。
 */
@Composable
fun KnowledgeDetailScreen(
    importId: Long,
    title: String = "",
    onBack: () -> Unit,
) {
    val viewModel: KnowledgeDetailViewModel = containerViewModel(key = "knowledge-detail-$importId") {
        KnowledgeDetailViewModel(it, importId, title)
    }
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(title = state.title.ifBlank { "资料句子" }, onBack = onBack)
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                KNOWLEDGE_FILTERS.forEach { (kind, label) ->
                    KindChip(
                        label = label,
                        selected = state.kind == kind,
                        onClick = { viewModel.selectKind(kind) },
                    )
                }
            }
            when {
                state.loading -> LoadingBox(modifier = Modifier.weight(1f).fillMaxWidth())
                state.sentences.isEmpty() && state.error != null -> MessageBox(
                    title = "无法加载句子",
                    message = state.error,
                    actionLabel = "重试",
                    onAction = viewModel::retry,
                    modifier = Modifier.weight(1f).fillMaxWidth(),
                )
                state.sentences.isEmpty() -> {
                    val filtered = state.kind.isNotBlank()
                    MessageBox(
                        title = "暂无句子",
                        message = KnowledgeFormat.emptySentenceMessage(state.kind),
                        actionLabel = if (filtered) "查看全部" else "重试",
                        onAction = {
                            if (filtered) viewModel.selectKind("") else viewModel.retry()
                        },
                        modifier = Modifier.weight(1f).fillMaxWidth(),
                    )
                }
                else -> LazyColumn(
                    modifier = Modifier.weight(1f).fillMaxWidth(),
                    contentPadding = PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    if (state.error != null) {
                        item { ErrorBanner(message = state.error, onRetry = viewModel::retry) }
                    }
                    items(state.sentences, key = { sentence -> sentence.id }) { sentence ->
                        SentenceCard(sentence = sentence)
                    }
                    if (state.nextCursor.isNotBlank()) {
                        item {
                            LoadMoreButton(loading = state.loadingMore, onClick = viewModel::loadMore)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun KindChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Surface(
        shape = RoundedCornerShape(20.dp),
        color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceVariant,
        contentColor = if (selected) {
            MaterialTheme.colorScheme.onPrimary
        } else {
            MaterialTheme.colorScheme.onSurfaceVariant
        },
        modifier = Modifier.clickable(onClick = onClick),
    ) {
        Text(
            text = label,
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
            style = MaterialTheme.typography.labelLarge,
        )
    }
}

@Composable
private fun SentenceCard(sentence: KnowledgeSentenceDto) {
    ElevatedCard(shape = RoundedCornerShape(14.dp), modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Surface(
                    color = MaterialTheme.colorScheme.primaryContainer,
                    shape = RoundedCornerShape(8.dp),
                ) {
                    Text(
                        text = KnowledgeFormat.sentenceKindLabel(sentence.kind),
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                }
                Spacer(Modifier.weight(1f))
                Text(
                    text = "${sentence.wordCount} 词",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(8.dp))
            Text(text = sentence.text, style = MaterialTheme.typography.bodyLarge)
            if (sentence.translation.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = sentence.translation,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            if (sentence.grammar.isNotEmpty()) {
                Spacer(Modifier.height(8.dp))
                sentence.grammar.forEach { grammar ->
                    Row(
                        modifier = Modifier.padding(vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Surface(
                            color = MaterialTheme.colorScheme.tertiaryContainer,
                            shape = RoundedCornerShape(8.dp),
                        ) {
                            Text(
                                text = grammar.label.ifBlank { grammar.code.ifBlank { "语法" } },
                                modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onTertiaryContainer,
                            )
                        }
                        if (grammar.code.isNotBlank()) {
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = grammar.code,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
            if (sentence.words.isNotEmpty()) {
                Spacer(Modifier.height(8.dp))
                Text(
                    text = "内容词：" + sentence.words.joinToString(" · "),
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun LoadMoreButton(loading: Boolean, onClick: () -> Unit) {
    OutlinedButton(
        onClick = onClick,
        enabled = !loading,
        modifier = Modifier.fillMaxWidth(),
    ) {
        if (loading) {
            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
            Spacer(Modifier.width(8.dp))
            Text("加载中…")
        } else {
            Text("加载更多")
        }
    }
}
