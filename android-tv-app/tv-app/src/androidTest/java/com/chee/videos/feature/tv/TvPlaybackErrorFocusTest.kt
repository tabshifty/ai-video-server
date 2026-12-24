package com.chee.videos.feature.tv

import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Box
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import com.chee.videos.core.di.AppModule
import com.chee.videos.core.model.TvSubtitlePreferenceMode
import okio.buffer
import okio.source
import org.json.JSONObject
import org.junit.Assert.assertFalse
import com.chee.videos.core.ui.TvErrorState
import com.chee.videos.tv.TvMainActivity
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import java.net.InetAddress
import java.net.ServerSocket
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.concurrent.thread

@OptIn(ExperimentalTestApi::class, ExperimentalComposeUiApi::class)
class TvPlaybackErrorFocusTest {
    @get:Rule val rule = createAndroidComposeRule<TvMainActivity>()

    @Test fun media3ReportsHttpFailureWithoutSourceUrl() {
        val requests = CopyOnWriteArrayList<String>()
        val reporter = TvPlaybackErrors(AppModule.provideRetrofit(AppModule.provideOkHttpClient()))
        val id = "722e73f9-12fe-44ca-96f6-17b65ce2ec94"
        ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { server ->
            thread(isDaemon = true) {
                // Media3 会在同一次播放内重试多个 HTTP 请求。
                while (!server.isClosed) {
                    val socket = try {
                        server.accept()
                    } catch (e: java.net.SocketException) {
                        if (server.isClosed) break else throw e
                    }
                    socket.use { client ->
                        client.soTimeout = 5000
                        val stream = client.source().buffer()
                        val request = stream.readUtf8LineStrict()
                        val headers = generateSequence { stream.readUtf8LineStrict() }.takeWhile { it.isNotEmpty() }.toList()
                        val response = if (request.startsWith("POST /api/v1/playback-errors ")) {
                            val size = headers.first { it.startsWith("Content-Length:", true) }.substringAfter(':').trim().toLong()
                            requests.add(stream.readUtf8(size))
                            val json = """{"code":0,"data":{"saved":true}}"""
                            "200 OK\r\nContent-Length: ${json.length}\r\nConnection: close\r\n\r\n$json"
                        } else {
                            "502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
                        }
                        client.getOutputStream().write("HTTP/1.1 $response".toByteArray())
                    }
                }
            }
            val base = "http://127.0.0.1:${server.localPort}"
            rule.runOnUiThread {
                rule.activity.setContent {
                    CompositionLocalProvider(LocalPlaybackErrors provides { reporter.report(base, "test-auth", it) }) {
                        TvLongFormMedia3Player(
                            sourceUrl = "$base/video.mp4?token=secret",
                            mediaId = id, title = "测试片", accessToken = "", retryKey = 3, retryCount = 2,
                            shouldPlay = true, initialPositionMs = 0, tvSeekStepSeconds = 10,
                        )
                    }
                }
            }
            rule.waitUntil(15000) { requests.isNotEmpty() }
            val body = requests.single()
            assertFalse(body.contains("secret") || body.contains("test-auth") || body.contains(base))
            val failure = JSONObject(body)
            assertEquals(id, failure.getString("video_id"))
            assertEquals(502, failure.getInt("http_status"))
            assertEquals(2, failure.getInt("retries"))
            assertEquals("ERROR_CODE_IO_BAD_HTTP_STATUS", failure.getString("code"))
            assertEquals("InvalidResponseCodeException", failure.getString("cause"))
        }
    }

    @Test fun failureOwnsRemoteUntilRetryOrReturn() {
        var failed by mutableStateOf(false)
        var diagnostics by mutableStateOf(false)
        var original by mutableStateOf(false)
        val actions = mutableListOf<String>()
        rule.runOnUiThread {
            rule.activity.setContent {
                val input = LocalInputModeManager.current
                LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
                MaterialTheme {
                    Box {
                        TvLongFormPlaybackChrome(
                            title = "测试片", secondaryTitle = null, isPlaying = false, positionMs = 0,
                            durationMs = 5000, tvSeekStepSeconds = 10, subtitleTracks = emptyList(),
                            selectedSubtitleTrackId = null, subtitlePreferenceMode = TvSubtitlePreferenceMode.AUTO,
                            audioTracks = emptyList(), selectedAudioTrackId = null, seasons = emptyList(),
                            currentEpisodeId = null, onTogglePlayPause = { actions.add("播放") },
                            onSetPlaybackIntent = {}, onSeekTo = { actions.add("跳转") },
                            onSelectSubtitleTrack = { _, _ -> }, onSelectAudioTrack = {}, onSelectEpisode = {},
                            onPlayNextEpisode = null, onExitPlayback = {}, blockingUiVisible = failed,
                        )
                        if (diagnostics) {
                            TvErrorState(focusActions = true, title = "诊断信息", message = "取流失败", actionLabel = "返回",
                                onAction = { diagnostics = false })
                        } else if (failed) {
                            TvErrorState(focusActions = true, message = "取流失败", actionLabel = "重试播放",
                                onAction = { actions.add("重试"); failed = false },
                                secondaryActionLabel = "返回详情", onSecondaryAction = { actions.add("返回") },
                                tertiaryActionLabel = if (original) "播放原画" else "诊断信息",
                                onTertiaryAction = { if (original) actions.add("原画") else diagnostics = true })
                        }
                    }
                }
            }
        }
        fun press(key: Key) {
            rule.onRoot().performKeyInput { pressKey(key) }
            rule.waitForIdle()
        }
        rule.waitForIdle()
        rule.runOnIdle { failed = true }
        rule.waitForIdle()
        rule.onNodeWithText("重试播放").assertIsFocused()
        press(Key.DirectionRight)
        press(Key.DirectionCenter)
        press(Key.DirectionRight)
        press(Key.DirectionCenter)
        rule.onNodeWithText("返回").assertIsFocused()
        press(Key.Enter)
        rule.onNodeWithText("重试播放").assertIsFocused()
        press(Key.DirectionCenter)
        rule.runOnIdle { original = true; failed = true }
        rule.waitForIdle()
        rule.onNodeWithText("重试播放").assertIsFocused()
        repeat(2) { press(Key.DirectionRight) }
        press(Key.DirectionCenter)
        assertEquals(listOf("返回", "重试", "原画"), actions)
    }
}
