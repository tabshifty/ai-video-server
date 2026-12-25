package com.chee.videos.feature.tv

import com.chee.videos.core.model.FeedVideoDto
import com.chee.videos.core.model.SubtitleTrackDto
import com.chee.videos.core.model.TvCatalogWallItemDto
import com.chee.videos.core.model.TvCatalogWallPayload
import com.chee.videos.core.model.TvContinueWatchingDto
import com.chee.videos.core.model.TvHomePayload
import com.chee.videos.core.model.TvHomeVideoDto
import com.chee.videos.core.model.TvRemoteSessionDto
import com.chee.videos.core.model.TvSearchPayload
import com.chee.videos.core.model.TvSearchResultDto
import com.chee.videos.core.model.TvTrackPreference
import kotlinx.coroutines.CompletableDeferred

typealias MainDispatcherRule = com.chee.videos.core.testing.MainDispatcherRule

class FakeTvRepository(
    private val baseUrl: String = "https://example.com",
    private val homePayload: TvHomePayload = TvHomePayload(),
    private val homePayloads: Map<String, TvHomePayload> = emptyMap(),
    private val searchPayload: TvSearchPayload = TvSearchPayload(),
    private val shortFeedItems: List<FeedVideoDto> = emptyList(),
    private val shortFeedPages: List<List<FeedVideoDto>> = emptyList(),
    private val posterWallPages: List<TvCatalogWallPayload> = emptyList(),
    private val homeError: Throwable? = null,
    private val sourceUrlError: Throwable? = null,
    private var tvSeekStepSeconds: Int = 10,
    subtitlePreference: TvTrackPreference? = null,
    audioPreference: TvTrackPreference? = null,
) : TvRepository {
    private var storedSubtitlePreference = subtitlePreference
    private var storedAudioPreference = audioPreference
    val historyReports = mutableListOf<TvHistoryReport>()
    val homeRequests = mutableListOf<TvHomeRequest>()
    val searchRequests = mutableListOf<TvSearchRequest>()
    val shortFeedRequests = mutableListOf<TvShortFeedRequest>()
    val posterWallRequests = mutableListOf<TvPosterWallRequest>()
    val sourceUrlRequests = mutableListOf<TvSourceUrlRequest>()
    var currentRemoteSession: TvRemoteSessionDto? = null
    private var shortFeedRequestIndex = 0

    override suspend fun fetchHomeHistory() = null
    override suspend fun toggleVideoLike(videoId: String) = Result.success(true)
    override suspend fun toggleVideoFavorite(videoId: String) = Result.success(true)
    override suspend fun fetchHomeDetail(videoId: String) = null

    override suspend fun fetchHome(kind: String, query: String, page: Int, pageSize: Int): Result<TvHomePayload> {
        homeRequests += TvHomeRequest(kind = kind, query = query, page = page, pageSize = pageSize)
        homeError?.let { return Result.failure(it) }
        return Result.success(homePayloads[kind] ?: homePayload)
    }

    override suspend fun fetchSearch(query: String, page: Int, pageSize: Int): Result<TvSearchPayload> {
        searchRequests += TvSearchRequest(query = query, page = page, pageSize = pageSize)
        homeError?.let { return Result.failure(it) }
        return Result.success(searchPayload)
    }

    override suspend fun fetchCatalogWall(
        kind: String,
        page: Int,
        pageSize: Int,
        sortBy: String,
        sortOrder: String,
    ): Result<TvCatalogWallPayload> {
        posterWallRequests += TvPosterWallRequest(
            kind = kind,
            page = page,
            pageSize = pageSize,
            sortBy = sortBy,
            sortOrder = sortOrder,
        )
        homeError?.let { return Result.failure(it) }
        val payload = posterWallPages.firstOrNull { it.page == page }
            ?: TvCatalogWallPayload(page = page, pageSize = pageSize)
        return Result.success(payload)
    }

    override suspend fun fetchShortFeed(pageSize: Int, excludeIds: List<String>): Result<List<FeedVideoDto>> {
        shortFeedRequests += TvShortFeedRequest(pageSize = pageSize, excludeIds = excludeIds)
        homeError?.let { return Result.failure(it) }
        val response = shortFeedPages.getOrNull(shortFeedRequestIndex) ?: shortFeedItems
        shortFeedRequestIndex += 1
        return Result.success(response.take(pageSize))
    }

    override suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> =
        currentRemoteSession?.takeIf { it.sessionId == sessionId }
            ?.let { Result.success(it) }
            ?: Result.failure(IllegalStateException("missing tv remote session"))

    override suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String?): Result<TvRemoteSessionDto?> =
        Result.success(currentRemoteSession?.takeIf { it.deviceId == deviceId && it.status == "active" })

    override suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun endTvRemoteSession(sessionId: String, endedReason: String): Result<Unit> =
        Result.success(Unit)

    override suspend fun readActiveBaseUrl(): String = baseUrl

    override suspend fun buildSourceUrl(videoId: String, profile: String?): String {
        sourceUrlRequests += TvSourceUrlRequest(videoId = videoId, profile = profile)
        sourceUrlError?.let { throw it }
        return "https://example.com/$videoId.m3u8"
    }

    override suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) {
        historyReports += TvHistoryReport(videoId, watchSeconds, completed)
    }

    override suspend fun readTvSubtitlePreference(): TvTrackPreference? = storedSubtitlePreference

    override suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?) {
        storedSubtitlePreference = preference
    }

    override suspend fun readTvAudioPreference(): TvTrackPreference? = storedAudioPreference

    override suspend fun saveTvAudioPreference(preference: TvTrackPreference?) {
        storedAudioPreference = preference
    }

    private var smartShortFeed = true
    override suspend fun readSmartShortFeed() = smartShortFeed
    override suspend fun saveSmartShortFeed(enabled: Boolean) { smartShortFeed = enabled }

    override suspend fun readTvSeekStepSeconds(): Int = tvSeekStepSeconds

    override suspend fun saveTvSeekStepSeconds(seconds: Int) {
        tvSeekStepSeconds = seconds
    }
}

data class TvHistoryReport(
    val videoId: String,
    val watchSeconds: Int,
    val completed: Boolean,
)

data class TvHomeRequest(
    val kind: String,
    val query: String,
    val page: Int,
    val pageSize: Int,
)

data class TvSearchRequest(
    val query: String,
    val page: Int,
    val pageSize: Int,
)

data class TvShortFeedRequest(
    val pageSize: Int,
    val excludeIds: List<String>,
)

data class TvPosterWallRequest(
    val kind: String,
    val page: Int,
    val pageSize: Int,
    val sortBy: String,
    val sortOrder: String,
)

data class TvSourceUrlRequest(
    val videoId: String,
    val profile: String?,
)

class DelayedSourceTvRepository(
    private val baseUrl: String = "https://example.com",
) : TvRepository {
    private val pendingSourceUrls = linkedMapOf<String, CompletableDeferred<String>>()

    override suspend fun fetchHomeHistory() = null
    override suspend fun toggleVideoLike(videoId: String) = Result.success(true)
    override suspend fun toggleVideoFavorite(videoId: String) = Result.success(true)
    override suspend fun fetchHomeDetail(videoId: String) = null

    override suspend fun fetchHome(kind: String, query: String, page: Int, pageSize: Int): Result<TvHomePayload> =
        Result.success(TvHomePayload())

    override suspend fun fetchSearch(query: String, page: Int, pageSize: Int): Result<TvSearchPayload> =
        Result.success(TvSearchPayload())

    override suspend fun fetchCatalogWall(
        kind: String,
        page: Int,
        pageSize: Int,
        sortBy: String,
        sortOrder: String,
    ): Result<TvCatalogWallPayload> =
        Result.success(TvCatalogWallPayload(page = page, pageSize = pageSize))

    override suspend fun fetchShortFeed(pageSize: Int, excludeIds: List<String>): Result<List<FeedVideoDto>> =
        Result.success(emptyList())

    override suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String?): Result<TvRemoteSessionDto?> =
        Result.success(null)

    override suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun endTvRemoteSession(sessionId: String, endedReason: String): Result<Unit> =
        Result.success(Unit)

    override suspend fun readActiveBaseUrl(): String = baseUrl

    override suspend fun buildSourceUrl(videoId: String, profile: String?): String =
        pendingSourceUrls.getOrPut(videoId) { CompletableDeferred() }.await()

    override suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) = Unit

    override suspend fun readTvSubtitlePreference(): TvTrackPreference? = null

    override suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?) = Unit

    override suspend fun readTvAudioPreference(): TvTrackPreference? = null

    override suspend fun saveTvAudioPreference(preference: TvTrackPreference?) = Unit

    override suspend fun readSmartShortFeed() = true
    override suspend fun saveSmartShortFeed(enabled: Boolean) = Unit

    override suspend fun readTvSeekStepSeconds(): Int = 10

    override suspend fun saveTvSeekStepSeconds(seconds: Int) = Unit

    fun completeSourceUrl(videoId: String, url: String = "https://example.com/$videoId.m3u8") {
        pendingSourceUrls.getOrPut(videoId) { CompletableDeferred() }.complete(url)
    }

    fun failSourceUrl(videoId: String, message: String) {
        pendingSourceUrls.getOrPut(videoId) { CompletableDeferred() }.completeExceptionally(IllegalStateException(message))
    }
}

class DelayedCatalogTvRepository(
    private val baseUrl: String = "https://example.com",
) : TvRepository {
    private val pendingHomes = linkedMapOf<String, CompletableDeferred<Result<TvHomePayload>>>()
    private val pendingSearches = linkedMapOf<String, CompletableDeferred<Result<TvSearchPayload>>>()
    private val pendingPosterWalls = linkedMapOf<TvPosterWallRequestKey, ArrayDeque<CompletableDeferred<Result<TvCatalogWallPayload>>>>()
    val homeRequests = mutableListOf<TvHomeRequest>()
    val searchRequests = mutableListOf<TvSearchRequest>()
    val posterWallRequests = mutableListOf<TvPosterWallRequest>()

    override suspend fun fetchHomeHistory() = null
    override suspend fun toggleVideoLike(videoId: String) = Result.success(true)
    override suspend fun toggleVideoFavorite(videoId: String) = Result.success(true)
    override suspend fun fetchHomeDetail(videoId: String) = null

    override suspend fun fetchHome(kind: String, query: String, page: Int, pageSize: Int): Result<TvHomePayload> {
        homeRequests += TvHomeRequest(kind = kind, query = query, page = page, pageSize = pageSize)
        return pendingHomes.getOrPut(kind) { CompletableDeferred() }.await()
    }

    override suspend fun fetchSearch(query: String, page: Int, pageSize: Int): Result<TvSearchPayload> {
        searchRequests += TvSearchRequest(query = query, page = page, pageSize = pageSize)
        return pendingSearches.getOrPut(query) { CompletableDeferred() }.await()
    }

    override suspend fun fetchCatalogWall(
        kind: String,
        page: Int,
        pageSize: Int,
        sortBy: String,
        sortOrder: String,
    ): Result<TvCatalogWallPayload> {
        posterWallRequests += TvPosterWallRequest(
            kind = kind,
            page = page,
            pageSize = pageSize,
            sortBy = sortBy,
            sortOrder = sortOrder,
        )
        val key = TvPosterWallRequestKey(kind = kind, page = page, sortBy = sortBy, sortOrder = sortOrder)
        val deferred = CompletableDeferred<Result<TvCatalogWallPayload>>()
        pendingPosterWalls.getOrPut(key) { ArrayDeque() }.addLast(deferred)
        return deferred.await()
    }

    override suspend fun fetchShortFeed(pageSize: Int, excludeIds: List<String>): Result<List<FeedVideoDto>> =
        Result.success(emptyList())

    override suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String?): Result<TvRemoteSessionDto?> =
        Result.success(null)

    override suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> =
        Result.failure(UnsupportedOperationException("unused"))

    override suspend fun endTvRemoteSession(sessionId: String, endedReason: String): Result<Unit> =
        Result.success(Unit)

    override suspend fun readActiveBaseUrl(): String = baseUrl

    override suspend fun buildSourceUrl(videoId: String, profile: String?): String =
        "https://example.com/$videoId.m3u8"

    override suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) = Unit

    override suspend fun readTvSubtitlePreference(): TvTrackPreference? = null

    override suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?) = Unit

    override suspend fun readTvAudioPreference(): TvTrackPreference? = null

    override suspend fun saveTvAudioPreference(preference: TvTrackPreference?) = Unit

    override suspend fun readSmartShortFeed() = true
    override suspend fun saveSmartShortFeed(enabled: Boolean) = Unit

    override suspend fun readTvSeekStepSeconds(): Int = 10

    override suspend fun saveTvSeekStepSeconds(seconds: Int) = Unit

    fun completeHome(kind: String = "movie", payload: TvHomePayload = TvHomePayload()) {
        pendingHomes.getOrPut(kind) { CompletableDeferred() }.complete(Result.success(payload))
    }

    fun completeHomeFailure(kind: String = "movie", error: Throwable = IllegalStateException("TV 首页加载失败")) {
        pendingHomes.getOrPut(kind) { CompletableDeferred() }.complete(Result.failure(error))
    }

    fun completeSearch(query: String, payload: TvSearchPayload = TvSearchPayload()) {
        pendingSearches.getOrPut(query) { CompletableDeferred() }.complete(Result.success(payload))
    }

    fun completeSearchFailure(query: String, error: Throwable = IllegalStateException("TV 搜索失败")) {
        pendingSearches.getOrPut(query) { CompletableDeferred() }.complete(Result.failure(error))
    }

    fun completePosterWall(
        kind: String = "movie",
        page: Int = 1,
        sortBy: String = "added",
        sortOrder: String = "desc",
        payload: TvCatalogWallPayload = TvCatalogWallPayload(page = page, pageSize = 24),
    ) {
        val key = TvPosterWallRequestKey(kind = kind, page = page, sortBy = sortBy, sortOrder = sortOrder)
        pendingPosterWalls.getOrPut(key) { ArrayDeque() }
            .removeFirst()
            .complete(Result.success(payload))
    }

    fun completePosterWallFailure(
        kind: String = "movie",
        page: Int = 1,
        sortBy: String = "added",
        sortOrder: String = "desc",
        error: Throwable = IllegalStateException("海报墙加载失败"),
    ) {
        val key = TvPosterWallRequestKey(kind = kind, page = page, sortBy = sortBy, sortOrder = sortOrder)
        pendingPosterWalls.getOrPut(key) { ArrayDeque() }
            .removeFirst()
            .complete(Result.failure(error))
    }
}

data class TvPosterWallRequestKey(
    val kind: String,
    val page: Int,
    val sortBy: String,
    val sortOrder: String,
)

suspend fun TvCatalogViewModel.awaitIdle() = Unit
suspend fun TvPosterWallViewModel.awaitIdle() = Unit

fun tvSearchResult(
    id: String = "movie-1",
    type: String = "movie",
    title: String = "午夜列车",
): TvSearchResultDto = TvSearchResultDto(
    id = id,
    type = type,
    title = title,
    overview = "悬疑长片",
)

fun tvHomeVideo(
    id: String = "movie-1",
    type: String = "movie",
    title: String = "午夜列车",
    overview: String = "悬疑长片",
    posterUrl: String? = "/poster.jpg",
    backdropUrl: String? = "/backdrop.jpg",
    videoId: String? = id,
    progressPercent: Int = 0,
): TvHomeVideoDto = TvHomeVideoDto(
    id = id,
    type = type,
    title = title,
    overview = overview,
    posterUrl = posterUrl,
    backdropUrl = backdropUrl,
    videoId = videoId,
    progressPercent = progressPercent,
)

fun tvContinueWatching(
    type: String = "movie",
    title: String = "午夜列车",
    videoId: String = "movie-1",
    progressPercent: Int = 42,
): TvContinueWatchingDto = TvContinueWatchingDto(
    type = type,
    title = title,
    videoId = videoId,
    posterUrl = "/poster.jpg",
    backdropUrl = "/backdrop.jpg",
    watchSeconds = 420,
    durationSeconds = 1000,
    progressPercent = progressPercent,
)

fun tvPosterWallItem(
    id: String = "movie-1",
    type: String = "movie",
    title: String = "午夜列车",
): TvCatalogWallItemDto = TvCatalogWallItemDto(
    id = id,
    type = type,
    title = title,
    overview = "海报墙项目",
    posterUrl = "/poster.jpg",
    backdropUrl = "/backdrop.jpg",
)

fun tvPosterWallPage(
    page: Int = 1,
    pageSize: Int = 24,
    totalCount: Int = 0,
    items: List<TvCatalogWallItemDto> = emptyList(),
): TvCatalogWallPayload = TvCatalogWallPayload(
    items = items,
    totalCount = totalCount,
    page = page,
    pageSize = pageSize,
)
