package com.chee.videos.feature.tv

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.chee.videos.core.model.*
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

data class TvDramaCatalogState(
    val items: List<TvDramaCard> = emptyList(),
    val loading: Boolean = false,
    val hasMore: Boolean = true,
    val error: String? = null,
)

@HiltViewModel
class TvDramaCatalogViewModel @Inject constructor(private val repository: TvDramaStore) : ViewModel() {
    private val state = MutableStateFlow(TvDramaCatalogState())
    val uiState = state.asStateFlow()
    private var page = 1
    private var retryRefresh = false
    init { loadMore() }
    internal suspend fun preview(id: String) = repository.detail(id).getOrNull()?.takeIf { it.id == id }

    fun refresh() {
        if (!state.value.loading) requestPage(reset = true)
    }
    fun loadMore() {
        if (state.value.loading) return
        if (retryRefresh) { requestPage(reset = true); return }
        if (state.value.hasMore) requestPage(reset = false)
    }
    private fun requestPage(reset: Boolean) {
        state.value = state.value.copy(loading = true, error = null)
        viewModelScope.launch {
            repository.catalog(if (reset) 1 else page).onSuccess { result ->
                val items = ((if (reset) emptyList() else state.value.items) + result.items).distinctBy { it.id }
                state.value = state.value.copy(items = items, loading = false,
                    hasMore = result.items.isNotEmpty() && items.size < result.total)
                page = if (reset) 2 else page + 1
                retryRefresh = false
            }.onFailure {
                retryRefresh = reset
                state.value = state.value.copy(loading = false, error = "短剧加载失败，请重试")
            }
        }
    }
}

data class TvDramaPlaybackState(
    val detail: TvDramaDetail? = null,
    val index: Int = 0,
    val startMs: Long = 0,
    val attempt: Long = 0,
    val retries: Int = 0,
    val loading: Boolean = true,
    val error: String? = null,
    val removed: Boolean = false,
    val direction: Int = 1,
) {
    val episode: TvDramaEpisode? get() = detail?.episodes?.getOrNull(index)
}

internal fun dramaSeekTarget(positionMs: Long, durationMs: Long, forward: Boolean): Long =
    (positionMs + if (forward) 5_000L else -5_000L).coerceIn(0L, durationMs.coerceAtLeast(0L))

@HiltViewModel
class TvDramaPlayerViewModel @Inject constructor(
    savedState: SavedStateHandle,
    private val repository: TvDramaStore,
) : ViewModel() {
    private val requestedEpisode = savedState.get<String>(TvDramaEpisodeArg)?.takeIf { it.isNotBlank() }
    private val dramaId: String = checkNotNull(savedState[TvDramaIdArg])
    private val state = MutableStateFlow(TvDramaPlaybackState())
    val uiState = state.asStateFlow()
    private var request = 0L
    private var account: String? = null
    init { load() }

    private fun load(retryPositionMs: Long? = null) {
        val generation = ++request
        val previous = state.value.episode?.videoId
        state.value = state.value.copy(loading = true, error = null)
        viewModelScope.launch {
            if (account == null) account = repository.accountKey()
            repository.detail(dramaId).onSuccess { detail ->
                if (generation != request) return@onSuccess
                val selectedId = if (retryPositionMs != null) previous else requestedEpisode ?: detail.resumeVideoId
                val selected = detail.episodes.indexOfFirst { it.videoId == selectedId }
                if (detail.episodes.isEmpty() || ((retryPositionMs != null || requestedEpisode != null) && selected < 0)) {
                    state.value = state.value.copy(loading = false, removed = true)
                } else {
                    state.value = state.value.copy(detail = detail, index = selected.coerceAtLeast(0),
                        startMs = retryPositionMs ?: if (requestedEpisode == null && selected >= 0) {
                            detail.resumeSeconds.coerceAtLeast(0) * 1_000L
                        } else 0L,
                        retries = if (retryPositionMs == null) 0 else state.value.retries + 1,
                        attempt = state.value.attempt + 1, loading = false, error = null)
                }
            }.onFailure {
                if (generation != request) return@onFailure
                state.value = state.value.copy(loading = false, error = "短剧加载失败，按确定键重试",
                    removed = (it as? AppException)?.code == 404)
            }
        }
    }

    fun retry(positionMs: Long) = load(positionMs.takeIf { state.value.episode != null })

    fun select(index: Int): Boolean {
        val current = state.value
        if (current.loading || index !in (current.detail?.episodes?.indices ?: IntRange.EMPTY)) return false
        ++request
        state.value = current.copy(index = index, startMs = 0, attempt = current.attempt + 1, retries = 0,
            error = null, direction = if (index >= current.index) 1 else -1)
        return true
    }

    fun record(videoId: String, positionMs: Long, completed: Boolean) {
        val key = account ?: return
        if (videoId.isBlank()) return
        repository.save(key, dramaId, TvDramaProgress(videoId, (positionMs.coerceAtLeast(0) / 1_000).toInt(), completed))
    }
}
