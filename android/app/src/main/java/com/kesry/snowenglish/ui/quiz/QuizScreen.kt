package com.kesry.snowenglish.ui.quiz

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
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
import androidx.compose.material.icons.filled.EditNote
import androidx.compose.material.icons.filled.Hearing
import androidx.compose.material.icons.filled.Quiz
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.Spellcheck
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
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.quiz.QuizMode
import com.kesry.snowenglish.domain.quiz.QuizQuestion
import com.kesry.snowenglish.domain.quiz.QuizType
import com.kesry.snowenglish.ui.LocalAppContainer
import com.kesry.snowenglish.ui.components.LoadingBox
import com.kesry.snowenglish.ui.components.MessageBox
import com.kesry.snowenglish.ui.components.SnowTopBar
import com.kesry.snowenglish.ui.containerViewModel
import com.kesry.snowenglish.util.Formatters

private data class ModeOption(
    val mode: QuizMode,
    val title: String,
    val description: String,
    val icon: ImageVector,
)

private val MODE_OPTIONS = listOf(
    ModeOption(QuizMode.CHOICE, "选择", "看词选义 / 看义选词，四选一", Icons.Default.Quiz),
    ModeOption(QuizMode.DICTATION, "默写", "看中文释义，写出英文单词", Icons.Default.Spellcheck),
    ModeOption(QuizMode.FILL_BLANK, "填写", "看例句填空，补全句中单词", Icons.Default.EditNote),
    ModeOption(QuizMode.MIXED, "综合", "选择 + 默写 + 填写混合出题", Icons.Default.Shuffle),
    ModeOption(QuizMode.LISTENING, "听力", "听发音，选择正确释义", Icons.Default.Hearing),
)

private fun quizModeLabel(mode: QuizMode?): String = when (mode) {
    QuizMode.CHOICE -> "选择"
    QuizMode.DICTATION -> "默写"
    QuizMode.FILL_BLANK -> "填写"
    QuizMode.MIXED -> "综合"
    QuizMode.LISTENING -> "听力"
    null -> "做题"
}

private fun quizTypeLabel(type: QuizType): String = when (type) {
    QuizType.WORD_TO_MEANING -> "看词选义"
    QuizType.MEANING_TO_WORD -> "看义选词"
    QuizType.SPELLING -> "默写"
    QuizType.FILL_BLANK -> "例句填空"
    QuizType.LISTENING -> "听力"
}

/** 做题页（A-06）：先选题型，再进行选择 / 默写 / 填写 / 听力 / 综合练习。 */
@Composable
fun QuizScreen(onExit: () -> Unit) {
    val viewModel: QuizViewModel = containerViewModel { QuizViewModel(it) }
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current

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
                title = quizModeLabel(state.mode),
                onBack = onExit,
                actions = {
                    if (state.mode != null && !state.loading && !state.empty && !state.finished) {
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
            state.mode == null -> QuizModePicker(
                onSelect = viewModel::start,
                modifier = Modifier.padding(padding),
            )
            state.loading -> LoadingBox(modifier = Modifier.padding(padding))
            state.empty -> MessageBox(
                title = "暂时无法开始",
                message = if (state.mode == QuizMode.CHOICE) {
                    "选择题需要至少 4 个带释义的单词。请先到「词库」下载词库包并学习几个单词，或换一种题型。"
                } else {
                    "当前没有可用单词。请先到「词库」下载词库包并学习几个单词，或换一种题型。"
                },
                actionLabel = "换一种题型",
                onAction = viewModel::chooseMode,
                modifier = Modifier.padding(padding),
            )
            state.finished -> QuizResult(
                state = state,
                onRestart = viewModel::restart,
                onChooseMode = viewModel::chooseMode,
                onExit = onExit,
                modifier = Modifier.padding(padding),
            )
            question != null -> QuizContent(
                state = state,
                question = question,
                container = container,
                onSelectOption = viewModel::selectOption,
                onInputChange = viewModel::onInputChange,
                onSubmitInput = viewModel::submitInput,
                onNext = viewModel::next,
                modifier = Modifier.padding(padding),
            )
        }
    }
}

@Composable
private fun QuizModePicker(
    onSelect: (QuizMode) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = "选择做题方式",
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Bold,
        )
        Text(
            text = "题目优先来自已学单词，每套最多 10 题；答错会计入统计并在复习时优先出现。",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        MODE_OPTIONS.forEach { option ->
            ElevatedCard(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { onSelect(option.mode) },
                shape = RoundedCornerShape(16.dp),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Surface(
                        color = MaterialTheme.colorScheme.secondaryContainer,
                        shape = RoundedCornerShape(12.dp),
                    ) {
                        Icon(
                            imageVector = option.icon,
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.onSecondaryContainer,
                            modifier = Modifier
                                .padding(10.dp)
                                .size(24.dp),
                        )
                    }
                    Spacer(Modifier.width(14.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = option.title,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = option.description,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
        Spacer(Modifier.height(8.dp))
    }
}

@Composable
private fun QuizContent(
    state: QuizViewModel.UiState,
    question: QuizQuestion,
    container: AppContainer,
    onSelectOption: (Int) -> Unit,
    onInputChange: (String) -> Unit,
    onSubmitInput: () -> Unit,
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
        if (state.notice != null) {
            Text(
                text = state.notice,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.tertiary,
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
                            text = question.hint,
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
                            text = question.hint,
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
                    QuizType.FILL_BLANK -> {
                        Text(
                            text = question.prompt,
                            style = MaterialTheme.typography.titleLarge,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = "提示：${question.hint}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(12.dp))
                        AnswerInput(state = state, onInputChange = onInputChange, onSubmitInput = onSubmitInput)
                    }
                    QuizType.SPELLING -> {
                        Text(
                            text = question.prompt,
                            style = MaterialTheme.typography.titleLarge,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = question.hint,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(12.dp))
                        AnswerInput(state = state, onInputChange = onInputChange, onSubmitInput = onSubmitInput)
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
private fun AnswerInput(
    state: QuizViewModel.UiState,
    onInputChange: (String) -> Unit,
    onSubmitInput: () -> Unit,
) {
    OutlinedTextField(
        value = state.input,
        onValueChange = onInputChange,
        label = { Text("输入单词") },
        singleLine = true,
        enabled = !state.answered,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
        modifier = Modifier.fillMaxWidth(),
    )
    if (!state.answered) {
        Spacer(Modifier.height(8.dp))
        Button(
            onClick = onSubmitInput,
            enabled = state.input.isNotBlank(),
            modifier = Modifier.fillMaxWidth(),
        ) { Text("提交") }
    }
}

@Composable
private fun QuizResult(
    state: QuizViewModel.UiState,
    onRestart: () -> Unit,
    onChooseMode: () -> Unit,
    onExit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val total = state.questions.size
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Top,
    ) {
        Text("练习完成", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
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

        if (state.wrongAnswers.isNotEmpty()) {
            Spacer(Modifier.height(20.dp))
            Text(
                text = "错题回顾",
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(8.dp))
            state.wrongAnswers.forEach { wrong ->
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 4.dp),
                    color = MaterialTheme.colorScheme.errorContainer,
                    shape = RoundedCornerShape(10.dp),
                ) {
                    Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
                        Text(
                            text = wrong.term,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onErrorContainer,
                        )
                        Text(
                            text = "正确答案：${wrong.answer}",
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onErrorContainer,
                        )
                    }
                }
            }
        }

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
        Spacer(Modifier.height(4.dp))
        TextButton(onClick = onChooseMode) { Text("换一种题型") }
        OutlinedButton(
            onClick = onExit,
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp),
        ) { Text("返回") }
    }
}
