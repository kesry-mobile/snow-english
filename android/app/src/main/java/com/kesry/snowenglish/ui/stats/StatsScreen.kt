package com.kesry.snowenglish.ui.stats

import androidx.compose.foundation.Canvas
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.domain.model.DailyStats
import com.kesry.snowenglish.ui.components.InfoCard
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.StatTile
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.util.Formatters

/** 统计页（A-09）：连续打卡、最长连续、累计学习、已掌握、今日数据、近 7 天柱状图（Canvas）。 */
@Composable
fun StatsScreen() {
    val viewModel: StatsViewModel = containerViewModel { StatsViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val dashboard = state.dashboard

    LaunchedEffect(Unit) { viewModel.refresh() }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "统计",
                actions = {
                    IconButton(onClick = viewModel::refresh, enabled = !state.syncing) {
                        if (state.syncing) {
                            CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(Icons.Default.Refresh, contentDescription = "刷新统计")
                        }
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
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                OverviewCard(
                    label = "连续打卡",
                    value = dashboard.streak.toString(),
                    unit = "天",
                    modifier = Modifier.weight(1f),
                )
                OverviewCard(
                    label = "最长连续",
                    value = dashboard.longestStreak.toString(),
                    unit = "天",
                    modifier = Modifier.weight(1f),
                )
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                OverviewCard(
                    label = "累计学习",
                    value = dashboard.totalLearned.toString(),
                    unit = "词",
                    modifier = Modifier.weight(1f),
                )
                OverviewCard(
                    label = "已掌握",
                    value = dashboard.masteredCount.toString(),
                    unit = "词",
                    modifier = Modifier.weight(1f),
                )
            }

            InfoCard {
                Text("今日数据", style = MaterialTheme.typography.titleMedium)
                Spacer(Modifier.height(10.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceEvenly,
                ) {
                    StatTile("新学", dashboard.today.learned.toString())
                    StatTile("复习", dashboard.today.reviewed.toString())
                    StatTile(
                        "正确率",
                        "${Formatters.accuracy(dashboard.today.correct, dashboard.today.correct + dashboard.today.wrong)}%",
                    )
                    StatTile("时长", Formatters.duration(dashboard.today.durationSec))
                }
                Spacer(Modifier.height(8.dp))
                Text(
                    text = if (dashboard.today.goalMet) "今日目标已达成 🎉" else "今日目标进行中",
                    style = MaterialTheme.typography.bodySmall,
                    color = if (dashboard.today.goalMet) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
                )
            }

            InfoCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "近 7 天",
                        style = MaterialTheme.typography.titleMedium,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "新学 + 复习（词）",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Spacer(Modifier.height(12.dp))
                WeekBarChart(days = dashboard.last7Days)
                Spacer(Modifier.height(12.dp))
                HorizontalDivider()
                Spacer(Modifier.height(8.dp))
                dashboard.last7Days.reversed().forEach { day ->
                    DayRow(day)
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun OverviewCard(
    label: String,
    value: String,
    unit: String,
    modifier: Modifier = Modifier,
) {
    ElevatedCard(
        modifier = modifier,
        shape = RoundedCornerShape(16.dp),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text(
                    text = value,
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.primary,
                )
                Text(
                    text = " $unit",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            Text(
                text = label,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** 近 7 天柱状图：每根柱高 = 当日新学 + 复习，达到目标的天用主色，否则用浅色。 */
@Composable
private fun WeekBarChart(days: List<DailyStats>, modifier: Modifier = Modifier) {
    if (days.isEmpty()) return
    val primary = MaterialTheme.colorScheme.primary
    val track = MaterialTheme.colorScheme.surfaceVariant
    val maxValue = maxOf(1, days.maxOfOrNull { it.total } ?: 0)
    Column(modifier = modifier.fillMaxWidth()) {
        Canvas(
            modifier = Modifier
                .fillMaxWidth()
                .height(150.dp),
        ) {
            val count = days.size
            val slot = size.width / count
            val gap = slot * 0.28f
            val barWidth = slot - gap
            val radius = CornerRadius(6.dp.toPx(), 6.dp.toPx())
            days.forEachIndexed { index, day ->
                val left = index * slot + gap / 2f
                drawRoundRect(
                    color = track,
                    topLeft = Offset(left, 0f),
                    size = Size(barWidth, size.height),
                    cornerRadius = radius,
                )
                val ratio = day.total.toFloat() / maxValue.toFloat()
                val barHeight = size.height * ratio.coerceIn(0f, 1f)
                if (barHeight > 0f) {
                    drawRoundRect(
                        color = if (day.goalMet) primary else primary.copy(alpha = 0.45f),
                        topLeft = Offset(left, size.height - barHeight),
                        size = Size(barWidth, barHeight),
                        cornerRadius = radius,
                    )
                }
            }
        }
        Spacer(Modifier.height(6.dp))
        Row(modifier = Modifier.fillMaxWidth()) {
            days.forEach { day ->
                Column(
                    modifier = Modifier.weight(1f),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        text = day.total.toString(),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = day.date.takeLast(5).replace('-', '/'),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

@Composable
private fun DayRow(day: DailyStats) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = day.date.takeLast(5).replace('-', '/'),
            style = MaterialTheme.typography.labelMedium,
            modifier = Modifier.padding(end = 12.dp),
        )
        Text(
            text = "新学 ${day.learned} · 复习 ${day.reviewed} · 正确率 ${Formatters.accuracy(day.correct, day.correct + day.wrong)}% · ${Formatters.duration(day.durationSec)}",
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(1f),
        )
    }
}
