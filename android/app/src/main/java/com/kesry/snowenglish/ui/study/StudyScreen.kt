package com.kesry.snowenglish.ui.study

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Done
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.VolumeUp
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.data.repo.SessionMode
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.model.SentenceExample
import com.kesry.snowenglish.domain.model.Word
import com.kesry.snowenglish.domain.srs.Rating
import com.kesry.snowenglish.ui.LocalAppContainer
import com.kesry.snowenglish.ui.components.ErrorBanner
import com.kesry.snowenglish.ui.components.InfoCard
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.components.StatTile
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.util.Formatters

/** 学习/复习会话页（A-04、A-05）：单词卡片 + 自评驱动 SRS + 会话结果。 */
@Composable
fun StudySessionScreen(
    mode: SessionMode,
    onExit: () -> Unit,
) {
    val viewModel: StudyViewModel = containerViewModel { StudyViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val snackbarHostState = remember { SnackbarHostState() }

    LaunchedEffect(mode) { viewModel.start(mode) }
    BackHandler(onBack = onExit)
    LaunchedEffect(state.message) {
        val message = state.message
        if (message != null) {
            snackbarHostState.showSnackbar(message)
            viewModel.clearMessage()
        }
    }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            SnowTopBar(
                title = when (state.mode) {
                    SessionMode.REVIEW -> "复习"
                    SessionMode.NEW_ONLY -> "学习新词"
                    SessionMode.AUTO -> "学习与复习"
                },
                onBack = onExit,
                actions = {
                    if (!state.loading && !state.empty && !state.finished && state.total > 0) {
                        Text(
                            text = "${state.done}/${state.total}",
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(end = 16.dp),
                        )
                    }
                },
            )
        },
    ) { padding ->
        when {
            state.loading -> LoadingBox(modifier = Modifier.padding(padding))
            state.empty -> MessageBox(
                title = "没有需要学习的单词",
                message = "今日目标已完成，或当前词库没有可学的新词。可以先去词库下载词库包，或稍后再来复习。",
                actionLabel = "返回",
                onAction = onExit,
                modifier = Modifier.padding(padding),
            )
            state.finished -> SessionResult(
                state = state,
                onRestart = viewModel::restart,
                onExit = onExit,
                modifier = Modifier.padding(padding),
            )
            else -> StudyContent(
                state = state,
                container = container,
                onReveal = viewModel::reveal,
                onRate = viewModel::rate,
                onRemember = viewModel::requestRemember,
                onPrevious = viewModel::previous,
                onNext = viewModel::requestNext,
                modifier = Modifier.padding(padding),
            )
        }
    }

    // v0.4.0：默写弹窗（“已记住”/“下一个”在当前词本轮未拼写过时触发）
    val spelling = state.spelling
    if (spelling != null) {
        SpellingDialog(
            prompt = spelling,
            onConfirm = viewModel::submitSpelling,
            onCancel = viewModel::cancelSpelling,
        )
    }
}

@Composable
private fun StudyContent(
    state: StudyViewModel.UiState,
    container: AppContainer,
    onReveal: () -> Unit,
    onRate: (Rating) -> Unit,
    onRemember: () -> Unit,
    onPrevious: () -> Unit,
    onNext: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val word = state.current ?: return
    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = 16.dp, vertical = 8.dp),
    ) {
        LinearProgressIndicator(
            progress = { if (state.total > 0) state.done.toFloat() / state.total.toFloat() else 0f },
            modifier = Modifier
                .fillMaxWidth()
                .height(6.dp),
        )
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                text = "本轮进度 ${state.done}/${state.total}",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.weight(1f))
            Text(
                text = "新学 ${state.learned} · 复习 ${state.reviewed}",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Spacer(Modifier.height(12.dp))

        ElevatedCard(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f),
            shape = RoundedCornerShape(20.dp),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState())
                    .padding(20.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text(
                    text = word.headword,
                    style = MaterialTheme.typography.displaySmall,
                    fontWeight = FontWeight.Bold,
                    textAlign = TextAlign.Center,
                )
                if (word.phonetic.isNotBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = word.phonetic,
                        style = MaterialTheme.typography.titleMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Spacer(Modifier.height(8.dp))
                FilledTonalIconButton(onClick = { container.tts.speak(word.headword) }) {
                    Icon(Icons.Default.VolumeUp, contentDescription = "朗读单词")
                }

                if (!state.showAnswer) {
                    Spacer(Modifier.height(24.dp))
                    Text(
                        text = "先想一想它的意思，再点击下方按钮查看释义",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                } else {
                    Spacer(Modifier.height(16.dp))
                    HorizontalDivider()
                    Spacer(Modifier.height(12.dp))
                    WordBack(word = word)
                    MoreExamplesSection(examples = state.examples, loading = state.examplesLoading)
                }
            }
        }
        Spacer(Modifier.height(12.dp))

        if (state.error != null) {
            ErrorBanner(message = state.error)
            Spacer(Modifier.height(8.dp))
        }

        if (state.currentRated) {
            Text(
                text = "该词本轮已评价或已记住，评分与“已记住”已禁用，可点击“上一个/下一个”浏览。",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(6.dp))
        }

        if (!state.showAnswer) {
            Button(
                onClick = onReveal,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(52.dp),
            ) { Text("显示释义", style = MaterialTheme.typography.titleMedium) }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                RatingButton(
                    label = "忘记",
                    caption = "10 分钟后重来",
                    containerColor = MaterialTheme.colorScheme.error,
                    contentColor = MaterialTheme.colorScheme.onError,
                    enabled = !state.saving && !state.remembering && !state.currentRated,
                    modifier = Modifier.weight(1f),
                    onClick = { onRate(Rating.AGAIN) },
                )
                RatingButton(
                    label = "模糊",
                    caption = "缩短间隔",
                    containerColor = MaterialTheme.colorScheme.tertiary,
                    contentColor = MaterialTheme.colorScheme.onTertiary,
                    enabled = !state.saving && !state.remembering && !state.currentRated,
                    modifier = Modifier.weight(1f),
                    onClick = { onRate(Rating.HARD) },
                )
                RatingButton(
                    label = "记得",
                    caption = "按记忆曲线",
                    containerColor = MaterialTheme.colorScheme.primary,
                    contentColor = MaterialTheme.colorScheme.onPrimary,
                    enabled = !state.saving && !state.remembering && !state.currentRated,
                    modifier = Modifier.weight(1f),
                    onClick = { onRate(Rating.GOOD) },
                )
            }
        }
        // v0.3.0：已记住（30 天内不再推送）——无需自评即可跳过该词；v0.4.0 先默写
        Spacer(Modifier.height(2.dp))
        TextButton(
            onClick = onRemember,
            enabled = !state.saving && !state.remembering && !state.currentRated,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Icon(
                imageVector = Icons.Default.Done,
                contentDescription = null,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(6.dp))
            Text("已记住（30 天内不再推送）")
        }

        // v0.4.0：上一个 / 下一个
        Spacer(Modifier.height(2.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            OutlinedButton(
                onClick = onPrevious,
                enabled = state.canGoPrevious && !state.saving && !state.remembering,
                modifier = Modifier.weight(1f),
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(Modifier.width(6.dp))
                Text("上一个")
            }
            OutlinedButton(
                onClick = onNext,
                enabled = !state.saving && !state.remembering,
                modifier = Modifier.weight(1f),
            ) {
                Text("下一个")
                Spacer(Modifier.width(6.dp))
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.ArrowForward,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
        Spacer(Modifier.height(8.dp))
    }
}

/**
 * 默写弹窗（v0.4.0）：显示词性与中文释义，输入英文单词（忽略大小写）。
 * 拼写错误提示重试；取消不做任何动作。
 */
@Composable
private fun SpellingDialog(
    prompt: SpellingPrompt,
    onConfirm: (String) -> Unit,
    onCancel: () -> Unit,
) {
    var input by remember(prompt.word.id) { mutableStateOf("") }
    val pos = prompt.word.partOfSpeech.ifBlank {
        prompt.word.definitions.firstOrNull { it.pos.isNotBlank() }?.pos.orEmpty()
    }
    val meaning = prompt.word.meaning.ifBlank {
        prompt.word.definitions.firstOrNull()?.meaning.orEmpty()
    }
    AlertDialog(
        onDismissRequest = onCancel,
        title = {
            Text(
                when (prompt.action) {
                    SpellingAction.REMEMBER -> "默写后标记已记住"
                    SpellingAction.NEXT -> "默写后进入下一个"
                },
            )
        },
        text = {
            Column(modifier = Modifier.fillMaxWidth()) {
                Text(
                    text = "根据中文释义写出英文单词（不区分大小写）：",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(10.dp))
                if (pos.isNotBlank()) {
                    Text(
                        text = pos,
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Text(
                    text = meaning.ifBlank { "（暂无释义）" },
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = input,
                    onValueChange = { input = it },
                    label = { Text("输入英文单词") },
                    singleLine = true,
                    isError = prompt.wrong,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (prompt.wrong) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "拼写不正确，请重试",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }
        },
        confirmButton = {
            TextButton(
                onClick = { onConfirm(input) },
                enabled = input.isNotBlank(),
            ) { Text("确认") }
        },
        dismissButton = {
            TextButton(onClick = onCancel) { Text("取消") }
        },
    )
}

@Composable
private fun WordBack(word: Word) {
    Column(modifier = Modifier.fillMaxWidth()) {
        word.definitions.forEach { def ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 4.dp),
            ) {
                Row(verticalAlignment = Alignment.Top) {
                    if (def.pos.isNotBlank()) {
                        Text(
                            text = def.pos,
                            style = MaterialTheme.typography.labelLarge,
                            color = MaterialTheme.colorScheme.primary,
                        )
                        Spacer(Modifier.width(6.dp))
                    }
                    Text(text = def.meaning, style = MaterialTheme.typography.bodyLarge)
                }
                if (def.example.isNotBlank()) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = def.example,
                        style = MaterialTheme.typography.bodyMedium,
                        fontStyle = FontStyle.Italic,
                    )
                    if (def.exampleZh.isNotBlank()) {
                        Text(
                            text = def.exampleZh,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
        if (word.phrases.isNotEmpty()) {
            Spacer(Modifier.height(8.dp))
            Text(
                text = "短语",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.fillMaxWidth(),
            )
            word.phrases.forEach { phrase ->
                Text(
                    text = "${phrase.phrase} — ${phrase.meaning}",
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 2.dp),
                )
            }
        }
    }
}

@Composable
private fun RatingButton(
    label: String,
    caption: String,
    containerColor: Color,
    contentColor: Color,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.height(58.dp),
        contentPadding = PaddingValues(horizontal = 4.dp, vertical = 6.dp),
        colors = ButtonDefaults.buttonColors(
            containerColor = containerColor,
            contentColor = contentColor,
        ),
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Text(label, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
            Text(caption, style = MaterialTheme.typography.labelSmall)
        }
    }
}

@Composable
private fun SessionResult(
    state: StudyViewModel.UiState,
    onRestart: () -> Unit,
    onExit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(
            imageVector = Icons.Default.CheckCircle,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.primary,
            modifier = Modifier.size(56.dp),
        )
        Spacer(Modifier.height(12.dp))
        Text("本轮学习完成", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(16.dp))
        InfoCard {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceEvenly,
            ) {
                StatTile("新学", state.learned.toString())
                StatTile("复习", state.reviewed.toString())
                StatTile("正确", state.correct.toString())
                StatTile("错误", state.wrong.toString())
            }
            Spacer(Modifier.height(12.dp))
            Text(
                text = "用时 ${Formatters.duration(state.durationSec)} · 正确率 ${Formatters.accuracy(state.correct, state.correct + state.wrong)}%",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.fillMaxWidth(),
                textAlign = TextAlign.Center,
            )
        }
        Spacer(Modifier.height(8.dp))
        Text(
            text = "今日打卡已更新，联网后会自动同步到服务器。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(24.dp))
        Button(
            onClick = onRestart,
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp),
        ) {
            Icon(Icons.Default.Refresh, contentDescription = null)
            Spacer(Modifier.width(8.dp))
            Text("再来一轮")
        }
        Spacer(Modifier.height(8.dp))
        OutlinedButton(
            onClick = onExit,
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp),
        ) { Text("返回") }
    }
}

/**
 * 学习卡片背面的“更多例句”区域（v0.2.0）：最多 3 条服务端保存的句子，
 * 展示英文句子、中文译文与语法标签；加载中且暂无缓存时给出提示。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun MoreExamplesSection(
    examples: List<SentenceExample>,
    loading: Boolean,
) {
    if (examples.isEmpty() && !loading) return
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 16.dp),
    ) {
        Text(
            text = "更多例句",
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.primary,
            modifier = Modifier.fillMaxWidth(),
        )
        if (examples.isEmpty()) {
            Spacer(Modifier.height(4.dp))
            Text(
                text = "正在加载更多例句…",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.fillMaxWidth(),
            )
            return@Column
        }
        examples.take(MAX_MORE_EXAMPLES).forEach { example ->
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp),
            ) {
                Text(
                    text = example.text,
                    style = MaterialTheme.typography.bodyLarge,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (example.translation.isNotBlank()) {
                    Text(
                        text = example.translation,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                // v0.3.0：服务端按重复出现次数降序返回，这里显示“出现 N 次”
                if (example.occurrences > 0) {
                    Spacer(Modifier.height(2.dp))
                    Text(
                        text = "出现 ${example.occurrences} 次",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                val tags = example.grammar
                    .map { it.displayLabel }
                    .filter { it.isNotBlank() }
                    .distinct()
                if (tags.isNotEmpty()) {
                    Spacer(Modifier.height(4.dp))
                    FlowRow(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        tags.forEach { tag ->
                            Surface(
                                color = MaterialTheme.colorScheme.tertiaryContainer,
                                shape = RoundedCornerShape(6.dp),
                            ) {
                                Text(
                                    text = tag,
                                    modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onTertiaryContainer,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

private const val MAX_MORE_EXAMPLES = 3
