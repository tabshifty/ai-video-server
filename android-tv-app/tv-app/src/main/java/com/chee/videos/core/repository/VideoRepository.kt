package com.chee.videos.core.repository

import com.chee.videos.core.data.AppPreferencesStore
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesCatalog
import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.model.TvSeriesReport
import com.chee.videos.core.model.tvDramaAccountKey
import com.chee.videos.core.model.ActionTogglePayload
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.AppException
import com.chee.videos.core.model.AuthExpiredException
import com.chee.videos.core.model.ContinueHistoryPayload
import com.chee.videos.core.model.FeedVideoDto
import com.chee.videos.core.model.ImageCollectionDetailDto
import com.chee.videos.core.model.ImageCollectionsPayload
import com.chee.videos.core.model.RecordHistoryRequest
import com.chee.videos.core.model.SearchPayload
import com.chee.videos.core.model.TvHomePayload
import com.chee.videos.core.model.TvCatalogWallPayload
import com.chee.videos.core.model.TvRemoteSessionDto
import com.chee.videos.core.model.TvSearchPayload
import com.chee.videos.core.model.TvTrackPreference
import com.chee.videos.core.model.TvScreensaverImage
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import com.chee.videos.core.model.UserProfileDto
import com.chee.videos.core.model.CloudQuality
import com.chee.videos.core.model.VideoDetailDto
import com.chee.videos.core.model.VideoListItemDto
import com.chee.videos.core.network.ApiService
import com.chee.videos.core.player.PlaybackProfile
import com.chee.videos.core.player.PlaybackProfileResolver
import com.chee.videos.core.util.UrlBuilder
import javax.inject.Inject
import javax.inject.Singleton
import okhttp3.HttpUrl.Companion.toHttpUrl

@Singleton
class VideoRepository @Inject constructor(
    private val api: ApiService,
    private val store: AppPreferencesStore,
    private val authRepository: AuthRepository,
    private val playbackProfileResolver: PlaybackProfileResolver,
) {
    private suspend fun <T> seriesCall(
        account: String,
        call: suspend (String, String) -> ApiEnvelope<T>,
    ): Result<T> = callWithAuth { base, bearer ->
        check(tvDramaAccountKey(base, bearer) == account) { "账号已切换，请重新进入电视剧" }
        call("${UrlBuilder.normalizeBaseUrl(base)}/api/v1/tv/series", bearer)
    }

    suspend fun seriesCatalog(account: String): Result<TvSeriesCatalog> = seriesCall(account, api::seriesCatalog)

    suspend fun seriesDetail(account: String, id: String): Result<TvSeries> = seriesCall(account) { url, token ->
        api.seriesDetail("$url/$id", token)
    }

    suspend fun seriesFavorite(account: String, id: String, value: Boolean) = seriesCall(account) { url, token ->
        api.seriesFavorite("$url/$id/favorite", token, mapOf("enabled" to value))
    }

    suspend fun seriesStart(account: String, id: String, ep: TvSeriesEpisode): Result<String> =
        seriesCall(account) { url, token ->
            api.seriesStart("$url/$id/start", token, mapOf("episode_id" to ep.id, "video_id" to requireNotNull(ep.videoId)))
        }.mapCatching { it.getValue("session") }

    suspend fun seriesProgress(account: String, id: String, report: TvSeriesReport) =
        seriesCall(account) { url, token -> api.seriesProgress("$url/$id/progress", token, report) }

    suspend fun fetchDramas(page: Int): Result<com.chee.videos.core.model.TvDramaCatalog> = callWithAuth { base, bearer ->
        api.dramas("${UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas", bearer, page, 24)
    }

    suspend fun fetchDrama(id: String): Result<com.chee.videos.core.model.TvDramaDetail> = callWithAuth { base, bearer ->
        api.drama("${UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas/$id", bearer)
    }

    suspend fun saveDramaProgress(id: String, progress: com.chee.videos.core.model.TvDramaProgress, expectedAccount: String): Result<Map<String, Boolean>> = callWithAuth { base, bearer ->
        check(com.chee.videos.core.model.tvDramaAccountKey(base, bearer) == expectedAccount) { "账号已切换，保留原账号记录" }
        api.dramaProgress("${UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas/$id/progress", bearer, progress)
    }

    suspend fun readSmartShortFeed(): Boolean = store.readSmartShortFeed()

    suspend fun saveSmartShortFeed(enabled: Boolean) = store.saveSmartShortFeed(enabled)

    suspend fun fetchShortFeed(
        pageSize: Int = 20,
        excludeIds: List<String> = emptyList(),
    ): Result<List<FeedVideoDto>> = callWithAuth { baseUrl, bearer ->
        // 从队尾去重，最后一个编号供服务端判断跨批次的合集衔接。
        val recent = excludeIds.takeLast(60).asReversed().filter { it.isNotBlank() }.distinct().asReversed()
        api.randomShort(
            url = UrlBuilder.randomShort(baseUrl),
            pageSize = pageSize,
            excludeIds = recent.takeIf { it.isNotEmpty() }?.joinToString(","),
            authorization = bearer,
            mode = if (store.readSmartShortFeed()) "smart" else "random",
        )
    }.map { it.items }

    suspend fun fetchCategory(type: String, page: Int = 1, pageSize: Int = 30): Result<List<VideoListItemDto>> {
        return callWithAuth { baseUrl, bearer ->
            api.search(
                url = UrlBuilder.search(baseUrl),
                authorization = bearer,
                keyword = "",
                type = type,
                page = page,
                pageSize = pageSize,
            )
        }.map { it.items }
    }

    suspend fun searchAv(query: String, page: Int = 1, pageSize: Int = 30): Result<SearchPayload> {
        return callWithAuth { baseUrl, bearer ->
            api.search(
                url = UrlBuilder.search(baseUrl),
                authorization = bearer,
                keyword = query.trim(),
                type = "av",
                page = page,
                pageSize = pageSize,
            )
        }
    }

    suspend fun searchShort(query: String, page: Int = 1, pageSize: Int = 30): Result<SearchPayload> {
        return callWithAuth { baseUrl, bearer ->
            api.search(
                url = UrlBuilder.search(baseUrl),
                authorization = bearer,
                keyword = query.trim(),
                type = "short",
                page = page,
                pageSize = pageSize,
            )
        }
    }

    suspend fun fetchCloudQualities(videoId: String): Result<List<CloudQuality>> =
        callWithAuth { baseUrl, bearer ->
            api.cloudQualities(UrlBuilder.detail(baseUrl, videoId) + "/cloud/qualities.json", bearer)
        }

    suspend fun fetchDetail(videoId: String): Result<VideoDetailDto> {
        return callWithAuth { baseUrl, bearer ->
            api.detail(UrlBuilder.detail(baseUrl, videoId), bearer)
        }
    }

    suspend fun fetchShortDiscover(
        mode: String,
        value: String,
        page: Int = 1,
        pageSize: Int = 30,
    ): Result<SearchPayload> {
        val normalizedMode = mode.trim().lowercase()
        val normalizedValue = value.trim()
        return callWithAuth { baseUrl, bearer ->
            when (normalizedMode) {
                "tag" -> api.shortDiscover(
                    url = UrlBuilder.shortDiscover(baseUrl),
                    authorization = bearer,
                    mode = "tag",
                    tag = normalizedValue,
                    collectionID = null,
                    page = page,
                    pageSize = pageSize,
                )

                "collection" -> api.shortDiscover(
                    url = UrlBuilder.shortDiscover(baseUrl),
                    authorization = bearer,
                    mode = "collection",
                    tag = null,
                    collectionID = normalizedValue,
                    page = page,
                    pageSize = pageSize,
                )

                else -> throw AppException("不支持的发现模式: $mode")
            }
        }
    }

    suspend fun fetchTvHome(
        kind: String = "",
        query: String = "",
        page: Int = 1,
        pageSize: Int = 20,
    ): Result<TvHomePayload> {
        return callWithAuth { baseUrl, bearer ->
            api.tvHome(
                url = UrlBuilder.tvHome(baseUrl),
                authorization = bearer,
                kind = kind.trim().takeIf { it.isNotBlank() },
                keyword = query.trim().takeIf { it.isNotBlank() },
                page = page,
                pageSize = pageSize,
            )
        }
    }



    suspend fun fetchTvSearch(
        query: String,
        page: Int = 1,
        pageSize: Int = 20,
    ): Result<TvSearchPayload> {
        return callWithAuth { baseUrl, bearer ->
            api.tvSearch(
                url = UrlBuilder.tvSearch(baseUrl),
                authorization = bearer,
                keyword = query.trim(),
                page = page,
                pageSize = pageSize,
            )
        }
    }

    suspend fun fetchTvCatalogWall(
        kind: String,
        page: Int = 1,
        pageSize: Int = 24,
        sortBy: String = "added",
        sortOrder: String = "desc",
        avCards: TvAvCardsQuery? = null,
        avCollectionId: String? = null,
        avDirectory: Boolean = false,
    ): Result<TvCatalogWallPayload> {
        return callWithAuth { baseUrl, bearer ->
            val endpoint = if (avDirectory || avCollectionId != null) {
                UrlBuilder.tvAvCollections(baseUrl, avCollectionId)
            } else UrlBuilder.tvCatalogWall(baseUrl, kind.trim())
            api.tvCatalogWall(
                url = if (avCards == null) endpoint else endpoint.toHttpUrl().newBuilder()
                    .addQueryParameter("view", "cards")
                    .addQueryParameter("tab", avCards.tab)
                    .addQueryParameter("q", avCards.keyword)
                    .addQueryParameter("filter", avCards.filter)
                    .build().toString(),
                authorization = bearer,
                kind = kind.trim(),
                page = page,
                pageSize = pageSize,
                sortBy = sortBy.trim(),
                sortOrder = sortOrder.trim(),
            )
        }
    }

    suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> {
        return callWithAuth { baseUrl, bearer ->
            api.getTvRemoteSession(
                url = UrlBuilder.tvRemoteSession(baseUrl, sessionId),
                authorization = bearer,
            )
        }
    }

    suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String? = null): Result<TvRemoteSessionDto?> {
        return callWithAuth { baseUrl, bearer ->
            api.getCurrentTvRemoteSessionForDevice(
                url = UrlBuilder.tvRemoteCurrentSessionForDevice(baseUrl),
                authorization = bearer,
                deviceId = deviceId.trim(),
                legacyDeviceId = legacyDeviceId?.trim()?.takeIf { it.isNotBlank() },
            )
        }.map { it.session }
    }

    suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto> {
        return callWithAuth { baseUrl, bearer ->
            api.tvRemotePrevious(
                url = UrlBuilder.tvRemotePrevious(baseUrl, sessionId),
                authorization = bearer,
            )
        }
    }

    suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto> {
        return callWithAuth { baseUrl, bearer ->
            api.tvRemoteNext(
                url = UrlBuilder.tvRemoteNext(baseUrl, sessionId),
                authorization = bearer,
            )
        }
    }

    suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> {
        return callWithAuth { baseUrl, bearer ->
            api.tvRemoteAutoNext(
                url = UrlBuilder.tvRemoteAutoNext(baseUrl, sessionId),
                authorization = bearer,
            )
        }
    }

    suspend fun endTvRemoteSession(sessionId: String, endedReason: String = "tv_back"): Result<Unit> {
        return callWithAuth { baseUrl, bearer ->
            api.endTvRemoteSession(
                url = UrlBuilder.tvRemoteEnd(baseUrl, sessionId),
                authorization = bearer,
                body = mapOf("ended_reason" to endedReason),
            )
        }.map { Unit }
    }

    suspend fun fetchImageCollections(
        query: String? = null,
        page: Int = 1,
        pageSize: Int = 20,
    ): Result<ImageCollectionsPayload> {
        return callWithAuth { baseUrl, bearer ->
            api.imageCollections(
                url = UrlBuilder.imageCollections(baseUrl),
                authorization = bearer,
                keyword = query,
                page = page,
                pageSize = pageSize,
            )
        }
    }

    suspend fun fetchImageCollectionDetail(collectionId: String): Result<ImageCollectionDetailDto> {
        return callWithAuth { baseUrl, bearer ->
            api.imageCollectionDetail(
                url = UrlBuilder.imageCollectionDetail(baseUrl, collectionId),
                authorization = bearer,
            )
        }
    }

    suspend fun fetchTvScreensaverImages(): List<TvScreensaverImage> {
        val items = linkedMapOf<String, TvScreensaverImage>()
        val visitedCursors = mutableSetOf<String>()
        var cursor: String? = null
        do {
            currentCoroutineContext().ensureActive()
            val page = callWithAuth { baseUrl, bearer ->
                api.tvScreensaverImages(
                    url = "${UrlBuilder.normalizeBaseUrl(baseUrl)}/api/v1/tv/screensaver/images",
                    authorization = bearer,
                    after = cursor,
                    limit = 200,
                )
            }.getOrThrow()
            currentCoroutineContext().ensureActive()
            page.items.filter { it.id.isNotBlank() && it.viewUrl.isNotBlank() }.forEach { items[it.id] = it }
            cursor = page.nextCursor.takeIf { it.isNotBlank() }
            if (cursor != null && !visitedCursors.add(cursor)) {
                throw AppException("屏保图片游标重复")
            }
        } while (cursor != null)
        return items.values.toList()
    }

    suspend fun toggleLike(videoId: String): Result<ActionTogglePayload> {
        return callWithAuth { baseUrl, bearer ->
            api.toggleLike(UrlBuilder.toggleLike(baseUrl, videoId), bearer)
        }
    }

    suspend fun toggleFavorite(videoId: String): Result<ActionTogglePayload> {
        return callWithAuth { baseUrl, bearer ->
            api.toggleFavorite(UrlBuilder.toggleFavorite(baseUrl, videoId), bearer)
        }
    }

    suspend fun toggleDislike(videoId: String): Result<ActionTogglePayload> {
        return callWithAuth { baseUrl, bearer ->
            api.toggleDislike(UrlBuilder.toggleDislike(baseUrl, videoId), bearer)
        }
    }

    suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) {
        callWithAuth { baseUrl, bearer ->
            api.recordHistory(
                url = UrlBuilder.history(baseUrl),
                authorization = bearer,
                body = RecordHistoryRequest(videoId, watchSeconds, completed),
            )
        }
    }

    suspend fun fetchContinueHistory(page: Int = 1, limit: Int = 30): Result<ContinueHistoryPayload> {
        return callWithAuth { baseUrl, bearer ->
            api.continueHistory(
                url = UrlBuilder.historyContinue(baseUrl),
                authorization = bearer,
                page = page,
                limit = limit,
            )
        }
    }

    suspend fun fetchLikedVideos(page: Int = 1, pageSize: Int = 30): Result<List<VideoListItemDto>> {
        return callWithAuth { baseUrl, bearer ->
            api.likedVideos(
                url = UrlBuilder.likedVideos(baseUrl),
                authorization = bearer,
                page = page,
                pageSize = pageSize,
            )
        }.map { it.items }
    }

    suspend fun fetchFavoritedVideos(page: Int = 1, pageSize: Int = 30): Result<List<VideoListItemDto>> {
        return callWithAuth { baseUrl, bearer ->
            api.favoritedVideos(
                url = UrlBuilder.favoritedVideos(baseUrl),
                authorization = bearer,
                page = page,
                pageSize = pageSize,
            )
        }.map { it.items }
    }

    suspend fun fetchUserProfile(): Result<UserProfileDto> {
        return callWithAuth { baseUrl, bearer ->
            api.userProfile(
                url = UrlBuilder.userProfile(baseUrl),
                authorization = bearer,
            )
        }
    }

    suspend fun readActiveBaseUrl(): String? = store.readActiveBaseUrl()

    suspend fun readAccessToken(): String? = store.readAccessToken()

    suspend fun readTvSubtitlePreference(): TvTrackPreference? =
        store.readTvSubtitlePreference()

    suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?) {
        store.saveTvSubtitlePreference(preference)
    }

    suspend fun readTvAudioPreference(): TvTrackPreference? =
        store.readTvAudioPreference()

    suspend fun saveTvAudioPreference(preference: TvTrackPreference?) {
        store.saveTvAudioPreference(preference)
    }

    suspend fun readTvSeekStepSeconds(): Int =
        store.readTvSeekStepSeconds()

    suspend fun saveTvSeekStepSeconds(seconds: Int) {
        store.saveTvSeekStepSeconds(seconds)
    }

    fun preferredLongFormPlaybackProfile(): PlaybackProfile =
        playbackProfileResolver.preferredLongFormProfile()

    suspend fun buildSourceUrl(videoId: String, profile: String? = null): String {
        val baseUrl = store.readActiveBaseUrl().orEmpty()
        val playbackProfile = profile?.trim().takeUnless { it.isNullOrBlank() }
            ?: preferredLongFormPlaybackProfile().wireValue
        return UrlBuilder.source(baseUrl, videoId, playbackProfile)
    }

    private suspend fun <T> callWithAuth(
        block: suspend (baseUrl: String, authorization: String) -> ApiEnvelope<T>,
    ): Result<T> {
        val baseUrl = store.readActiveBaseUrl()
            ?: return Result.failure(AppException("请先配置服务器地址"))

        var accessToken = store.readAccessToken()
            ?: return Result.failure(AuthExpiredException())

        var resp = runCatching {
            block(baseUrl, "Bearer $accessToken")
        }.getOrElse { return Result.failure(it) }

        if (resp.code == 401) {
            val refreshed = authRepository.refreshTokenIfPossible()
            if (!refreshed) {
                return Result.failure(AuthExpiredException())
            }
            accessToken = store.readAccessToken()
                ?: return Result.failure(AuthExpiredException())
            resp = runCatching {
                block(baseUrl, "Bearer $accessToken")
            }.getOrElse { return Result.failure(it) }
        }

        val data = resp.data
        if (resp.code != 0 || data == null) {
            return Result.failure(AppException(resp.msg.ifBlank { "请求失败(code=${resp.code})" }, resp.code))
        }
        return Result.success(data)
    }
}

data class TvAvCardsQuery(val tab: String, val keyword: String, val filter: String)
