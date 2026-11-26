package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

data class TvDramaCard(val id: String, val title: String, @SerializedName("cover_url") val coverUrl: String = "")
data class TvDramaCatalog(val items: List<TvDramaCard> = emptyList(), val total: Int = 0)
data class TvDramaEpisode(
    @SerializedName("video_id") val videoId: String,
    @SerializedName("episode_no") val episodeNo: Int,
    val title: String = "",
    @SerializedName("duration_seconds") val durationSeconds: Int = 0,
    @SerializedName("thumbnail_url") val thumbnailUrl: String = "",
)
data class TvDramaDetail(
    val id: String,
    val title: String,
    val episodes: List<TvDramaEpisode> = emptyList(),
    @SerializedName("resume_video_id") val resumeVideoId: String = "",
    @SerializedName("resume_seconds") val resumeSeconds: Int = 0,
)
data class TvDramaProgress(
    @SerializedName("video_id") val videoId: String,
    @SerializedName("watch_seconds") val watchSeconds: Int,
    val completed: Boolean,
)
