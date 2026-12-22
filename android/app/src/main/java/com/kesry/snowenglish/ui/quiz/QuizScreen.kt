package com.kesry.snowenglish.ui.quiz

import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.VolumeUp
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.ui.LocalAppContainer
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.util.Formatters

private fun quizTypeLabel(type: QuizType): String = when (type) {
    QuizType.WORD_TO_MEANING -> "看词选义"
    QuizType.MEANING_TO_WORD -> "看义选词"
    QuizType.SPELLING -> "拼写"
    QuizType.LISTENING -> "听力"
}

/** 测验页（A-06）：看词选义 / 看义选词 / 拼写 / 听力。 */
@Composable
fun QuizScreen(onExit: () -> Unit) {
    val viewModel: QuizViewModel = containerViewModel { QuizViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current

    LaunchedEffect(Unit) { viewModel.start() }
    BackHandler(onBack = onExit)

    val question = state.questions.getOrNull(state.index)
    LaunchedEffect(state.index, state.finished, state.loading) {
        if (!state.loading && !state.finished && question?.type == QuizType.LISTENING) {
            container.tts.speak(question.word.headword)
        }
    }

    Scaffold(
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        topBar = {
            SnowTopBar(
                title = "测验",
                onBack = onExit,
                actions = {
                    if (!state.loading && !state.empty && !state.finished) {
                        Text(
                            text = "第 ${state.index + 1}/${state.questions.size} 题",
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
                title = "暂时无法开始测验",
                message = "需要至少 4 个带释义的单词。请先到「词库」下载词库包，并学习几个单词后再来测验。",
                actionLabel = "返回",
                onAction = onExit,
                modifier = Modifier.padding(padding),
            )
            state.finished -> QuizResult(
                state = state,
                onRestart = viewModel::restart,
                onExit = onExit,
                modifier = Modifier.padding(padding),
            )
            question != null -> QuizContent(
                state = state,
                question = question,
                container = container,
                onSelectOption = viewModel::selectOption,
                onSpellingChange = viewModel::onSpellingChange,
                onSubmitSpelling = viewModel::submitSpelling,
                onNext = viewModel::next,
                modifier = Modifier.padding(padding),
            )
        }
    }
}

@Composable
private fun QuizContent(
    state: QuizViewModel.UiState,
    question: QuizQuestion,
    container: AppContainer,
    onSelectOption: (Int) -> Unit,
    onSpellingChange: (String) -> Unit,
    onSubmitSpelling: () -> Unit,
    onNext: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        LinearProgressIndicator(
            progress = { if (state.questions.isNotEmpty()) (state.index + 1).toFloat() / state.questions.size.toFloat() else 0f },
            modifier = Modifier
                .fillMaxWidth()
                .height(6.dp),
        )
        Surface(
            color = MaterialTheme.colorScheme.secondaryContainer,
            shape = RoundedCornerShape(8.dp),
        ) {
            Text(
                text = quizTypeLabel(question.type),
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSecondaryContainer,
            )
        }

        ElevatedCard(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(20.dp),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(20.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                when (question.type) {
                    QuizType.WORD_TO_MEANING -> {
                        Text(
                            text = question.prompt,
                            style = MaterialTheme.typography.headlineMedium,
                            fontWeight = FontWeight.Bold,
                            textAlign = TextAlign.Center,
                        )
                        if (question.word.phonetic.isNotBlank()) {
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = question.word.phonetic,
                                style = MaterialTheme.typography.titleMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        FilledTonalIconButton(onClick = { container.tts.speak(question.word.headword) }) {
                            Icon(Icons.Default.VolumeUp, contentDescription = "朗读单词")
                        }
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = "选择正确的中文释义",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    QuizType.MEANING_TO_WORD -> {
                        Text(
                            text = question.prompt,
                            style = MaterialTheme.typography.titleLarge,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = "选择对应的英文单词",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    QuizType.LISTENING -> {
                        FilledTonalIconButton(
                            onClick = { container.tts.speak(question.word.headword) },
                            modifier = Modifier.size(64.dp),
                        ) {
                            Icon(
                                Icons.Default.VolumeUp,
                                contentDescription = "播放发音",
                                modifier = Modifier.size(32.dp),
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = "点击播放发音，选择正确释义",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    QuizType.SPELLING -> {
                        Text(
                            text = question.prompt,
                            style = MaterialTheme.typography.titleLarge,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = "根据释义拼写英文单词",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(12.dp))
                        OutlinedTextField(
                            value = state.spellingInput,
                            onValueChange = onSpellingChange,
                            label = { Text("输入单词") },
                            singleLine = true,
                            enabled = !state.answered,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
                            modifier = Modifier.fillMaxWidth(),
                        )
                        if (!state.answered) {
                            Spacer(Modifier.height(8.dp))
                            Button(
                                onClick = onSubmitSpelling,
                                enabled = state.spellingInput.isNotBlank(),
                                modifier = Modifier.fillMaxWidth(),
                            ) { Text("提交") }
                        }
                    }
                }
            }
        }

        if (question.options.isNotEmpty()) {
            question.options.forEachIndexed { index, option ->
                val containerColor = when {
                    !state.answered -> MaterialTheme.colorScheme.surfaceVariant
                    index == question.correctIndex -> MaterialTheme.colorScheme.primaryContainer
                    index == state.selectedOption -> MaterialTheme.colorScheme.errorContainer
                    else -> MaterialTheme.colorScheme.surfaceVariant
                }
                val contentColor = when {
                    !state.answered -> MaterialTheme.colorScheme.onSurfaceVariant
                    index == question.correctIndex -> MaterialTheme.colorScheme.onPrimaryContainer
                    index == state.selectedOption -> MaterialTheme.colorScheme.onErrorContainer
                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                }
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(enabled = !state.answered) { onSelectOption(index) },
                    color = containerColor,
                    shape = RoundedCornerShape(12.dp),
                ) {
                    Text(
                        text = option,
                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
                        style = MaterialTheme.typography.bodyLarge,
                        color = contentColor,
                    )
                }
            }
        }

        if (state.answered) {
            Text(
                text = if (state.wasCorrect) {
                    "回答正确！"
                } else {
                    "回答错误，正确答案：${question.answerText}"
                },
                style = MaterialTheme.typography.titleSmall,
                color = if (state.wasCorrect) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error,
                fontWeight = FontWeight.Bold,
            )
            Button(
                onClick = onNext,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp),
            ) {
                Text(if (state.index == state.questions.lastIndex) "查看结果" else "下一题")
            }
        }
        Spacer(Modifier.height(8.dp))
    }
}

@Composable
private fun QuizResult(
    state: QuizViewModel.UiState,
    onRestart: () -> Unit,
    onExit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val total = state.questions.size
    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text("测验完成", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        Spacer(Modifier.height(16.dp))
        Text(
            text = "${Formatters.accuracy(state.correctCount, total)}%",
            style = MaterialTheme.typography.displayMedium,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.primary,
        )
        Text(
            text = "答对 ${state.correctCount} / $total 题",
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = "答题结果已计入今日统计，错题对应的单词会在复习时优先出现。",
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
            Text("再来一次")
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
