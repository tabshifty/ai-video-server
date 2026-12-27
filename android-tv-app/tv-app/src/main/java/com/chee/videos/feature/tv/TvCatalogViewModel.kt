package com.chee.videos.feature.tv

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.chee.videos.core.model.TvHomeVideoDto
import com.chee.videos.core.model.TvSearchResultDto
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TvCatalogUiState(
    val loading: Boolean = true,
    val selectedMenu: TvHomeMenuItem = TvHomeMenuItem.defaultSelected(),
    val query: String = "",
    val kind: String = "movie",
    val baseUrl: String = "",
    val featured: TvHomeShelfItemUiModel? = null,
    val recentWatching: List<TvHomeShelfItemUiModel> = emptyList(),
    val recentUpdates: List<TvHomeShelfItemUiModel> = emptyList(),
    val continueWatching: TvContinueWatchingUiModel? = null,
    val movies: List<TvHomeShelfItemUiModel> = emptyList(),
    val av: List<TvHomeShelfItemUiModel> = emptyList(),
    val searchResults: List<TvSearchResultUiModel> = emptyList(),
    val searchLoading: Boolean = false,
    val smartShortFeed: Boolean = true,
    val shortFeedSettingError: String? = null,
    val tvSeekStepSeconds: Int = TvPlaybackSeekStepSetting.defaultSeconds,
    val errorMessage: String? = null,
)

@HiltViewModel
class TvCatalogViewModel @Inject constructor(
    private val repository: TvRepository,
) : ViewModel() {
    private var requestVersion = 0
    private var searchJob: Job? = null
    private val _uiState = MutableStateFlow(TvCatalogUiState())
    val uiState: StateFlow<TvCatalogUiState> = _uiState.asStateFlow()

    init {
        loadHome()
    }

    internal suspend fun toggleMovieFavorite(id: String) = repository.toggleVideoFavorite(id)

    // 首页比播放器存活更久。串行上报，避免退出时的进度被较早的周期上报覆盖。
    private var movieWrite: Job? = null

    internal fun reportMovieProgress(id: String, progress: TvWatchProgress) {
        val previous = movieWrite
        movieWrite = viewModelScope.launch {
            previous?.join()
            repository.reportHistory(id, progress.watchSeconds, progress.inCompletionWindow)
        }
    }

    internal suspend fun resumeMovies(): List<TvHomeShelfItemUiModel>? {
        movieWrite?.join()
        return repository.fetchHomeHistory()?.let(::movieResumeCards)
    }

    internal suspend fun enrichMovie(movie: TvHomeShelfItemUiModel) =
        repository.fetchHomeDetail(movie.playbackId)?.let(movie::withMovieDetail) ?: movie

    fun selectMenu(menuItem: TvHomeMenuItem) {
        if (menuItem == _uiState.value.selectedMenu) return
        when {
            menuItem.isContentKind -> {
                _uiState.update { it.copy(selectedMenu = menuItem) }
                loadHome(menuItem.homeKind)
            }
            menuItem == TvHomeMenuItem.Search -> {
                invalidateCatalogRequests()
                _uiState.update {
                    it.copy(
                        loading = false,
                        selectedMenu = TvHomeMenuItem.Search,
                        query = "",
                        searchResults = emptyList(),
                        searchLoading = false,
                        errorMessage = null,
                    )
                }
            }
            menuItem == TvHomeMenuItem.Settings -> {
                invalidateCatalogRequests()
                _uiState.update {
                    it.copy(
                        loading = false,
                        selectedMenu = TvHomeMenuItem.Settings,
                        query = "",
                        searchResults = emptyList(),
                        searchLoading = false,
                        errorMessage = null,
                    )
                }
                loadTvPlaybackSettings()
            }
            menuItem == TvHomeMenuItem.Drama || menuItem == TvHomeMenuItem.Series -> {
                invalidateCatalogRequests()
                _uiState.update { it.copy(selectedMenu = menuItem, loading = false, errorMessage = null) }
            }
            menuItem == TvHomeMenuItem.Shorts -> {
                openShortFeed()
            }
        }
    }

    fun openShortFeed() {
        invalidateCatalogRequests()
        _uiState.update {
            it.copy(
                loading = false,
                query = "",
                searchResults = emptyList(),
                searchLoading = false,
                errorMessage = null,
            )
        }
    }

    fun selectSmartShortFeed(enabled: Boolean) {
        viewModelScope.launch {
            try {
                repository.saveSmartShortFeed(enabled)
                _uiState.update { it.copy(smartShortFeed = enabled, shortFeedSettingError = null) }
            } catch (_: java.io.IOException) {
                _uiState.update { it.copy(shortFeedSettingError = "短视频设置保存失败，请重试") }
            }
        }
    }

    fun selectTvSeekStepSeconds(seconds: Int) {
        val normalized = TvPlaybackSeekStepSetting.normalize(seconds)
        _uiState.update { it.copy(tvSeekStepSeconds = normalized) }
        viewModelScope.launch {
            repository.saveTvSeekStepSeconds(normalized)
        }
    }

    fun updateQuery(query: String) {
        _uiState.update { it.copy(query = query, selectedMenu = TvHomeMenuItem.Search) }
        if (query.isBlank()) {
            searchJob?.cancel()
            searchJob = null
            invalidateCatalogRequests()
            _uiState.update {
                it.copy(
                    loading = false,
                    searchLoading = false,
                    searchResults = emptyList(),
                    errorMessage = null,
                )
            }
        } else {
            scheduleSearch(query)
        }
    }

    fun retry() {
        val state = _uiState.value
        if (state.selectedMenu == TvHomeMenuItem.Search && state.query.isNotBlank()) {
            loadSearch(state.query)
        } else {
            loadHome(state.kind)
        }
    }

    private fun loadHome(kind: String = _uiState.value.selectedMenu.homeKind.ifBlank { "movie" }) {
        val versionAtRequest = nextCatalogRequestVersion()
        val normalizedKind = normalizeTvHomeKind(kind)
        viewModelScope.launch {
            val baseUrl = repository.readActiveBaseUrl().orEmpty()
            if (versionAtRequest != requestVersion) {
                return@launch
            }
            _uiState.update {
                it.copy(
                    loading = true,
                    kind = normalizedKind,
                    baseUrl = baseUrl,
                    errorMessage = null,
                    searchResults = emptyList(),
                    searchLoading = false,
                )
            }
            repository.fetchHome(kind = normalizedKind)
                .onSuccess { payload ->
                    if (versionAtRequest != requestVersion) {
                        return@onSuccess
                    }
                    val recentUpdates = coerceListOrEmpty<TvHomeVideoDto>(payload.recentUpdates).map(::tvHomeVideoToUiModel)
                    val typedRecentWatching = coerceListOrEmpty<TvHomeVideoDto>(payload.recentWatching).map(::tvHomeVideoToUiModel)
                    val featured = payload.featured?.let(::tvHomeVideoToUiModel)
                    _uiState.update {
                        it.copy(
                            loading = false,
                            baseUrl = baseUrl,
                            kind = normalizeTvHomeKind(payload.kind),
                            featured = featured,
                            recentWatching = typedRecentWatching,
                            recentUpdates = recentUpdates,
                            continueWatching = payload.continueWatching?.let(::tvContinueWatchingToUiModel),
                            movies = coerceListOrEmpty<TvHomeVideoDto>(payload.movies).map(::tvHomeVideoToUiModel),
                            av = coerceListOrEmpty<TvHomeVideoDto>(payload.av).map(::tvHomeVideoToUiModel),
                            searchResults = emptyList(),
                            searchLoading = false,
                            errorMessage = null,
                        )
                    }
                }
                .onFailure { error ->
                    if (versionAtRequest != requestVersion) {
                        return@onFailure
                    }
                    _uiState.update {
                        it.copy(
                            loading = false,
                            baseUrl = baseUrl,
                            featured = null,
                            recentWatching = emptyList(),
                            recentUpdates = emptyList(),
                            continueWatching = null,
                            movies = emptyList(),
                            av = emptyList(),
                            searchResults = emptyList(),
                            searchLoading = false,
                            errorMessage = error.message ?: "TV 首页加载失败",
                        )
                    }
                }
        }
    }

    private fun scheduleSearch(query: String) {
        searchJob?.cancel()
        val versionAtSchedule = nextCatalogRequestVersion()
        _uiState.update {
            it.copy(
                loading = false,
                searchLoading = true,
                errorMessage = null,
            )
        }
        searchJob = viewModelScope.launch {
            delay(TvSearchInputDebounceMillis)
            if (versionAtSchedule != requestVersion) {
                return@launch
            }
            loadSearch(query, versionAtSchedule)
        }
    }

    private fun loadSearch(query: String) {
        searchJob?.cancel()
        searchJob = null
        val versionAtRequest = nextCatalogRequestVersion()
        loadSearch(query, versionAtRequest)
    }

    private fun loadSearch(query: String, versionAtRequest: Int) {
        viewModelScope.launch {
            val baseUrl = repository.readActiveBaseUrl().orEmpty()
            if (versionAtRequest != requestVersion) {
                return@launch
            }
            _uiState.update {
                it.copy(
                    loading = false,
                    searchLoading = true,
                    baseUrl = baseUrl,
                    errorMessage = null,
                )
            }
            repository.fetchSearch(query)
                .onSuccess { payload ->
                    if (versionAtRequest != requestVersion) {
                        return@onSuccess
                    }
                    _uiState.update {
                        it.copy(
                            loading = false,
                            searchLoading = false,
                            baseUrl = baseUrl,
                            continueWatching = null,
                            searchResults = coerceListOrEmpty<TvSearchResultDto>(payload.items).map(::tvSearchResultToUiModel),
                            errorMessage = null,
                        )
                    }
                }
                .onFailure { error ->
                    if (versionAtRequest != requestVersion) {
                        return@onFailure
                    }
                    _uiState.update {
                        it.copy(
                            loading = false,
                            searchLoading = false,
                            baseUrl = baseUrl,
                            searchResults = emptyList(),
                            errorMessage = error.message ?: "TV 搜索失败",
                        )
                    }
                }
        }
    }

    private fun nextCatalogRequestVersion(): Int {
        requestVersion += 1
        return requestVersion
    }

    private fun invalidateCatalogRequests() {
        searchJob?.cancel()
        searchJob = null
        requestVersion += 1
    }

    private fun loadTvPlaybackSettings() {
        viewModelScope.launch {
            try {
                val stepSeconds = TvPlaybackSeekStepSetting.normalize(repository.readTvSeekStepSeconds())
                val smart = repository.readSmartShortFeed()
                _uiState.update { it.copy(tvSeekStepSeconds = stepSeconds, smartShortFeed = smart, shortFeedSettingError = null) }
            } catch (_: java.io.IOException) {
                _uiState.update { it.copy(shortFeedSettingError = "播放设置读取失败，请重新进入设置") }
            }
        }
    }

    private companion object {
        const val TvSearchInputDebounceMillis = 300L
    }
}
