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
) {
    val resumeSeconds: Int
        get() = if (completed || seconds < 30 || duration in 1..seconds) 0 else seconds
    val progress: Int
        get() = when {
            completed -> 100
            seconds > 0 && duration > 0 -> (seconds * 100L / duration).coerceIn(1, 99).toInt()
            else -> 0
        }
    val label get() = "第 $season 季 · 第 $number 集"
}

data class TvSeriesReport(
    val session: String,
    val sequence: Int,
    val seconds: Int,
    val duration: Int,
    val completed: Boolean,
)
