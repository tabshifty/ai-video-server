@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.content.Context
import android.os.Handler
import android.os.SystemClock
import android.util.Pair
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.MimeTypes
import androidx.media3.exoplayer.Renderer
import androidx.media3.exoplayer.audio.AudioRendererEventListener
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.mediacodec.MediaCodecSelector
import androidx.media3.exoplayer.trackselection.DefaultTrackSelector
import androidx.media3.exoplayer.trackselection.ExoTrackSelection
import com.chee.videos.core.player.normalizeLongFormLanguageCode
import java.util.concurrent.atomic.AtomicLong

internal data class TvCloudAudioFormat(
    val mime: String?, val language: String?, val channels: Int, val roles: Int,
) {
    constructor(format: Format) : this(format.sampleMimeType, format.language, format.channelCount, format.roleFlags)

    fun compatibilityScore(candidate: TvCloudAudioFormat): Int {
        when (mime) {
            MimeTypes.AUDIO_DTS, MimeTypes.AUDIO_DTS_HD, MimeTypes.AUDIO_TRUEHD,
            MimeTypes.AUDIO_AC3, MimeTypes.AUDIO_E_AC3, MimeTypes.AUDIO_E_AC3_JOC -> Unit
            else -> return 0
        }
        val lang = normalizeLongFormLanguageCode(language)
        if (lang.isBlank() || lang == "und" || lang != normalizeLongFormLanguageCode(candidate.language) ||
            candidate.mime != MimeTypes.AUDIO_AAC || candidate.roles != roles) return 0
        return when (candidate.channels) {
            channels -> 2
            2 -> 1
            else -> 0
        }
    }
}

// 在 Media3 第一次选轨时确定兼容轨，避免起播后再更换解码器。手选覆盖仍由 Media3 最后应用。
internal class TvCloudTrackSelector(context: Context) : DefaultTrackSelector(context) {
    override fun selectAudioTrack(
        mappedTrackInfo: MappedTrackInfo,
        rendererFormatSupports: Array<Array<IntArray>>,
        rendererMixedMimeTypeAdaptationSupports: IntArray,
        params: Parameters,
    ): Pair<ExoTrackSelection.Definition, Int>? {
        val selected = super.selectAudioTrack(
            mappedTrackInfo, rendererFormatSupports, rendererMixedMimeTypeAdaptationSupports, params,
        ) ?: return null
        val renderer = selected.second
        val base = TvCloudAudioFormat(selected.first.group.getFormat(selected.first.tracks.first()))
        val groups = mappedTrackInfo.getTrackGroups(renderer)
        var best = selected
        var score = 0
        for (g in 0 until groups.length) {
            val group = groups[g]
            for (t in 0 until group.length) {
                if (mappedTrackInfo.getTrackSupport(renderer, g, t) != C.FORMAT_HANDLED) continue
                val rank = base.compatibilityScore(TvCloudAudioFormat(group.getFormat(t)))
                if (rank > score) {
                    best = Pair(ExoTrackSelection.Definition(group, t), renderer)
                    score = rank
                }
            }
        }
        return best
    }
}

internal class TvAudioPreroll {
    private var waitingSince: Long? = null

    fun ready(nowMs: Long, playing: Boolean, queued: Boolean): Boolean {
        if (playing || queued) {
            waitingSince = null
            return true
        }
        val start = waitingSince ?: nowMs.also { waitingSince = it }
        return nowMs - start >= 1_500L
    }
}

internal class TvCloudRenderers(context: Context, offset: AtomicLong) : TvTextRenderers(context, offset) {
    override fun buildAudioRenderers(
        context: Context, extensionRendererMode: Int, mediaCodecSelector: MediaCodecSelector,
        enableDecoderFallback: Boolean, audioSink: AudioSink, eventHandler: Handler,
        eventListener: AudioRendererEventListener, out: ArrayList<Renderer>,
    ) {
        val start = out.size
        super.buildAudioRenderers(context, extensionRendererMode, mediaCodecSelector, true,
            audioSink, eventHandler, eventListener, out)
        for (i in start until out.size) {
            val renderer = out[i]
            val preroll = TvAudioPreroll()
            out[i] = object : Renderer by renderer {
                // Media3 有输入样本时即可报告就绪。起播或暂停时等实际音频入队，正常播放不中断。
                override fun isReady(): Boolean = renderer.isReady && preroll.ready(
                    SystemClock.elapsedRealtime(), renderer.state == Renderer.STATE_STARTED, audioSink.hasPendingData(),
                )
            }
        }
    }
}
