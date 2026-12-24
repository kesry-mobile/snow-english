package com.kesry.snowenglish.ui.home

import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmarks
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.LocalFireDepartment
import androidx.compose.material.icons.filled.MenuBook
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Quiz
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.School
import androidx.compose.material.icons.filled.TrendingUp
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.data.repo.SessionMode
import com.kesry.snowenglish.domain.model.PrioritySentence
import com.kesry.snowenglish.domain.stats.GoalCalculator
import com.kesry.snowenglish.ui.components.InfoCard
import com.kesry.snowenglish.ui.components.SectionTitle
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.StatTile
import com.kesry.snowenglish.ui.containerViewModel

private data class QuickEntry(
    val label: String,
    val icon: ImageVector,
    val onClick: () -> Unit,
)

/** 首页（A-02）：今日新学/复习、每日目标进度、连续打卡、快捷入口。 */
@Composable
fun HomeScreen(
    onStartStudy: (SessionMode) -> Unit,
    onOpenPacks: () -> Unit,
    onOpenGrammar: () -> Unit,
    onOpenWordbook: () -> Unit,
    onOpenQuiz: () -> Unit,
    onOpenKnowledge: () -> Unit,
) {
    val viewModel: HomeViewModel = containerViewModel { HomeViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    LaunchedEffect(Unit) { viewModel.refresh() }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "雪英语",
                actions = {
                    if (state.syncing) {
                        CircularProgressIndicator(
                            modifier = Modifier
                                .padding(end = 16.dp)
                                .size(18.dp),
                            strokeWidth = 2.dp,
                        )
                    }
                },
            )
        },
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "你好，${state.nickname.ifBlank { "同学" }}",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = state.dateLabel,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Surface(
                    color = MaterialTheme.colorScheme.primaryContainer,
                    shape = RoundedCornerShape(20.dp),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = Icons.Default.LocalFireDepartment,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(4.dp))
                        Text(
                            text = "连续 ${state.streak} 天",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                }
            }

            InfoCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "今日目标",
                        style = MaterialTheme.typography.titleMedium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "${state.today.total}/${state.dailyGoal} 词",
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Spacer(Modifier.height(10.dp))
                LinearProgressIndicator(
                    progress = { GoalCalculator.progress(state.today.learned, state.today.reviewed, state.dailyGoal) },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(10.dp),
                )
                Spacer(Modifier.height(14.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceEvenly,
                ) {
                    StatTile("今日新学", state.today.learned.toString())
                    StatTile("今日复习", state.today.reviewed.toString())
                    StatTile("待复习", state.dueCount.toString())
                    StatTile("待新学", state.newToLearn.toString())
                }
            }

            if (!state.loading && state.totalWords == 0 && state.priorityWordCount == 0) {
                InfoCard {
                    Text("还没有可学习的词库", style = MaterialTheme.typography.titleMedium)
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "请先在「词库」中下载词库包，并设为当前学习包。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(12.dp))
                    Button(onClick = onOpenPacks) { Text("去词库下载") }
                }
            }

            Button(
                onClick = { onStartStudy(SessionMode.AUTO) },
                enabled = state.totalWords > 0 || state.dueCount > 0 || state.priorityWordCount > 0,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(52.dp),
            ) {
                Icon(Icons.Default.PlayArrow, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text(
                    text = if (state.dueCount > 0) "开始复习（${state.dueCount}）" else "开始学习",
                    style = MaterialTheme.typography.titleMedium,
                )
            }
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                OutlinedButton(
                    onClick = { onStartStudy(SessionMode.REVIEW) },
                    enabled = state.dueCount > 0,
                    modifier = Modifier.weight(1f),
                ) { Text("只复习到期词") }
                OutlinedButton(
                    onClick = { onStartStudy(SessionMode.NEW_ONLY) },
                    enabled = state.availableNew > 0,
                    modifier = Modifier.weight(1f),
                ) { Text("只学新词") }
            }

            if (state.pendingCount > 0) {
                Text(
                    text = "有 ${state.pendingCount} 项学习记录待同步，联网后会自动上传。",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            // v0.3.0：高频句子（GET /priority 的 sentences 前 3 条，可折叠）
            if (state.prioritySentences.isNotEmpty()) {
                HighFrequencySentencesCard(sentences = state.prioritySentences)
            }

            SectionTitle("快捷入口")
            val entries = listOf(
                QuickEntry("学习", Icons.Default.School) { onStartStudy(SessionMode.NEW_ONLY) },
                QuickEntry("复习", Icons.Default.Refresh) { onStartStudy(SessionMode.REVIEW) },
                QuickEntry("语法", Icons.Default.MenuBook, onOpenGrammar),
                QuickEntry("单词本", Icons.Default.Bookmarks, onOpenWordbook),
                QuickEntry("做题", Icons.Default.Quiz, onOpenQuiz),
                // 底部已有「统计」tab，快捷入口改为「资料」（知识资料列表）
                QuickEntry("资料", Icons.Default.Description, onOpenKnowledge),
            )
            entries.chunked(3).forEach { rowEntries ->
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    rowEntries.forEach { entry ->
                        QuickEntryCard(entry = entry, modifier = Modifier.weight(1f))
                    }
                    repeat(3 - rowEntries.size) { Spacer(Modifier.weight(1f)) }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun QuickEntryCard(entry: QuickEntry, modifier: Modifier = Modifier) {
    ElevatedCard(
        modifier = modifier.clickable { entry.onClick() },
        shape = RoundedCornerShape(16.dp),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 14.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Icon(
                imageVector = entry.icon,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
            )
            Spacer(Modifier.height(6.dp))
            Text(entry.label, style = MaterialTheme.typography.labelLarge)
        }
    }
}

/**
 * 首页“高频句子”卡片（v0.3.0）：展示优先推送中重复出现次数最多的句子（前 3 条），
 * 每条含英文原文、中文译文与出现次数；可折叠/展开。
 */
@Composable
private fun HighFrequencySentencesCard(sentences: List<PrioritySentence>) {
    var expanded by remember { mutableStateOf(true) }
    InfoCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = Icons.Default.TrendingUp,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(6.dp))
            Text(
                text = "高频句子",
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.weight(1f),
            )
            TextButton(onClick = { expanded = !expanded }) {
                Text(if (expanded) "收起" else "展开")
            }
        }
        if (expanded) {
            sentences.take(3).forEachIndexed { index, sentence ->
                if (index > 0) {
                    Spacer(Modifier.height(8.dp))
                    HorizontalDivider()
                    Spacer(Modifier.height(8.dp))
                }
                Text(
                    text = sentence.text,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (sentence.translation.isNotBlank()) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = sentence.translation,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "出现 ${sentence.occurrences} 次",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}
