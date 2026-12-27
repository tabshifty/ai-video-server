package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

data class TvSeriesCatalog(val items: List<TvSeries>)

data class TvSeries(
    val id: String = "",
    val title: String = "",
    val description: String = "",
    val year: Int = 0,
    val rating: Double = 0.0,
    val actors: List<String> = emptyList(),
    val genres: List<String> = emptyList(),
    val poster: String = "",
    val backdrop: String = "",
    val favorite: Boolean = false,
    val completed: Boolean = false,
    @SerializedName("created_at") val created: String = "",
    @SerializedName("watched_order") val watchedOrder: Long = 0L,
    @SerializedName("resume_video") val resumeVideo: String? = null,
    @SerializedName("resume_season") val resumeSeason: Int = 0,
    @SerializedName("resume_number") val resumeNumber: Int = 0,
    @SerializedName("resume_seconds") val resumeSeconds: Int = 0,
    val episodes: List<TvSeriesEpisode> = emptyList(),
)

data class TvSeriesEpisode(
    val id: String = "",
    val title: String = "",
    val description: String = "",
    val season: Int = 0,
    val number: Int = 0,
    val still: String = "",
    val playable: Boolean = false,
    val seconds: Int = 0,
    val duration: Int = 0,
    val completed: Boolean = false,
    @SerializedName("video_id") val videoId: String? = null,
    @SerializedName("season_end") val seasonEnd: Boolean = false,
    @SerializedName("watched_order") val watchedOrder: Long = 0L,
    @SerializedName("skip_segments") val skipSegments: List<TvSkipSegment?>? = null,
    val revision: Int = 0,
) {
    val label get() = "第 $season 季 · 第 $number 集"
    fun startRequest() = TvSeriesStart(id, requireNotNull(videoId), revision.takeIf { it > 0 })
}

data class TvSeriesStart(
    @SerializedName("episode_id") val episodeId: String,
    @SerializedName("video_id") val videoId: String,
    val revision: Int?,
)

data class TvSkipSegment(
    val kind: String = "",
    @SerializedName("start_ms") val startMs: Long = -1L,
    @SerializedName("end_ms") val endMs: Long = -1L,
    val automatic: Boolean = false,
)

data class TvSeriesReport(
    val session: String,
    val sequence: Int,
    val seconds: Int,
    val duration: Int,
    val completed: Boolean,
)
