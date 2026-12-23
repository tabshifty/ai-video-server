package com.chee.videos.feature.tv

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.chee.videos.core.model.TvCatalogWallItemDto
import com.chee.videos.core.repository.TvAvCardsQuery
import com.chee.videos.core.repository.VideoRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

internal const val AvPageSize = 24

internal data class TvAvCard(
    val id: String,
    val code: String,
    val actors: String,
    val summary: String,
    val poster: String?,
    val backdrop: String?,
    val date: String,
    val duration: Int,
    val quality: String,
    val progress: Int,
    val saved: Boolean?,
    val count: Int,
)

internal fun TvAvCard.coverFor(compact: Boolean): String? =
    if (compact) backdrop ?: poster else poster ?: backdrop

internal fun tvAvCard(item: TvCatalogWallItemDto) = TvAvCard(
    id = item.videoId?.trim().orEmpty().ifBlank { item.id },
    code = item.title.trim().ifBlank { "番号未知" },
    actors = item.actors?.trim().orEmpty().ifBlank { "演员未知" },
    summary = item.overview.orEmpty().trim().ifBlank { "暂无简介" },
    poster = item.posterUrl?.trim()?.takeIf { it.isNotEmpty() },
    backdrop = item.backdropUrl?.trim()?.takeIf { it.isNotEmpty() },
    date = item.releaseDate.orEmpty().replace('-', '.'),
    duration = item.duration,
    quality = item.quality.orEmpty(),
    progress = item.progressPercent.coerceIn(0, 99),
    count = item.videoCount,
    // 旧版海报墙只有 id，忽略新的查询参数，也不提供收藏状态。
    saved = item.favorited.takeUnless { item.videoId.isNullOrBlank() },
)

// 按整份结果的索引移动，跨页保留列，最后一行缺右卡时落在左卡。
internal fun tvAvMoveRow(index: Int, direction: Int, total: Int, columns: Int = 2): Int {
    val row = index / columns + direction
    if (row < 0 || row * columns >= total) return index
    return (row * columns + index % columns).coerceAtMost(total - 1)
}

internal enum class AvSort(val label: String, val field: String, val order: String) {
    New("最近添加", "added", "desc"), Old("最早添加", "added", "asc"),
    Release("最新发售", "release", "desc"), Earliest("最早发售", "release", "asc")
}

internal data class TvAvState(
    val query: TvAvCardsQuery = TvAvCardsQuery("", "", ""),
    val sort: AvSort = AvSort.New,
    val page: Int = 0,
    val fetching: Boolean = false,
    val retryPage: Int = 1,
    val focusRevision: Int = 0,
    val total: Int = 0,
    val items: List<TvAvCard> = emptyList(),
    val loading: Boolean = true,
    val error: String? = null,
    val focus: Int = 0,
    val legacy: Boolean = false,
) {
    val hasMore get() = page * AvPageSize < total
}

// 追加下一批时保留已有焦点和收藏状态。回看时只重新取当前批，后续批次按需重载。
internal fun TvAvState.mergePage(number: Int, cards: List<TvAvCard>, count: Int): TvAvState {
    val previousId = items.getOrNull(focus)?.id
    val combined = (items.take((number - 1) * AvPageSize) + cards).distinctBy { it.id }.take(count)
    val restored = combined.indexOfFirst { it.id == previousId }
    return copy(
        page = number, items = combined, total = count, loading = false, fetching = false, error = null,
        // 取消收藏或完成播放可能移除当前项，原焦点节点随之消失。
        focusRevision = if (previousId != null && restored < 0) focusRevision + 1 else focusRevision,
        focus = if (restored >= 0) restored else focus.coerceAtMost(combined.lastIndex.coerceAtLeast(0)),
    )
}

@HiltViewModel
internal class TvAvCatalogViewModel @Inject constructor(
    private val repository: VideoRepository,
    savedState: SavedStateHandle,
) : ViewModel() {
    private val kind = savedState.get<String>(TvCatalogWallKindArg).orEmpty()
    val directory = kind == AvDirectoryKind
    val collectionId = kind.takeIf { it.startsWith(AvMemberPrefix) }?.removePrefix(AvMemberPrefix)
    val title = savedState.get<String>(TvCatalogWallTitleArg).orEmpty().ifBlank { "AV 片库" }
    private val mutable = MutableStateFlow(TvAvState())
    val state = mutable.asStateFlow()
    private var request: Job? = null
    private var saving = false

    init { load(1) }

    fun focus(index: Int) = mutable.update { it.copy(focus = index) }

    fun change(query: TvAvCardsQuery = state.value.query, sort: AvSort = state.value.sort) {
        mutable.value = TvAvState(query = query, sort = sort, legacy = state.value.legacy)
        load(1)
    }

    fun refresh() = load(state.value.focus / AvPageSize + 1)
    fun retry() {
        // 有内容时底部重试按钮随请求开始消失，将焦点送回影片。
        if (state.value.items.isNotEmpty()) mutable.update { it.copy(focusRevision = it.focusRevision + 1) }
        load(state.value.retryPage)
    }

    fun more() {
        val current = state.value
        if (current.hasMore && !current.fetching && current.error == null) load(current.page + 1)
    }

    private fun load(number: Int) {
        request?.cancel()
        val target = state.value
        mutable.value = target.copy(fetching = true, retryPage = number, error = null)
        request = viewModelScope.launch {
            val result = repository.fetchTvCatalogWall(
                "av", number, AvPageSize, target.sort.field, target.sort.order,
                target.query.takeUnless { directory }, collectionId, directory,
            )
            ensureActive()
            result.onSuccess { payload ->
                val cards = payload.items.map(::tvAvCard)
                if (cards.isEmpty() && number > 1) {
                    val last = ((payload.totalCount + AvPageSize - 1) / AvPageSize).coerceAtLeast(1)
                    load(minOf(number - 1, last))
                    return@onSuccess
                }
                val legacy = !directory && cards.isNotEmpty() && cards.all { it.saved == null }
                mutable.update { current ->
                    current.mergePage(number, cards, payload.totalCount).copy(
                        legacy = legacy,
                        query = if (legacy) TvAvCardsQuery("", "", "") else current.query,
                    )
                }
            }.onFailure {
                mutable.update { it.copy(loading = false, fetching = false, error = "加载失败，请重试") }
            }
        }
    }

    fun toggle(id: String, feedback: (String) -> Unit) {
        if (saving) return
        saving = true
        viewModelScope.launch {
            try {
                repository.toggleFavorite(id).onSuccess { result ->
                    if (state.value.query.tab == "favorites" && !result.enabled) refresh()
                    else mutable.update { s ->
                        s.copy(items = s.items.map { if (it.id == id) it.copy(saved = result.enabled) else it })
                    }
                    feedback(if (result.enabled) "已加入收藏" else "已取消收藏")
                }.onFailure { feedback("收藏操作失败，请重试") }
            } finally {
                saving = false
            }
        }
    }
}
