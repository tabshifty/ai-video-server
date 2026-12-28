@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.os.Build
import android.util.Log
import androidx.compose.runtime.compositionLocalOf
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.media3.datasource.HttpDataSource
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.TvPlaybackDiagnostics
import com.chee.videos.core.model.TvPlaybackError
import com.chee.videos.core.util.UrlBuilder
import com.chee.videos.tv.BuildConfig
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import retrofit2.Retrofit
import retrofit2.http.Body
import retrofit2.http.Header
import retrofit2.http.POST
import retrofit2.http.Url

internal val LocalPlaybackErrors = compositionLocalOf<(TvFailure) -> Unit> { {} }

private val videoIdPattern = Regex("(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}")
private val devicePattern = Regex("""[\p{L}\p{N} ._()+-]{1,80}""")
private val secretPattern = Regex("cookie|bearer|authorization|token", RegexOption.IGNORE_CASE)
private val causePattern = Regex("[A-Za-z0-9_]{1,65}(Exception|Error)")
private val decoderPattern = Regex("[A-Za-z0-9_.-]{1,96}")
private val codecPattern = Regex("[A-Za-z0-9_.-]{1,64}")
private val videoMimePattern = Regex("video/[a-z0-9.+_-]{1,48}")
private val audioMimePattern = Regex("audio/[a-z0-9.+_-]{1,48}")

private fun String?.safeLabel(pattern: Regex) = this?.takeIf {
    it.matches(pattern) && !secretPattern.containsMatchIn(it)
}

private fun TvPlaybackDiagnostics.sanitized(): TvPlaybackDiagnostics? = copy(
    videoDecoder = videoDecoder.safeLabel(decoderPattern),
    videoMime = videoMime.safeLabel(videoMimePattern),
    videoCodec = videoCodec.safeLabel(codecPattern),
    width = width?.takeIf { it in 1..32768 },
    height = height?.takeIf { it in 1..32768 },
    frameRate = frameRate?.takeIf { it > 0f && it <= 1000f },
    audioDecoder = audioDecoder.safeLabel(decoderPattern),
    audioMime = audioMime.safeLabel(audioMimePattern),
    audioCodec = audioCodec.safeLabel(codecPattern),
    channels = channels?.takeIf { it in 1..64 },
    sampleRate = sampleRate?.takeIf { it in 1..768000 },
    failedTrack = failedTrack?.takeIf { it == "video" || it == "audio" },
    formatSupport = formatSupport?.takeIf { it in listOf("handled", "exceeds", "type", "subtype", "drm") },
).takeUnless { it == TvPlaybackDiagnostics() }

internal data class TvFailure(
    val videoId: String, val entry: String, val positionMs: Long, val retries: Int,
    val code: String, val cause: String, val httpStatus: Int,
    val diagnostics: TvPlaybackDiagnostics? = null,
) {
    fun payload(model: String, version: String): TvPlaybackError {
        val device = model.trim().takeIf {
            it.matches(devicePattern) && !secretPattern.containsMatchIn(it)
        } ?: "未知设备"
        return TvPlaybackError(videoId, entry, device, version, positionMs, retries, code, cause, httpStatus, diagnostics)
    }
}

// 异常消息、请求头和媒体地址可能包含临时凭据，只保留异常类名与状态码。
internal fun tvFailure(
    videoId: String, entry: String, positionMs: Long, retries: Int, code: String, cause: Throwable? = null,
    diagnostics: TvPlaybackDiagnostics? = null,
): TvFailure {
    val chain = generateSequence(cause) { it.cause }.take(8).toList()
    val status = chain.filterIsInstance<HttpDataSource.InvalidResponseCodeException>().firstOrNull()?.responseCode
    val type = chain.lastOrNull()?.javaClass?.simpleName.orEmpty()
        .takeIf { it.matches(causePattern) && !secretPattern.containsMatchIn(it) }.orEmpty()
    return TvFailure(videoId, entry, positionMs.coerceAtLeast(0), retries.coerceIn(0, 10000), code, type,
        status ?: 0, diagnostics?.sanitized())
}

// 前台播放器准备或播放时向服务器让出后台取样带宽，遥控器交互不会重新计时。
internal suspend fun playbackHeartbeats(
    runtime: Flow<TvScreensaverRuntime>,
    session: String,
    send: suspend () -> Unit,
) {
    runtime.map { it.sessionKey == session && it.foreground && it.playbackBusy }
        .distinctUntilChanged()
        .collectLatest { playing ->
            if (!playing) return@collectLatest
            while (currentCoroutineContext().isActive) {
                try {
                    withTimeoutOrNull(5_000L) { send() }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    // 旧服务或离线时不打断播放，也不立即重试。
                }
                delay(20_000L)
            }
        }
}

internal interface PlaybackErrorApi {
    @POST
    suspend fun heartbeat(@Url url: String, @Header("Authorization") auth: String): ApiEnvelope<Map<String, Boolean>>

    @POST
    suspend fun send(
        @Url url: String,
        @Header("Authorization") auth: String,
        @Body report: TvPlaybackError,
    ): ApiEnvelope<Map<String, Boolean>>
}

// 与登录后的导航宿主共用生命周期，退出播放页不会取消刚提交的诊断。
@HiltViewModel
internal class TvPlaybackErrors @Inject constructor(retrofit: Retrofit) : ViewModel() {
    private val api = retrofit.create(PlaybackErrorApi::class.java)

    suspend fun observePlayback(base: String, token: String, runtime: Flow<TvScreensaverRuntime>) {
        val session = screensaverSessionKey(base, token) ?: return
        val url = UrlBuilder.normalizeBaseUrl(base) + "/api/v1/tv/playback-heartbeat"
        playbackHeartbeats(runtime, session) { api.heartbeat(url, "Bearer $token") }
    }

    fun report(base: String, token: String, failure: TvFailure) {
        if (!failure.videoId.matches(videoIdPattern)) return
        Log.w("TvPlayback", "播放错误 $failure")
        if (base.isBlank() || token.isBlank()) return
        viewModelScope.launch(Dispatchers.IO) {
            try {
                val payload = failure.payload("${Build.MANUFACTURER} ${Build.MODEL}", BuildConfig.VERSION_NAME)
                val result = api.send(UrlBuilder.normalizeBaseUrl(base) + "/api/v1/playback-errors", "Bearer $token", payload)
                if (result.data?.get("saved") != true) Log.w("TvPlayback", "服务器未保存播放错误记录")
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                Log.w("TvPlayback", "播放错误上报失败")
            }
        }
    }
}
