package com.kesry.snowenglish.ui.knowledge

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kesry.snowenglish.data.remote.KnowledgeImportDto
import com.kesry.snowenglish.data.remote.KnowledgeSentenceDto
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.domain.knowledge.KnowledgeFormat
import com.kesry.snowenglish.domain.model.PackInfo
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

private const val LIST_PAGE_SIZE = 50
private const val SENTENCE_PAGE_SIZE = 20

/** 计算下一页游标：服务端返回空或与本次请求相同则视为没有更多。 */
private fun nextCursorOf(next: String, sent: String?): String =
    if (next.isBlank() || next == sent) "" else next

/**
 * 知识资料列表（在线接口）：已发布导入 + 本地词库包下载状态。
 * 下载单词复用 ContentRepository.downloadPack(packCode)，把单词缓存到 Room 供离线学习。
 */
class KnowledgeListViewModel(private val container: AppContainer) : ViewModel() {
    data class UiState(
        val items: List<KnowledgeImportDto> = emptyList(),
        /** 本地词库包（code → PackInfo），用于展示导入包是否已下载/可更新。 */
        val packs: Map<String, PackInfo> = emptyMap(),
        val loading: Boolean = true,
        val refreshing: Boolean = false,
        val loadingMore: Boolean = false,
        val downloadingId: Long? = null,
        val message: String? = null,
        val error: String? = null,
        val nextCursor: String = "",
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            container.contentRepository.observePacks().collect { packs ->
                _uiState.update { state -> state.copy(packs = packs.associateBy { pack -> pack.code }) }
            }
        }
        refresh()
    }

    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.refreshing) return@launch
            _uiState.update { it.copy(refreshing = true, error = null) }
            // 顺带刷新内容清单：让本地 pack 记录包含已发布的导入包，下载后才能记录已下载版本。
            container.contentRepository.refreshManifest()
            when (val result = container.knowledgeRepository.listPublished(limit = LIST_PAGE_SIZE)) {
                is AppResult.Success -> _uiState.update { state ->
                    state.copy(
                        items = result.data.items,
                        nextCursor = nextCursorOf(result.data.nextCursor, sent = null),
                        loading = false,
                        refreshing = false,
                        error = null,
                    )
                }
                is AppResult.Failure -> _uiState.update { state ->
                    state.copy(loading = false, refreshing = false, error = result.message)
                }
            }
        }
    }

    fun loadMore() {
        viewModelScope.launch {
            val state = _uiState.value
            if (state.loading || state.refreshing || state.loadingMore || state.nextCursor.isBlank()) return@launch
            _uiState.update { it.copy(loadingMore = true, error = null) }
            when (
                val result = container.knowledgeRepository.listPublished(
                    cursor = state.nextCursor,
                    limit = LIST_PAGE_SIZE,
                )
            ) {
                is AppResult.Success -> _uiState.update { current ->
                    val known = current.items.map { item -> item.id }.toSet()
                    current.copy(
                        items = current.items + result.data.items.filter { item -> item.id !in known },
                        nextCursor = nextCursorOf(result.data.nextCursor, sent = state.nextCursor),
                        loadingMore = false,
                    )
                }
                is AppResult.Failure -> _uiState.update { current ->
                    current.copy(loadingMore = false, error = result.message)
                }
            }
        }
    }

    /** 下载资料对应的词库包到 Room（可离线学习/复习/做题）。 */
    fun download(item: KnowledgeImportDto) {
        viewModelScope.launch {
            if (_uiState.value.downloadingId != null) return@launch
            val code = KnowledgeFormat.packCodeOf(item.id, item.packCode)
            _uiState.update { it.copy(downloadingId = item.id, message = null, error = null) }
            // 确保本地已有该词库包记录（刷新失败不阻塞下载；下载接口本身也会给出网络错误）。
            container.contentRepository.refreshManifest()
            when (val result = container.contentRepository.downloadPack(code)) {
                is AppResult.Success -> {
                    _uiState.update { state ->
                        state.copy(
                            downloadingId = null,
                            message = "已下载「${item.title.ifBlank { "资料" }}」的 ${result.data} 个单词，可在词库/学习中离线使用",
                        )
                    }
                    // 首次使用且还没有当前学习包时，自动设为当前学习包，下载后即可直接学习。
                    if (container.prefs.current().currentPack.isBlank()) {
                        container.contentRepository.selectPack(code)
                    }
                }
                is AppResult.Failure -> _uiState.update { state ->
                    state.copy(downloadingId = null, error = "下载失败：${result.message}")
                }
            }
        }
    }
}

/**
 * 知识资料详情（在线接口）：按 全部/短句/长句/长难句 筛选，分页加载句子。
 */
class KnowledgeDetailViewModel(
    private val container: AppContainer,
    private val importId: Long,
    title: String = "",
) : ViewModel() {
    data class UiState(
        val title: String = "",
        /** "" = 全部；short/long/hard 为对应分类。 */
        val kind: String = "",
        val sentences: List<KnowledgeSentenceDto> = emptyList(),
        val loading: Boolean = true,
        val loadingMore: Boolean = false,
        val error: String? = null,
        val nextCursor: String = "",
    )

    private val _uiState = MutableStateFlow(UiState(title = title))
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    init {
        load(reset = true)
    }

    fun selectKind(kind: String) {
        if (_uiState.value.kind == kind) return
        _uiState.update { it.copy(kind = kind) }
        load(reset = true)
    }

    /** 重试：首次加载失败时重新加载；加载更多失败时只重试下一页。 */
    fun retry() {
        if (_uiState.value.sentences.isEmpty()) load(reset = true) else load(reset = false)
    }

    fun loadMore() = load(reset = false)

    private fun load(reset: Boolean) {
        val state = _uiState.value
        if (!reset && (state.loading || state.loadingMore || state.nextCursor.isBlank())) return
        loadJob?.cancel()
        val kind = state.kind
        if (reset) {
            _uiState.update {
                it.copy(loading = true, loadingMore = false, error = null, sentences = emptyList(), nextCursor = "")
            }
            loadJob = viewModelScope.launch { fetch(kind, cursor = null, reset = true) }
        } else {
            _uiState.update { it.copy(loadingMore = true, error = null) }
            loadJob = viewModelScope.launch { fetch(kind, cursor = state.nextCursor, reset = false) }
        }
    }

    private suspend fun fetch(kind: String, cursor: String?, reset: Boolean) {
        val result = container.knowledgeRepository.sentences(
            importId = importId,
            kind = kind.ifBlank { null },
            cursor = cursor,
            limit = SENTENCE_PAGE_SIZE,
        )
        when (result) {
            is AppResult.Success -> _uiState.update { state ->
                // 筛选已切换：丢弃旧分类的迟到结果。
                if (state.kind != kind) return@update state
                val incoming = result.data.items
                val merged = if (reset) {
                    incoming
                } else {
                    val known = state.sentences.map { it.id }.toSet()
                    state.sentences + incoming.filter { it.id !in known }
                }
                state.copy(
                    sentences = merged,
                    nextCursor = nextCursorOf(result.data.nextCursor, sent = cursor),
                    loading = false,
                    loadingMore = false,
                    error = null,
                )
            }
            is AppResult.Failure -> _uiState.update { state ->
                if (state.kind != kind) return@update state
                state.copy(loading = false, loadingMore = false, error = result.message)
            }
        }
    }
}
