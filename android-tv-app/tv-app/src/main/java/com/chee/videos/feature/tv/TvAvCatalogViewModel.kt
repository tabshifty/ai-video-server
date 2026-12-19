package com.chee.videos.feature.tv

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

internal const val AvPageSize = 4

internal data class TvAvCard(
    val id: String,
    val code: String,
    val actors: String,
    val summary: String,
    val poster: String?,
    val date: String,
    val duration: Int,
    val quality: String,
    val progress: Int,
    val saved: Boolean?,
)

internal fun tvAvCard(item: TvCatalogWallItemDto) = TvAvCard(
    id = item.videoId?.trim().orEmpty().ifBlank { item.id },
    code = item.title.trim().ifBlank { "番号未知" },
    actors = item.actors?.trim().orEmpty().ifBlank { "演员未知" },
    summary = item.overview.orEmpty().trim().ifBlank { "暂无简介" },
    poster = item.posterUrl?.trim()?.takeIf { it.isNotEmpty() },
    date = item.releaseDate.orEmpty().replace('-', '.'),
    duration = item.duration,
    quality = item.quality.orEmpty(),
    progress = item.progressPercent.coerceIn(0, 99),
    // 旧版海报墙只有 id，忽略新的查询参数，也不提供收藏状态。
    saved = item.favorited.takeUnless { item.videoId.isNullOrBlank() },
)

// 按整份结果的索引移动，跨页保留列，最后一行缺右卡时落在左卡。
internal fun tvAvMoveRow(index: Int, direction: Int, total: Int): Int {
    val row = index / 2 + direction
    if (row < 0 || row * 2 >= total) return index
    return (row * 2 + index % 2).coerceAtMost(total - 1)
}

internal enum class AvSort(val label: String, val field: String, val order: String) {
    New("最近添加", "added", "desc"), Old("最早添加", "added", "asc"),
    Release("最新发售", "release", "desc"), Earliest("最早发售", "release", "asc")
}

internal data class TvAvState(
    val query: TvAvCardsQuery = TvAvCardsQuery("", "", ""),
    val sort: AvSort = AvSort.New,
    val page: Int = 1,
    val total: Int = 0,
    val items: List<TvAvCard> = emptyList(),
    val loading: Boolean = true,
    val error: String? = null,
    val focus: Int = 0,
    val legacy: Boolean = false,
) {
    val pages get() = (total + AvPageSize - 1) / AvPageSize
}

@HiltViewModel
internal class TvAvCatalogViewModel @Inject constructor(private val repository: VideoRepository) : ViewModel() {
    private val mutable = MutableStateFlow(TvAvState())
    val state = mutable.asStateFlow()
    private var request: Job? = null
    private var saving = false

    init { reload() }

    fun focus(index: Int) = mutable.update { it.copy(focus = index) }
    fun change(query: TvAvCardsQuery = state.value.query, sort: AvSort = state.value.sort) {
        load(TvAvState(query = query, sort = sort, legacy = state.value.legacy))
    }

    fun reload() = load(state.value)

    fun go(page: Int, focus: Int = 0) {
        if (page in 1..state.value.pages) load(state.value.copy(page = page, focus = focus))
    }

    private fun load(target: TvAvState) {
        request?.cancel()
        mutable.value = target.copy(loading = true, error = null, items = emptyList())
        request = viewModelScope.launch {
            val result = repository.fetchTvCatalogWall(
                "av", target.page, AvPageSize, target.sort.field, target.sort.order, target.query,
            )
            ensureActive()
            result.onSuccess { payload ->
                val cards = payload.items.map(::tvAvCard)
                val legacy = cards.isNotEmpty() && cards.all { it.saved == null }
                if (cards.isEmpty() && target.page > 1) {
                    // 取消最后一项收藏或播放结束后，旧页可能已不存在。
                    val last = ((payload.totalCount + AvPageSize - 1) / AvPageSize).coerceAtLeast(1)
                    load(target.copy(page = minOf(target.page - 1, last), focus = 0))
                    return@onSuccess
                }
                mutable.value = target.copy(
                    legacy = legacy,
                    query = if (legacy) TvAvCardsQuery("", "", "") else target.query,
                    items = cards, total = payload.totalCount, loading = false, error = null,
                    focus = target.focus.coerceAtMost(cards.lastIndex.coerceAtLeast(0)),
                )
            }.onFailure {
                mutable.update { it.copy(loading = false, error = "片库加载失败，请重试") }
            }
        }
    }

    fun toggle(id: String, feedback: (String) -> Unit) {
        if (saving) return
        saving = true
        viewModelScope.launch {
            try {
                repository.toggleFavorite(id).onSuccess { result ->
                    if (state.value.query.tab == "favorites" && !result.enabled) reload()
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
