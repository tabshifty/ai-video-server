@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.media.MediaCodec
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Timeline
import androidx.media3.common.Tracks
import androidx.media3.exoplayer.DecoderReuseEvaluation
import androidx.media3.exoplayer.ExoPlaybackException
import androidx.media3.exoplayer.analytics.AnalyticsListener
import androidx.media3.exoplayer.mediacodec.MediaCodecDecoderException
import androidx.media3.exoplayer.mediacodec.MediaCodecRenderer.DecoderInitializationException
import com.chee.videos.core.model.TvPlaybackDiagnostics

private val diagnosticPattern = Regex(
    """(?:android\.media\.MediaCodec\.error_|androidx\.media3\.exoplayer\.mediacodec\.MediaCodecRenderer_)(neg_)?(\d{1,10})""",
)

internal fun tvDecoderDiagnosticCode(info: String?): Int? {
    val match = diagnosticPattern.matchEntire(info ?: return null) ?: return null
    val sign = if (match.groupValues[1].isEmpty()) "" else "-"
    return (sign + match.groupValues[2]).toIntOrNull()
}

// 每次构造 MediaItem 时新建，迟到的回调只能更新对应媒体项的诊断。
internal class TvCodecState {
    var videoDecoder: String? = null
    var audioDecoder: String? = null
    var video: Format? = null
    var audio: Format? = null

    fun snapshot(error: PlaybackException): TvPlaybackDiagnostics {
        val renderer = (error as? ExoPlaybackException)?.takeIf { it.type == ExoPlaybackException.TYPE_RENDERER }
        val format = renderer?.rendererFormat
        val chain = generateSequence(error.cause) { it.cause }.take(8).toList()
        val init = chain.filterIsInstance<DecoderInitializationException>().firstOrNull()
        val decoder = chain.filterIsInstance<MediaCodecDecoderException>().firstOrNull()
        val component = init?.codecInfo ?: decoder?.codecInfo
        val mime = format?.sampleMimeType ?: init?.mimeType ?: component?.mimeType
        val track = mime?.substringBefore('/')?.takeIf { it == "video" || it == "audio" }
        // 初始化失败时可能还没收到解码器和输入格式回调，优先使用出错渲染器的现场。
        val v = format?.takeIf { track == "video" } ?: video
        val a = format?.takeIf { track == "audio" } ?: audio
        val code = chain.filterIsInstance<MediaCodec.CodecException>().firstOrNull()?.errorCode
            ?: decoder?.errorCode?.takeIf { it != 0 }
            ?: tvDecoderDiagnosticCode(init?.diagnosticInfo ?: decoder?.diagnosticInfo)
        return TvPlaybackDiagnostics(
            videoDecoder = component?.name?.takeIf { track == "video" } ?: videoDecoder,
            videoMime = v?.sampleMimeType ?: mime?.takeIf { track == "video" },
            videoCodec = v?.codecs, width = v?.width, height = v?.height, frameRate = v?.frameRate,
            audioDecoder = component?.name?.takeIf { track == "audio" } ?: audioDecoder,
            audioMime = a?.sampleMimeType ?: mime?.takeIf { track == "audio" },
            audioCodec = a?.codecs, channels = a?.channelCount, sampleRate = a?.sampleRate,
            diagnosticCode = code, failedTrack = track,
            formatSupport = if (format == null || track == null) null else when (renderer.rendererFormatSupport) {
                C.FORMAT_HANDLED -> "handled"
                C.FORMAT_EXCEEDS_CAPABILITIES -> "exceeds"
                C.FORMAT_UNSUPPORTED_TYPE -> "type"
                C.FORMAT_UNSUPPORTED_SUBTYPE -> "subtype"
                C.FORMAT_UNSUPPORTED_DRM -> "drm"
                else -> null
            },
        )
    }
}

internal fun AnalyticsListener.EventTime.playbackItem(): MediaItem? {
    if (windowIndex in 0 until timeline.windowCount) {
        return timeline.getWindow(windowIndex, Timeline.Window()).mediaItem
    }
    if (currentWindowIndex in 0 until currentTimeline.windowCount) {
        return currentTimeline.getWindow(currentWindowIndex, Timeline.Window()).mediaItem
    }
    return null
}

internal fun AnalyticsListener.EventTime.codecState(): TvCodecState? =
    when (val tag = playbackItem()?.localConfiguration?.tag) {
        is TvShortPlaybackAttempt -> tag.codecs
        is TvCodecState -> tag
        else -> null
    }

// 监听器自身不保存播放数据，可供多个播放器共用。
internal object TvCodecEvents : AnalyticsListener {
    override fun onTracksChanged(eventTime: AnalyticsListener.EventTime, tracks: Tracks) {
        val state = eventTime.codecState() ?: return
        for (group in tracks.groups) {
            val index = (0 until group.length).firstOrNull { group.isTrackSelected(it) } ?: continue
            when (group.type) {
                C.TRACK_TYPE_VIDEO -> if (state.video == null) state.video = group.getTrackFormat(index)
                C.TRACK_TYPE_AUDIO -> if (state.audio == null) state.audio = group.getTrackFormat(index)
            }
        }
    }

    override fun onVideoInputFormatChanged(
        eventTime: AnalyticsListener.EventTime, format: Format, decoderReuseEvaluation: DecoderReuseEvaluation?,
    ) {
        eventTime.codecState()?.video = format
    }

    override fun onAudioInputFormatChanged(
        eventTime: AnalyticsListener.EventTime, format: Format, decoderReuseEvaluation: DecoderReuseEvaluation?,
    ) {
        eventTime.codecState()?.audio = format
    }

    override fun onVideoDecoderInitialized(
        eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long,
    ) {
        eventTime.codecState()?.videoDecoder = decoderName
    }

    override fun onAudioDecoderInitialized(
        eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long,
    ) {
        eventTime.codecState()?.audioDecoder = decoderName
    }
}
