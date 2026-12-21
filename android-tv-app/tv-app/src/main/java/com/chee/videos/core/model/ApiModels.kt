package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

data class ApiEnvelope<T>(
    @SerializedName("code") val code: Int = -1,
    @SerializedName("msg") val msg: String = "",
    @SerializedName("data") val data: T? = null,
)

data class HealthPayload(
    @SerializedName("status") val status: String? = null,
)

data class LoginRequest(
    @SerializedName("username") val username: String,
    @SerializedName("password") val password: String,
)

data class LoginPayload(
    @SerializedName("user_id") val userId: String,
    @SerializedName("access_token") val accessToken: String,
    @SerializedName("refresh_token") val refreshToken: String,
)

data class RefreshPayload(
    @SerializedName("access_token") val accessToken: String,
    @SerializedName("refresh_token") val refreshToken: String,
)

data class FeedPayload(
    @SerializedName("items") val items: List<FeedVideoDto> = emptyList(),
)

data class FeedVideoDto(
    @SerializedName("id") val id: String,
    @SerializedName("title") val title: String,
    @SerializedName("type") val type: String,
    @SerializedName("transcoded_path") val transcodedPath: String? = null,
    @SerializedName("thumbnail_path") val thumbnailPath: String? = null,
    @SerializedName("duration_seconds") val durationSeconds: Int? = null,
    @SerializedName("duration") val duration: Int? = null,
)

data class SearchPayload(
    @SerializedName("items") val items: List<VideoListItemDto> = emptyList(),
    @SerializedName("total_count") val totalCount: Int = 0,
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class ImageCollectionsPayload(
    @SerializedName("items") val items: List<ImageCollectionListItemDto> = emptyList(),
    @SerializedName("total_count") val totalCount: Int = 0,
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class ContinueHistoryPayload(
    @SerializedName("items") val items: List<HistoryItemDto> = emptyList(),
    @SerializedName("total_count") val totalCount: Int = 0,
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class TvHomePayload(
    @SerializedName("kind") val kind: String = "movie",
    @SerializedName("featured") val featured: TvHomeVideoDto? = null,
    @SerializedName("recent_watching") val recentWatching: List<TvHomeVideoDto> = emptyList(),
    @SerializedName("recent_updates") val recentUpdates: List<TvHomeVideoDto> = emptyList(),
    @SerializedName("continue_watching") val continueWatching: TvContinueWatchingDto? = null,
    @SerializedName("movies") val movies: List<TvHomeVideoDto> = emptyList(),
    @SerializedName("av") val av: List<TvHomeVideoDto> = emptyList(),
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class TvContinueWatchingDto(
    @SerializedName("type") val type: String = "movie",
    @SerializedName("title") val title: String = "",
    @SerializedName("video_id") val videoId: String? = null,
    @SerializedName("poster_url") val posterUrl: String? = null,
    @SerializedName("backdrop_url") val backdropUrl: String? = null,
    @SerializedName("watch_seconds") val watchSeconds: Int = 0,
    @SerializedName("duration_seconds") val durationSeconds: Int = 0,
    @SerializedName("progress_percent") val progressPercent: Int = 0,
)

data class TvHomeVideoDto(
    @SerializedName("id") val id: String,
    @SerializedName("type") val type: String,
    @SerializedName("title") val title: String,
    @SerializedName("overview") val overview: String? = null,
    @SerializedName("poster_url") val posterUrl: String? = null,
    @SerializedName("backdrop_url") val backdropUrl: String? = null,
    @SerializedName("video_id") val videoId: String? = null,
    @SerializedName("progress_percent") val progressPercent: Int = 0,
)

data class TvSearchPayload(
    @SerializedName("items") val items: List<TvSearchResultDto> = emptyList(),
    @SerializedName("total_count") val totalCount: Int = 0,
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class TvSearchResultDto(
    @SerializedName("id") val id: String,
    @SerializedName("type") val type: String,
    @SerializedName("title") val title: String,
    @SerializedName("overview") val overview: String? = null,
    @SerializedName("poster_url") val posterUrl: String? = null,
    @SerializedName("backdrop_url") val backdropUrl: String? = null,
)

data class TvCatalogWallPayload(
    @SerializedName("items") val items: List<TvCatalogWallItemDto> = emptyList(),
    @SerializedName("total_count") val totalCount: Int = 0,
    @SerializedName("page") val page: Int = 1,
    @SerializedName("page_size") val pageSize: Int = 20,
)

data class TvCatalogWallItemDto(
    @SerializedName("id") val id: String,
    @SerializedName("type") val type: String,
    @SerializedName("title") val title: String,
    @SerializedName("overview") val overview: String = "",
    @SerializedName("poster_url") val posterUrl: String? = null,
    @SerializedName("backdrop_url") val backdropUrl: String? = null,
    @SerializedName("video_id") val videoId: String? = null,
    @SerializedName("progress_percent") val progressPercent: Int = 0,
    @SerializedName("actors") val actors: String? = null,
    @SerializedName("duration") val duration: Int = 0,
    @SerializedName("quality") val quality: String? = null,
    @SerializedName("release_date") val releaseDate: String? = null,
    @SerializedName("is_favorited") val favorited: Boolean = false,
    @SerializedName("video_count") val videoCount: Int = 0,
)

data class TvAuthSessionCreateRequest(
    @SerializedName("device_id") val deviceId: String,
    @SerializedName("device_name") val deviceName: String,
)

data class TvAuthSessionCreatePayload(
    @SerializedName("session_id") val sessionId: String,
    @SerializedName("pair_code") val pairCode: String,
    @SerializedName("qr_content") val qrContent: String,
    @SerializedName("expires_at") val expiresAt: String,
    @SerializedName("poll_interval_seconds") val pollIntervalSeconds: Int = 5,
)

data class TvAuthUserBriefDto(
    @SerializedName("user_id") val userId: String,
    @SerializedName("username") val username: String,
    @SerializedName("role") val role: String,
)

data class TvAuthSessionStatusPayload(
    @SerializedName("session_id") val sessionId: String,
    @SerializedName("status") val status: String,
    @SerializedName("expires_at") val expiresAt: String,
    @SerializedName("access_token") val accessToken: String? = null,
    @SerializedName("refresh_token") val refreshToken: String? = null,
    @SerializedName("user") val user: TvAuthUserBriefDto? = null,
    @SerializedName("device_name") val deviceName: String? = null,
    @SerializedName("pair_code") val pairCode: String? = null,
    @SerializedName("server_base_url") val serverBaseUrl: String? = null,
)

data class TvRemoteSessionItemDto(
    @SerializedName("video_id") val videoId: String,
    @SerializedName("title") val title: String,
    @SerializedName("thumbnail_path") val thumbnailPath: String? = null,
    @SerializedName("duration") val duration: Int = 0,
    @SerializedName("type") val type: String = "short",
)

data class TvRemoteSessionDto(
    @SerializedName("session_id") val sessionId: String,
    @SerializedName("device_id") val deviceId: String,
    @SerializedName("device_name") val deviceName: String = "",
    @SerializedName("platform") val platform: String = "android_tv",
    @SerializedName("status") val status: String = "",
    @SerializedName("items") val items: List<TvRemoteSessionItemDto> = emptyList(),
    @SerializedName("current_index") val currentIndex: Int = 0,
    @SerializedName("current_video_id") val currentVideoId: String? = null,
    @SerializedName("current_item") val currentItem: TvRemoteSessionItemDto? = null,
    @SerializedName("has_previous") val hasPrevious: Boolean = false,
    @SerializedName("has_next") val hasNext: Boolean = false,
    @SerializedName("autoplay_next_enabled") val autoplayNextEnabled: Boolean? = null,
    @SerializedName("ended_reason") val endedReason: String? = null,
    @SerializedName("ended_at") val endedAt: String? = null,
    @SerializedName("created_at") val createdAt: String? = null,
    @SerializedName("updated_at") val updatedAt: String? = null,
) {
    val isAutoplayNextEnabled: Boolean
        get() = autoplayNextEnabled != false
}

data class TvRemoteDeviceSessionPayload(
    @SerializedName("session") val session: TvRemoteSessionDto? = null,
)

data class HistoryItemDto(
    @SerializedName("video_id") val videoId: String,
    @SerializedName("title") val title: String,
    @SerializedName("type") val type: String = "",
    @SerializedName("thumbnail_path") val thumbnailPath: String? = null,
    @SerializedName("duration") val duration: Int = 0,
    @SerializedName("watch_seconds") val watchSeconds: Int = 0,
    @SerializedName("progress") val progress: Float = 0f,
    @SerializedName("last_watched_at") val lastWatchedAt: String? = null,
)

data class VideoListItemDto(
    @SerializedName("id") val id: String,
    @SerializedName("title") val title: String,
    @SerializedName("type") val type: String,
    @SerializedName("thumbnail_path") val thumbnailPath: String? = null,
    @SerializedName("duration") val duration: Int = 0,
    @SerializedName("created_at") val createdAt: String? = null,
    @SerializedName("metadata") val metadata: Map<String, Any?>? = emptyMap(),
)

data class VideoDetailDto(
    @SerializedName("id") val id: String,
    @SerializedName("title") val title: String,
    @SerializedName("description") val description: String? = null,
    @SerializedName("play_url") val playUrl: String? = null,
    @SerializedName("thumbnail_path") val thumbnailPath: String? = null,
    @SerializedName("duration") val duration: Int = 0,
    @SerializedName("views_count") val viewsCount: Long = 0,
    @SerializedName("likes_count") val likesCount: Long = 0,
    @SerializedName("favorites_count") val favoritesCount: Long = 0,
    @SerializedName("tags") val tags: List<String>? = emptyList(),
    @SerializedName("actors") val actors: List<VideoActorDto>? = emptyList(),
    @SerializedName("collections") val collections: List<VideoCollectionDto>? = emptyList(),
    @SerializedName("image_collection") val imageCollection: VideoImageCollectionDto? = null,
    @SerializedName("subtitle_tracks") val subtitleTracks: List<SubtitleTrackDto> = emptyList(),
    @SerializedName("metadata") val metadata: Map<String, Any?>? = emptyMap(),
    @SerializedName("user_state") val userState: UserStateDto = UserStateDto(),
    @SerializedName("av") val av: Map<String, String>? = null,
    @SerializedName("av_images") val avImages: List<String>? = null,
    @SerializedName("av_related") val avRelated: List<Map<String, String>>? = null,
)

data class SubtitleTrackDto(
    @SerializedName("id") val id: String,
    @SerializedName("source_type") val sourceType: String = "",
    @SerializedName("language_code") val languageCode: String = "",
    @SerializedName("language_label") val languageLabel: String = "",
    @SerializedName("label") val label: String = "",
    @SerializedName("format") val format: String = "",
    @SerializedName("url") val url: String = "",
    @SerializedName("mime_type") val mimeType: String = "",
    @SerializedName("is_default") val isDefault: Boolean = false,
    @SerializedName("is_embedded") val isEmbedded: Boolean = false,
    @SerializedName("embedded_index") val embeddedIndex: Int = 0,
    @SerializedName("available") val available: Boolean = false,
)

data class ImageCollectionListItemDto(
    @SerializedName("id") val id: String,
    @SerializedName("name") val name: String,
    @SerializedName("description") val description: String? = null,
    @SerializedName("cover_url") val coverUrl: String? = null,
    @SerializedName("image_count") val imageCount: Int = 0,
    @SerializedName("created_at") val createdAt: String? = null,
    @SerializedName("updated_at") val updatedAt: String? = null,
)

data class ImageCollectionDetailDto(
    @SerializedName("id") val id: String,
    @SerializedName("name") val name: String,
    @SerializedName("description") val description: String? = null,
    @SerializedName("cover_url") val coverUrl: String? = null,
    @SerializedName("image_count") val imageCount: Int = 0,
    @SerializedName("created_at") val createdAt: String? = null,
    @SerializedName("updated_at") val updatedAt: String? = null,
    @SerializedName("images") val images: List<ImageCollectionImageDto> = emptyList(),
)

data class ImageCollectionImageDto(
    @SerializedName("id") val id: String,
    @SerializedName("title") val title: String,
    @SerializedName("description") val description: String? = null,
    @SerializedName("thumbnail_url") val thumbnailUrl: String? = null,
    @SerializedName("view_url") val viewUrl: String? = null,
    @SerializedName("width") val width: Int = 0,
    @SerializedName("height") val height: Int = 0,
)

data class VideoActorDto(
    @SerializedName("id") val id: String,
    @SerializedName("name") val name: String,
    @SerializedName("avatar_url") val avatarUrl: String? = null,
)

data class VideoCollectionDto(
    @SerializedName("id") val id: String,
    @SerializedName("name") val name: String,
    @SerializedName("cover_url") val coverUrl: String? = null,
)

data class VideoImageCollectionDto(
    @SerializedName("id") val id: String,
    @SerializedName("name") val name: String,
    @SerializedName("cover_url") val coverUrl: String? = null,
)

data class UserStateDto(
    @SerializedName("is_liked") val isLiked: Boolean = false,
    @SerializedName("is_favorited") val isFavorited: Boolean = false,
    @SerializedName("is_disliked") val isDisliked: Boolean = false,
    @SerializedName("watch_seconds") val watchSeconds: Int = 0,
)

data class ActionTogglePayload(
    @SerializedName("action") val action: String,
    @SerializedName("enabled") val enabled: Boolean,
)

data class RecordHistoryRequest(
    @SerializedName("video_id") val videoId: String,
    @SerializedName("watch_seconds") val watchSeconds: Int,
    @SerializedName("completed") val completed: Boolean,
)

data class ServerEndpoint(
    val baseUrl: String,
    val lastSuccessAt: Long,
)

data class SessionTokens(
    val accessToken: String,
    val refreshToken: String,
)

data class UserProfileDto(
    @SerializedName("username") val username: String = "",
    @SerializedName("email") val email: String? = null,
    @SerializedName("role") val role: String = "",
    @SerializedName("created_at") val createdAt: String? = null,
)

sealed class AppRootState {
    data object Loading : AppRootState()
    data object NeedServer : AppRootState()
    data object NeedLogin : AppRootState()
    data class Ready(val baseUrl: String, val accessToken: String) : AppRootState()
}

data class TvAuthCreateEnvelope(
    @SerializedName("code") val code: Int = -1,
    @SerializedName("msg") val msg: String = "",
    @SerializedName("data") val data: TvAuthSessionCreatePayload? = null,
)

data class TvAuthStatusEnvelope(
    @SerializedName("code") val code: Int = -1,
    @SerializedName("msg") val msg: String = "",
    @SerializedName("data") val data: TvAuthSessionStatusPayload? = null,
)

class AppException(message: String, val code: Int = -1) : RuntimeException(message)

class AuthExpiredException : RuntimeException("登录已失效，请重新登录")
