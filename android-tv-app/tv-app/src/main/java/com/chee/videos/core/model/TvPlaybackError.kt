package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

data class TvPlaybackError(
    @SerializedName("video_id") val videoId: String,
    val entry: String,
    val device: String,
    val version: String,
    @SerializedName("position_ms") val positionMs: Long,
    val retries: Int,
    val code: String,
    val cause: String,
    @SerializedName("http_status") val httpStatus: Int,
)
