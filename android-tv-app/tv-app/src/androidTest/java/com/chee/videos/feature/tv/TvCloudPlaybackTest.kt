package com.chee.videos.feature.tv

import androidx.activity.compose.setContent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import com.chee.videos.core.model.CloudQuality
import com.chee.videos.core.ui.rememberCloudPlayback
import com.chee.videos.tv.TvMainActivity
import java.net.InetAddress
import java.net.ServerSocket
import java.net.SocketException
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.concurrent.thread
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class TvCloudPlaybackTest {
    @get:Rule val rule = createAndroidComposeRule<TvMainActivity>()

    @Test fun onlyOriginalSkipsBothManifests() {
        assertRequests(false, listOf("original"))
    }

    @Test fun failedManifestFallsBackWithoutRepeatedRequests() {
        assertRequests(true, listOf("direct.json", "index.m3u8", "original"))
    }

    private fun assertRequests(online: Boolean, expected: List<String>) {
        val requests = CopyOnWriteArrayList<String>()
        val exhausted = AtomicBoolean()
        ServerSocket(0, 4, InetAddress.getByName("127.0.0.1")).use { server ->
            thread(isDaemon = true) {
                while (!server.isClosed) {
                    val socket = try {
                        server.accept()
                    } catch (e: SocketException) {
                        if (server.isClosed) break else throw e
                    }
                    socket.use connection@{ client ->
                        client.soTimeout = 5000
                        val input = client.getInputStream().bufferedReader()
                        val path = input.readLine()?.split(" ")?.get(1) ?: return@connection
                        while (!input.readLine().isNullOrEmpty()) Unit
                        requests.add(path.substringAfterLast('/'))
                        // 用 404 结束原画请求，验证不会反向再取转码清单。
                        val status = if (path.endsWith("/original")) "404 Not Found" else "502 Bad Gateway"
                        client.getOutputStream().write("HTTP/1.1 $status\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray())
                    }
                }
            }
            val base = "http://127.0.0.1:" + server.localPort + "/videos/test/cloud/index.m3u8"
            rule.runOnUiThread {
                rule.activity.setContent {
                    var attempt by remember { mutableStateOf(0) }
                    val cloud = rememberCloudPlayback(base) {
                        delay(200)
                        Result.success(buildList {
                            if (online) add(CloudQuality("1234567890abcdef", "1080P"))
                            add(CloudQuality("original", "原画"))
                        })
                    }
                    cloud.url?.let { url ->
                        TvLongFormMedia3Player(
                            sourceUrl = url, mediaId = "test", title = "测试片", accessToken = "",
                            retryKey = attempt, retryCount = attempt, shouldPlay = true,
                            initialPositionMs = 0, tvSeekStepSeconds = 10,
                            onError = { _, _, _ ->
                                if (cloud.fallback()) attempt++ else exhausted.set(true)
                            },
                        )
                    }
                }
            }
            rule.waitUntil(15000) { exhausted.get() }
            assertEquals(expected, requests.toList())
        }
    }
}
