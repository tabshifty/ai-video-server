@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.content.Context
import android.os.Handler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.currentStateAsState
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.datasource.DataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.LoadEventInfo
import androidx.media3.exoplayer.source.MediaLoadData
import androidx.media3.exoplayer.source.MediaSource
import androidx.media3.exoplayer.source.MediaSourceEventListener
import androidx.media3.exoplayer.source.ProgressiveMediaSource
import androidx.media3.exoplayer.source.preload.PreloadMediaSource
import androidx.media3.exoplayer.upstream.DefaultBandwidthMeter
import com.chee.videos.core.util.UrlBuilder
import java.io.IOException
import kotlinx.coroutines.delay

@Composable
internal fun rememberTvShortPlayback(entry: TvShortPlaybackEntry, accessToken: String): TvShortPlayback {
    val context = LocalContext.current
    val dataSourceFactory = rememberTvPlaybackDataSource(accessToken)
    val report by rememberUpdatedState(LocalPlaybackErrors.current)
    return remember(context, dataSourceFactory, entry) {
        TvShortPlayback(context, dataSourceFactory, entry) { report(it) }
    }
}

/** 本地与投放各自持有实例。只接受页面确认的播放目标，不自行推进列表或会话。 */
internal class TvShortPlayback(
    context: Context,
    dataSourceFactory: DataSource.Factory,
    entry: TvShortPlaybackEntry,
    report: (TvFailure) -> Unit,
) {
    private val loadControl = DefaultLoadControl.Builder()
        .setBufferDurationsMs(
            DefaultLoadControl.DEFAULT_MIN_BUFFER_MS,
            DefaultLoadControl.DEFAULT_MAX_BUFFER_MS,
            1_000,
            DefaultLoadControl.DEFAULT_BUFFER_FOR_PLAYBACK_AFTER_REBUFFER_MS,
        ).build()
    private val bandwidth = DefaultBandwidthMeter.getSingletonInstance(context)
    val player = ExoPlayer.Builder(context, DefaultRenderersFactory(context).setEnableDecoderFallback(true))
        .setLoadControl(loadControl)
        .setBandwidthMeter(bandwidth)
        .build()
    private val sources = ProgressiveMediaSource.Factory(dataSourceFactory)
        .setContinueLoadingCheckIntervalBytes(256 * 1024)
    // 预读只解析媒体并缓存压缩样本，和播放器共用播放线程、选轨、能力、内存分配器与鉴权。
    private val preloadSources = PreloadMediaSource.Factory(
        sources, TvShortPreloadControl(), checkNotNull(player.trackSelector), bandwidth,
        Array(player.rendererCount) { player.getRenderer(it).capabilities },
        loadControl.allocator, player.playbackLooper,
    )
    private val applicationHandler = Handler(player.applicationLooper)
    private val queue = TvShortSourceQueue<MediaSource>(entry, ::createSource) {
        (it as? PreloadMediaSource)?.releasePreloadMediaSource()
    }

    var renderedVideoId by mutableStateOf<String?>(null)
        private set

    private val diagnostics = TvShortPlaybackDiagnostics(report) { attempt ->
        if (queue.isCurrent(attempt)) renderedVideoId = attempt.videoId
    }.apply { attach(player) }

    private fun createSource(url: String, attempt: TvShortPlaybackAttempt, preload: Boolean): MediaSource {
        val item = MediaItem.Builder().setUri(url).setMediaId(attempt.videoId).setTag(attempt).build()
        if (!preload) return sources.createMediaSource(item)
        val source = preloadSources.createMediaSource(item)
        source.addEventListener(applicationHandler, object : MediaSourceEventListener {
            override fun onLoadError(
                windowIndex: Int,
                mediaPeriodId: MediaSource.MediaPeriodId?,
                loadEventInfo: LoadEventInfo,
                mediaLoadData: MediaLoadData,
                error: IOException,
                wasCanceled: Boolean,
            ) {
                // 只有仍在候选位的失败源才丢弃。正在播放的源由播放器正常重试、上报。
                queue.discardPreload(source)
            }
        })
        source.preload(0L)
        return source
    }

    fun switchTo(target: TvShortTarget, retries: Int = 0) {
        renderedVideoId = null
        queue.switchTo(target, retries) { source, attempt, preloaded ->
            diagnostics.sourcePrepared(attempt, preloaded)
            player.setMediaSource(source, true)
            if (player.playbackState == Player.STATE_IDLE) player.prepare()
        }
    }

    fun preload(target: TvShortTarget) = queue.preload(target)

    fun discardPreload() = queue.discardPreload()

    fun stop() {
        renderedVideoId = null
        player.stop()
        player.clearMediaItems()
        queue.clear()
    }

    fun release() {
        diagnostics.detach(player)
        // 预读释放消息需要先投递到播放器线程，再由 release 关闭线程。
        queue.clear()
        player.release()
    }
}

private class TvShortPreloadControl : PreloadMediaSource.PreloadControl {
    private var checks = 0

    override fun onSourcePrepared(mediaSource: PreloadMediaSource): Boolean {
        checks = 0
        return true
    }

    override fun onTracksSelected(mediaSource: PreloadMediaSource) = true

    // 目标为片头 1.5 秒。高码率或时间戳异常时也限制继续读取的次数。
    override fun onContinueLoadingRequested(mediaSource: PreloadMediaSource, bufferedPositionUs: Long) =
        bufferedPositionUs < 1_500_000L && ++checks < 16

    override fun onUsedByPlayer(mediaSource: PreloadMediaSource) = Unit
}

internal fun canPreloadTvShort(bufferedDurationMs: Long, bufferedPositionMs: Long, durationMs: Long) =
    bufferedDurationMs >= 3_000L || (durationMs > 0L && bufferedPositionMs >= durationMs)

@Composable
internal fun TvShortPreloadEffect(
    playback: TvShortPlayback,
    baseUrl: String,
    currentVideoId: String,
    nextVideoId: String?,
    isPlaying: Boolean,
) {
    val lifecycle by LocalLifecycleOwner.current.lifecycle.currentStateAsState()
    val foreground = lifecycle.isAtLeast(Lifecycle.State.RESUMED)
    val rendered = playback.renderedVideoId == currentVideoId
    LaunchedEffect(playback, baseUrl, currentVideoId, nextVideoId, foreground, rendered, isPlaying) {
        val player = playback.player
        if (player.currentMediaItem?.mediaId != currentVideoId) return@LaunchedEffect
        if (!foreground || nextVideoId.isNullOrBlank() || nextVideoId == currentVideoId || baseUrl.isBlank()) {
            playback.discardPreload()
            return@LaunchedEffect
        }
        if (!isPlaying || !rendered) {
            // 自然结束到服务端确认自动连播之间仍要保留下一条。
            if (player.playbackState != Player.STATE_ENDED) playback.discardPreload()
            return@LaunchedEffect
        }
        delay(350L)
        while (player.isPlaying &&
            !canPreloadTvShort(player.totalBufferedDuration, player.bufferedPosition, player.duration)
        ) {
            delay(500L)
        }
        if (player.isPlaying && player.currentMediaItem?.mediaId == currentVideoId) {
            val url = buildTvShortPlaybackSourceUrl(UrlBuilder.normalizeBaseUrl(baseUrl), nextVideoId)
            playback.preload(TvShortTarget(nextVideoId, url))
        }
    }
}
