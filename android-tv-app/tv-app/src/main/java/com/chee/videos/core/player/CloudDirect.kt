@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.core.player

import android.net.Uri
import androidx.annotation.Keep
import androidx.media3.common.C
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.exoplayer.upstream.DefaultLoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy
import androidx.media3.datasource.ByteArrayDataSource
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSourceInputStream
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.TransferListener
import com.google.gson.Gson
import com.google.gson.annotations.SerializedName
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.ResponseBody
import java.io.IOException
import java.io.InterruptedIOException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

private val cdnHost = Regex("cpats[0-9]+\\.115\\.com")
private val qualityId = Regex("[0-9a-f]{16}")
private val streamPath = Regex("""(index\.m3u8|[0-9]+\.ts)(?:\?quality=([a-f0-9]{16})(?:&track=(video|a[1-9][0-9]?))?)?""")

private fun streamQuery(quality: String, track: String): String = when {
    quality.isBlank() -> ""
    track.isBlank() -> "?quality=$quality"
    else -> "?quality=$quality&track=$track"
}

@Keep
internal data class DirectManifest(
    val playlist: String,
    val parts: List<String>,
    @SerializedName("user_agent") val agent: String,
    val quality: String,
) {
    fun valid(requested: String, track: String = ""): Boolean {
        if (requested.isNotEmpty() && requested != quality) return false
        if (quality.isNotEmpty() && !qualityId.matches(quality)) return false
        if (agent.isBlank() || agent.any { it.code !in 32..126 } || parts.isEmpty()) return false
        val suffix = streamQuery(quality, track)
        val lines = playlist.lineSequence().filter { it.isNotBlank() && !it.startsWith('#') }
        if (!playlist.startsWith("#EXTM3U") || !playlist.contains("#EXT-X-ENDLIST") ||
            playlist.contains("URI=", ignoreCase = true) ||
            lines.toList() != parts.indices.map { "$it.ts$suffix" }
        ) return false
        return parts.all {
            val url = it.toHttpUrlOrNull() ?: return@all false
            url.isHttps && cdnHost.matches(url.host) && url.port == 443 &&
                url.username.isEmpty() && url.password.isEmpty()
        }
    }
}

// 生命周期与本次 MediaSource 一致。地址仅驻留内存，播放器始终使用项目内的分片路径。
internal class DirectSession(private val track: String = "", private val load: (String) -> DirectManifest?) {
    private var manifest: DirectManifest? = null

    private fun checkCancellation() {
        if (Thread.currentThread().isInterrupted) throw InterruptedIOException()
    }

    private fun checked(quality: String): DirectManifest? {
        val result = try {
            load(quality)?.takeIf { it.valid(quality, track) }
        } catch (_: IOException) {
            null
        } catch (_: RuntimeException) {
            // 旧服务端、非 JSON 响应或不完整的清单都走原有代理。
            null
        }
        checkCancellation()
        return result
    }

    @Synchronized
    fun start(quality: String): String? {
        manifest = checked(quality)
        return manifest?.playlist
    }

    @Synchronized
    fun part(index: Int, quality: String? = null, fetch: (String, String) -> ByteArray?): ByteArray? {
        val first = manifest ?: return null
        if (quality != null && first.quality != quality) return null
        val url = first.parts.getOrNull(index) ?: return null
        try {
            fetch(url, first.agent)?.let { return it }
            // Media3 拖动时会中断旧的加载线程，取消不代表地址过期。
            checkCancellation()
            val fresh = checked(first.quality)?.takeIf { it.playlist == first.playlist }
            val data = fresh?.let { fetch(it.parts[index], it.agent) }
            checkCancellation()
            manifest = if (data == null) null else fresh
            return data
        } catch (_: OversizedDirectPart) {
            // 重新签发不会改变大小，直接交给项目代理确认并记录失败原因。
            checkCancellation()
            manifest = null
            return null
        }
    }
}

// 主清单由项目代理提供。视频和各音轨可以同时请求同序号分片，不能共享清单或刷新锁。
internal class DirectStreams(
    private val requested: String,
    private val load: (String) -> DirectManifest?,
) {
    private val sessions = ConcurrentHashMap<String, DirectSession>()

    fun playlist(path: String): String? {
        val (file, quality, track) = streamPath.matchEntire(path)?.destructured ?: return null
        if (file != "index.m3u8" || (requested.isNotEmpty() && requested != quality)) return null
        if (track.isEmpty() && quality != requested) return null
        return sessions.computeIfAbsent(track) {
            DirectSession(track) { id -> load(streamQuery(id, track)) }
        }.start(quality)
    }

    fun part(path: String, fetch: (String, String) -> ByteArray?): ByteArray? {
        val (file, quality, track) = streamPath.matchEntire(path)?.destructured ?: return null
        val number = file.removeSuffix(".ts").toIntOrNull() ?: return null
        return sessions[track]?.part(number, quality, fetch)
    }
}

// 独立客户端不继承项目鉴权、Cookie、日志拦截器及重定向。
private val cdn = OkHttpClient.Builder()
    .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
    .connectTimeout(4, TimeUnit.SECONDS).readTimeout(8, TimeUnit.SECONDS)
    .callTimeout(15, TimeUnit.SECONDS).build()

private const val MAX_SEGMENT_BYTES = 32L shl 20
private class OversizedDirectPart : Exception()

internal fun readDirectPart(body: ResponseBody): ByteArray? {
    val size = body.contentLength()
    if (size > MAX_SEGMENT_BYTES) throw OversizedDirectPart()
    if (size < 188L || size % 188 != 0L) return null
    // 先检查长度，再读进唯一的目标数组，避免大分片在内存里保留两份。
    val bytes = ByteArray(size.toInt())
    val source = body.source()
    var offset = 0
    while (offset < bytes.size) {
        val n = source.read(bytes, offset, bytes.size - offset)
        if (n <= 0) return null
        offset += n
    }
    return bytes.takeIf { it[0] == 0x47.toByte() && source.exhausted() }
}

private fun fetchPart(url: String, agent: String): ByteArray? {
    val request = Request.Builder().url(url).header("User-Agent", agent).header("Accept-Encoding", "identity").build()
    return try {
        cdn.newCall(request).execute().use { response ->
            if (response.code != 200) return null
            response.body?.let(::readDirectPart)
        }
    } catch (_: IOException) {
        null
    }
}

private val cloudSegmentPath = Regex("""/cloud/[0-9]+\.ts$""")

internal fun isOversizedCloudResponse(path: String, status: Int, headers: Map<String, List<String>>): Boolean =
    status == 502 && cloudSegmentPath.containsMatchIn(path) &&
        headers.any { (name, values) -> name.equals("X-Cloud-Error", ignoreCase = true) && "segment_too_large" in values }

// 超限分片直接触发来源回退。普通分片、字幕和网络中断保留默认重试。
private object CloudLoadPolicy : DefaultLoadErrorHandlingPolicy() {
    override fun getRetryDelayMsFor(loadErrorInfo: LoadErrorHandlingPolicy.LoadErrorInfo): Long {
        val response = loadErrorInfo.exception as? HttpDataSource.InvalidResponseCodeException
            ?: return super.getRetryDelayMsFor(loadErrorInfo)
        val status = response.responseCode
        val path = loadErrorInfo.loadEventInfo.dataSpec.uri.path.orEmpty()
        if (isOversizedCloudResponse(path, status, response.headerFields)) return C.TIME_UNSET
        if ((status == 401 || status == 403 || status == 404 || status == 502) &&
            (path.endsWith("/cloud/index.m3u8") || path.endsWith("/cloud/original"))
        ) {
            return C.TIME_UNSET
        }
        return super.getRetryDelayMsFor(loadErrorInfo)
    }
}

internal fun longFormMediaSourceFactory(proxy: DataSource.Factory, sourceUrl: String): DefaultMediaSourceFactory {
    val factory = DefaultMediaSourceFactory(cloudPlaybackFactory(proxy, sourceUrl))
    val path = sourceUrl.substringBefore('?')
    if (path.endsWith("/cloud/index.m3u8") || path.endsWith("/cloud/original")) {
        factory.setLoadErrorHandlingPolicy(CloudLoadPolicy)
    }
    return factory
}

internal fun cloudPlaybackFactory(
    proxy: DataSource.Factory,
    sourceUrl: String,
): DataSource.Factory {
    val index = sourceUrl.toHttpUrlOrNull() ?: return proxy
    if (!index.encodedPath.endsWith("/cloud/index.m3u8")) return proxy
    val directory = sourceUrl.substringBeforeLast('/') + "/"
    val streams = DirectStreams(index.queryParameter("quality").orEmpty()) { query ->
        val endpoint = directory + "direct.json" + query
        val spec = DataSpec.Builder().setUri(endpoint).build()
        DataSourceInputStream(proxy.createDataSource(), spec).bufferedReader().use {
            Gson().fromJson(it, DirectEnvelope::class.java)?.data
        }
    }
    return DataSource.Factory {
        object : DataSource {
            private var active: DataSource? = null
            private val listeners = mutableListOf<TransferListener>()
            override fun addTransferListener(listener: TransferListener) { listeners += listener }
            override fun getUri(): Uri? = active?.uri
            override fun getResponseHeaders(): Map<String, List<String>> = active?.responseHeaders.orEmpty()
            override fun read(buffer: ByteArray, offset: Int, length: Int) =
                checkNotNull(active).read(buffer, offset, length)
            override fun close() {
                active?.close()
                active = null
            }
            override fun open(dataSpec: DataSpec): Long {
                val uri = dataSpec.uri.toString()
                val path = uri.removePrefix(directory)
                val bytes = when {
                    !uri.startsWith(directory) -> null
                    path.startsWith("index.m3u8") -> streams.playlist(path)?.toByteArray()
                    else -> streams.part(path, ::fetchPart)
                }
                val source = if (bytes == null) proxy.createDataSource() else ByteArrayDataSource(bytes)
                active = source
                listeners.forEach(source::addTransferListener)
                return source.open(dataSpec)
            }
        }
    }
}

@Keep
private class DirectEnvelope(val data: DirectManifest?)
