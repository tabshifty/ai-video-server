package com.chee.videos.feature.tv

import com.chee.videos.core.model.HistoryItemDto
import com.chee.videos.core.model.VideoDetailDto
import com.chee.videos.core.model.TvHomePayload
import com.chee.videos.core.model.TvCatalogWallPayload
import com.chee.videos.core.model.TvRemoteSessionDto
import com.chee.videos.core.model.TvSearchPayload
import com.chee.videos.core.model.TvTrackPreference
import com.chee.videos.core.model.FeedVideoDto
import com.chee.videos.core.repository.VideoRepository
import javax.inject.Inject
import javax.inject.Singleton

interface TvRepository {
    suspend fun toggleVideoLike(videoId: String): Result<Boolean>
    suspend fun toggleVideoFavorite(videoId: String): Result<Boolean>
    suspend fun fetchHomeHistory(): List<HistoryItemDto>?
    suspend fun fetchHomeDetail(videoId: String): VideoDetailDto?
    suspend fun fetchHome(kind: String = "tv", query: String = "", page: Int = 1, pageSize: Int = 20): Result<TvHomePayload>
    suspend fun fetchSearch(query: String, page: Int = 1, pageSize: Int = 20): Result<TvSearchPayload>
    suspend fun fetchCatalogWall(
        kind: String,
        page: Int = 1,
        pageSize: Int = 24,
        sortBy: String = "added",
        sortOrder: String = "desc",
    ): Result<TvCatalogWallPayload>
    suspend fun fetchShortFeed(pageSize: Int = 20, excludeIds: List<String> = emptyList()): Result<List<FeedVideoDto>>
    suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto>
    suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String? = null): Result<TvRemoteSessionDto?>
    suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto>
    suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto>
    suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto>
    suspend fun endTvRemoteSession(sessionId: String, endedReason: String = "tv_back"): Result<Unit>
    suspend fun readActiveBaseUrl(): String?
    suspend fun buildSourceUrl(videoId: String, profile: String? = null): String
    suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean)
    suspend fun readTvSubtitlePreference(): TvTrackPreference?
    suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?)
    suspend fun readTvAudioPreference(): TvTrackPreference?
    suspend fun saveTvAudioPreference(preference: TvTrackPreference?)
    suspend fun readSmartShortFeed(): Boolean
    suspend fun saveSmartShortFeed(enabled: Boolean)
    suspend fun readTvSeekStepSeconds(): Int
    suspend fun saveTvSeekStepSeconds(seconds: Int)
}

@Singleton
class NetworkTvRepository @Inject constructor(
    private val videoRepository: VideoRepository,
) : TvRepository {
    override suspend fun toggleVideoLike(videoId: String) = videoRepository.toggleLike(videoId).map { it.enabled }

    override suspend fun toggleVideoFavorite(videoId: String) =
        videoRepository.toggleFavorite(videoId).map { it.enabled }

    override suspend fun fetchHomeHistory(): List<HistoryItemDto>? =
        videoRepository.fetchContinueHistory(limit = 60).getOrNull()?.items

    override suspend fun fetchHomeDetail(videoId: String): VideoDetailDto? =
        videoRepository.fetchDetail(videoId).getOrNull()

    override suspend fun fetchHome(kind: String, query: String, page: Int, pageSize: Int): Result<TvHomePayload> =
        videoRepository.fetchTvHome(kind, query, page, pageSize)

    override suspend fun fetchSearch(query: String, page: Int, pageSize: Int): Result<TvSearchPayload> =
        videoRepository.fetchTvSearch(query, page, pageSize)

    override suspend fun fetchCatalogWall(
        kind: String,
        page: Int,
        pageSize: Int,
        sortBy: String,
        sortOrder: String,
    ): Result<TvCatalogWallPayload> =
        videoRepository.fetchTvCatalogWall(kind, page, pageSize, sortBy, sortOrder)

    override suspend fun fetchShortFeed(pageSize: Int, excludeIds: List<String>): Result<List<FeedVideoDto>> =
        videoRepository.fetchShortFeed(pageSize = pageSize, excludeIds = excludeIds)

    override suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> =
        videoRepository.fetchTvRemoteSession(sessionId)

    override suspend fun fetchCurrentTvRemoteSession(deviceId: String, legacyDeviceId: String?): Result<TvRemoteSessionDto?> =
        videoRepository.fetchCurrentTvRemoteSession(deviceId, legacyDeviceId)

    override suspend fun tvRemotePrevious(sessionId: String): Result<TvRemoteSessionDto> =
        videoRepository.tvRemotePrevious(sessionId)

    override suspend fun tvRemoteNext(sessionId: String): Result<TvRemoteSessionDto> =
        videoRepository.tvRemoteNext(sessionId)

    override suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> =
        videoRepository.tvRemoteAutoNext(sessionId)

    override suspend fun endTvRemoteSession(sessionId: String, endedReason: String): Result<Unit> =
        videoRepository.endTvRemoteSession(sessionId, endedReason)

    override suspend fun readActiveBaseUrl(): String? =
        videoRepository.readActiveBaseUrl()

    override suspend fun buildSourceUrl(videoId: String, profile: String?): String =
        videoRepository.buildSourceUrl(videoId, profile)

    override suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) {
        videoRepository.reportHistory(videoId, watchSeconds, completed)
    }

    override suspend fun readTvSubtitlePreference(): TvTrackPreference? =
        videoRepository.readTvSubtitlePreference()

    override suspend fun saveTvSubtitlePreference(preference: TvTrackPreference?) {
        videoRepository.saveTvSubtitlePreference(preference)
    }

    override suspend fun readTvAudioPreference(): TvTrackPreference? =
        videoRepository.readTvAudioPreference()

    override suspend fun saveTvAudioPreference(preference: TvTrackPreference?) {
        videoRepository.saveTvAudioPreference(preference)
    }

    override suspend fun readSmartShortFeed() = videoRepository.readSmartShortFeed()

    override suspend fun saveSmartShortFeed(enabled: Boolean) = videoRepository.saveSmartShortFeed(enabled)

    override suspend fun readTvSeekStepSeconds(): Int =
        videoRepository.readTvSeekStepSeconds()

    override suspend fun saveTvSeekStepSeconds(seconds: Int) {
        videoRepository.saveTvSeekStepSeconds(seconds)
    }

}
