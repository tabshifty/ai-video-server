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
    val diagnostics: TvPlaybackDiagnostics? = null,
)

data class TvPlaybackDiagnostics(
    @SerializedName("video_decoder") val videoDecoder: String? = null,
    @SerializedName("video_mime") val videoMime: String? = null,
    @SerializedName("video_codec") val videoCodec: String? = null,
    val width: Int? = null,
    val height: Int? = null,
    @SerializedName("frame_rate") val frameRate: Float? = null,
    @SerializedName("audio_decoder") val audioDecoder: String? = null,
    @SerializedName("audio_mime") val audioMime: String? = null,
    @SerializedName("audio_codec") val audioCodec: String? = null,
    val channels: Int? = null,
    @SerializedName("sample_rate") val sampleRate: Int? = null,
    @SerializedName("failed_track") val failedTrack: String? = null,
    @SerializedName("format_support") val formatSupport: String? = null,
    @SerializedName("diagnostic_code") val diagnosticCode: Int? = null,
)
