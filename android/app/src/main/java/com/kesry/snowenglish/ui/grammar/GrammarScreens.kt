package com.kesry.snowenglish.ui.grammar

import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Lightbulb
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.domain.model.GrammarPoint
import com.kesry.snowenglish.ui.components.ErrorBanner
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.levelLabel
import com.kesry.snowenglish.ui.containerViewModel

/** 语法列表页（A-07）：按等级分组 → 详情。 */
@Composable
fun GrammarListScreen(
    onOpen: (Long) -> Unit,
    onBack: () -> Unit,
) {
    val viewModel: GrammarListViewModel = containerViewModel { GrammarListViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "语法",
                onBack = onBack,
                actions = {
                    IconButton(onClick = viewModel::refresh, enabled = !state.refreshing) {
                        Icon(Icons.Default.Refresh, contentDescription = "刷新语法")
                    }
                },
            )
        },
    ) { padding ->
        when {
            state.loading -> LoadingBox(modifier = Modifier.padding(padding))
            state.groups.isEmpty() && state.error != null -> MessageBox(
                title = "无法加载语法内容",
                message = state.error,
                actionLabel = "重试",
                onAction = viewModel::refresh,
                modifier = Modifier.padding(padding),
            )
            state.groups.isEmpty() -> MessageBox(
                title = "暂无语法内容",
                message = "服务端还没有语法点，请稍后再试。",
                actionLabel = "刷新",
                onAction = viewModel::refresh,
                modifier = Modifier.padding(padding),
            )
            else -> LazyColumn(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                state.groups.forEach { (level, points) ->
                    item(key = "header-$level") {
                        Text(
                            text = levelLabel(level),
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.primary,
                            fontWeight = FontWeight.Bold,
                            modifier = Modifier.padding(top = 8.dp, bottom = 2.dp),
                        )
                    }
                    items(points, key = { "grammar-${it.id}" }) { point ->
                        GrammarRow(point = point, onClick = { onOpen(point.id) })
                    }
                }
            }
        }
    }
}

@Composable
private fun GrammarRow(point: GrammarPoint, onClick: () -> Unit) {
    ElevatedCard(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(14.dp),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(point.title, style = MaterialTheme.typography.titleMedium)
                if (point.summary.isNotBlank()) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = point.summary,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** 语法详情页：纯 Compose 原生文本渲染（标题、摘要、段落、例句、提示），不解析 HTML。 */
@Composable
fun GrammarDetailScreen(
    id: Long,
    onBack: () -> Unit,
) {
    val viewModel: GrammarDetailViewModel = containerViewModel(key = "grammar-detail-$id") {
        GrammarDetailViewModel(it, id)
    }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val grammar = state.grammar

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(title = grammar?.title ?: "语法详情", onBack = onBack)
        },
    ) { padding ->
        when {
            state.loading && grammar == null -> LoadingBox(modifier = Modifier.padding(padding))
            grammar == null && state.error != null -> MessageBox(
                title = "无法加载语法详情",
                message = state.error,
                actionLabel = "重试",
                onAction = viewModel::load,
                modifier = Modifier.padding(padding),
            )
            grammar == null -> MessageBox(
                title = "语法点不存在",
                message = "该语法点可能已被删除，请返回列表刷新。",
                actionLabel = "返回",
                onAction = onBack,
                modifier = Modifier.padding(padding),
            )
            else -> Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(padding)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 20.dp, vertical = 12.dp),
            ) {
                Text(
                    text = grammar.title,
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                )
                if (grammar.summary.isNotBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = grammar.summary,
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (state.error != null) {
                    Spacer(Modifier.height(12.dp))
                    ErrorBanner(message = state.error, onRetry = viewModel::load)
                }
                grammar.sections.forEach { section ->
                    Spacer(Modifier.height(18.dp))
                    if (section.heading.isNotBlank()) {
                        Text(
                            text = section.heading,
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.primary,
                            fontWeight = FontWeight.Bold,
                        )
                        Spacer(Modifier.height(6.dp))
                    }
                    Text(
                        text = section.body,
                        style = MaterialTheme.typography.bodyLarge,
                    )
                }
                if (grammar.examples.isNotEmpty()) {
                    Spacer(Modifier.height(22.dp))
                    Text(
                        text = "例句",
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(8.dp))
                    grammar.examples.forEach { example ->
                        Column(modifier = Modifier.padding(vertical = 4.dp)) {
                            Text(
                                text = example.en,
                                style = MaterialTheme.typography.bodyLarge,
                                fontStyle = FontStyle.Italic,
                            )
                            if (example.zh.isNotBlank()) {
                                Text(
                                    text = example.zh,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
                if (grammar.tips.isNotEmpty()) {
                    Spacer(Modifier.height(22.dp))
                    Text(
                        text = "提示",
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(8.dp))
                    grammar.tips.forEach { tip ->
                        Row(modifier = Modifier.padding(vertical = 4.dp)) {
                            Icon(
                                imageVector = Icons.Default.Lightbulb,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.tertiary,
                                modifier = Modifier
                                    .padding(top = 2.dp)
                                    .size(18.dp),
                            )
                            Spacer(Modifier.width(8.dp))
                            Text(text = tip, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
                if (grammar.sections.isEmpty() && grammar.examples.isEmpty() && grammar.tips.isEmpty()) {
                    Spacer(Modifier.height(16.dp))
                    Text(
                        text = if (grammar.detailLoaded) "这个语法点暂时没有详细讲解。" else "正在加载详细讲解…",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Spacer(Modifier.height(24.dp))
            }
        }
    }
}
