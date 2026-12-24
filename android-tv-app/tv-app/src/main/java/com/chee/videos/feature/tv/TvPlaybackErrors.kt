@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.os.Build
import android.util.Log
import androidx.compose.runtime.compositionLocalOf
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.media3.datasource.HttpDataSource
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.TvPlaybackError
import com.chee.videos.core.util.UrlBuilder
import com.chee.videos.tv.BuildConfig
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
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

internal data class TvFailure(
    val videoId: String, val entry: String, val positionMs: Long, val retries: Int,
    val code: String, val cause: String, val httpStatus: Int,
) {
    fun payload(model: String, version: String): TvPlaybackError {
        val device = model.trim().takeIf {
            it.matches(devicePattern) && !secretPattern.containsMatchIn(it)
        } ?: "未知设备"
        return TvPlaybackError(videoId, entry, device, version, positionMs, retries, code, cause, httpStatus)
    }
}

// 异常消息、请求头和媒体地址可能包含临时凭据，只保留异常类名与状态码。
internal fun tvFailure(
    videoId: String, entry: String, positionMs: Long, retries: Int, code: String, cause: Throwable? = null,
): TvFailure {
    val chain = generateSequence(cause) { it.cause }.take(8).toList()
    val status = chain.filterIsInstance<HttpDataSource.InvalidResponseCodeException>().firstOrNull()?.responseCode
    val type = chain.lastOrNull()?.javaClass?.simpleName.orEmpty()
        .takeIf { it.matches(causePattern) && !secretPattern.containsMatchIn(it) }.orEmpty()
    return TvFailure(videoId, entry, positionMs.coerceAtLeast(0), retries.coerceIn(0, 10000), code, type, status ?: 0)
}

internal interface PlaybackErrorApi {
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
