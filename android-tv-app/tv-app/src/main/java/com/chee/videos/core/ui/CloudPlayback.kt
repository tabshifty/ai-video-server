package com.chee.videos.core.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.CloudQuality
import com.chee.videos.core.model.cloudQualityUrl
import com.google.gson.Gson
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withTimeoutOrNull
import retrofit2.HttpException

private const val noSources = "在线转码和原画均不可用，请稍后重试"

private fun probeError(error: HttpException): String {
    val body = error.response()?.errorBody() ?: return noSources
    return runCatching {
        val result = body.charStream().use { Gson().fromJson(it, ApiEnvelope::class.java) }
        result.msg.takeIf { result.code == 502 && it.startsWith("在线转码") && it.length <= 160 }
    }.getOrNull() ?: noSources
}

class CloudPlayback internal constructor(private val defaultUrl: String?) {
    val isCloud = defaultUrl?.endsWith("/cloud/index.m3u8") == true
    var loading by mutableStateOf(isCloud)
        private set
    var failure by mutableStateOf<String?>(null)
        private set
    var revision by mutableStateOf(0)
        private set
    var choices by mutableStateOf(emptyList<CloudQuality>())
        private set
    var selection by mutableStateOf("")
        private set
    private val failed = mutableSetOf<String>()
    private val highest get() = choices.firstOrNull { it.id != "original" }
    val url get() = if (loading || failure != null) null else cloudQualityUrl(defaultUrl, selection)
    val selectedId get() = selection.ifEmpty { highest?.id.orEmpty() }
    val switchMessage get() = if (selection == "original") "在线画质不可用，已切换到原画" else "该画质播放失败，已切回最高在线画质"

    fun playbackError(message: String): String = when {
        "original" in failed && failed.size > 1 -> "在线转码和原画均播放失败，$message"
        "original" in failed && highest == null -> "没有可用的在线转码，原画播放失败，$message"
        else -> message
    }

    internal fun applyQualities(result: Result<List<CloudQuality>>) {
        val error = result.exceptionOrNull()
        choices = result.getOrNull().orEmpty()
        failure = when {
            error is HttpException && error.code() == 502 -> probeError(error)
            result.isSuccess && choices.isEmpty() -> noSources
            // 旧服务端缺少画质接口，探测超时也允许尝试原有播放入口。
            else -> null
        }
        selection = if (choices.isNotEmpty() && highest == null) "original" else ""
        failed.clear()
        loading = false
    }

    fun retry() {
        if (!isCloud || loading) return
        failure = null
        loading = true
        revision++
    }

    fun select(id: String) {
        if (id != selectedId && choices.any { it.id == id }) {
            failed.clear()
            selection = id
        }
    }

    // 旧服务端可能只下发视频。自动档只回退一次，尊重手动选择及原画失败后的在线回退。
    fun recoverMissingAudio(): Boolean {
        if (!isCloud || selection.isNotEmpty() || "original" in failed || choices.none { it.id == "original" }) return false
        failed += selectedId
        selection = "original"
        return true
    }

    // 同一轮播放中每种来源只尝试一次。手动选档或重新探测后才允许再次尝试。
    fun fallback(): Boolean {
        if (!isCloud || choices.isEmpty()) return false
        failed += selectedId
        selection = when {
            highest?.id?.let { it !in failed } == true -> ""
            "original" !in failed && choices.any { it.id == "original" } -> "original"
            else -> return false
        }
        return true
    }
}

@Composable
internal fun rememberCloudPlayback(
    defaultUrl: String?,
    load: suspend () -> Result<List<CloudQuality>>,
): CloudPlayback {
    val state = remember(defaultUrl) { CloudPlayback(defaultUrl) }
    LaunchedEffect(state, state.revision) {
        if (state.isCloud) {
            val result = withTimeoutOrNull(8_000L) { load() }
            ensureActive()
            state.applyQualities(result ?: Result.failure(java.io.InterruptedIOException()))
        }
    }
    return state
}
