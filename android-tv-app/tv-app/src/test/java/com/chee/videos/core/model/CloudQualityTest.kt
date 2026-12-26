package com.chee.videos.core.model

import com.chee.videos.core.ui.CloudPlayback
import org.junit.Assert.assertEquals
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Test
import retrofit2.HttpException
import retrofit2.Response

class CloudQualityTest {
    private val base = "https://server/api/v1/videos/123/cloud/index.m3u8"

    @Test
    fun onlyChangesProjectCloudSources() {
        assertEquals(base, cloudQualityUrl(base, ""))
        assertEquals(base, cloudQualityUrl(base, "../x"))
        assertEquals("https://server/source", cloudQualityUrl("https://server/source", "original"))
        assertEquals(base.substringBeforeLast('/') + "/original", cloudQualityUrl(base, "original"))
        assertEquals("$base?quality=1234567890abcdef", cloudQualityUrl(base, "1234567890abcdef"))
    }

    private val original = CloudQuality("original", "原画")
    private val highest = CloudQuality("1234567890abcdef", "1080P")
    private val lower = CloudQuality("aaaaaaaaaaaaaaaa", "720P")

    @Test fun missingAudioOnlyLeavesTheDefaultOnlineSourceOnce() {
        val playback = CloudPlayback(base)
        playback.applyQualities(Result.success(listOf(highest)))
        assertEquals(false, playback.recoverMissingAudio())
        playback.applyQualities(Result.success(listOf(highest, lower, original)))
        assertEquals(true, playback.recoverMissingAudio())
        assertEquals("original", playback.selectedId)
        assertEquals(false, playback.fallback())
        playback.select(lower.id)
        assertEquals(false, playback.recoverMissingAudio())
        playback.select(original.id)
        assertEquals(true, playback.fallback())
        assertEquals(false, playback.recoverMissingAudio())
    }

    @Test
    fun waitsForProbeAndStartsOnlyOriginalWithoutRequestingHls() {
        val playback = CloudPlayback(base)
        assertEquals(true, playback.loading)
        assertEquals(null, playback.url)
        playback.applyQualities(Result.success(listOf(original)))
        assertEquals("original", playback.selectedId)
        assertEquals(base.substringBeforeLast('/') + "/original", playback.url)
        assertEquals(false, playback.fallback())
    }

    @Test
    fun prefersOnlineThenFallsBackToOriginalOnlyOnce() {
        val playback = CloudPlayback(base)
        playback.applyQualities(Result.success(listOf(highest, original)))
        playback.select(lower.id)
        assertEquals(base, playback.url)
        assertEquals(highest.id, playback.selectedId)
        assertEquals(true, playback.fallback())
        assertEquals("original", playback.selection)
        assertEquals(false, playback.fallback())
        assertEquals("在线转码和原画均播放失败，请稍后重试", playback.playbackError("请稍后重试"))
        playback.select(highest.id)
        assertEquals(highest.id, playback.selectedId)
        assertEquals(true, playback.fallback())
    }

    @Test
    fun manualSelectionCanReturnToDefaultWithoutCycling() {
        val playback = CloudPlayback(base)
        playback.applyQualities(Result.success(listOf(highest, lower, original)))
        playback.select(lower.id)
        assertEquals(true, playback.fallback())
        assertEquals(base, playback.url)
        assertEquals(true, playback.fallback())
        assertEquals(false, playback.fallback())
        playback.select(lower.id)
        playback.select(original.id)
        assertEquals(true, playback.fallback())
        assertEquals(base, playback.url)
        assertEquals(false, playback.fallback())
    }

    @Test
    fun failedProbeShowsReasonUntilExplicitRetry() {
        val playback = CloudPlayback(base)
        val error = """{"code":502,"msg":"在线转码和原画均不可用"}"""
        playback.applyQualities(Result.failure(HttpException(Response.error<Any>(502, error.toResponseBody()))))
        assertEquals(null, playback.url)
        assertEquals("在线转码和原画均不可用", playback.failure)
        playback.retry()
        assertEquals(true, playback.loading)
        assertEquals(null, playback.failure)
        playback.applyQualities(Result.success(listOf(highest)))
        assertEquals(base, playback.url)
        assertEquals(false, playback.fallback())
    }

    @Test
    fun legacyAndNonCloudUrlsRemainPlayable() {
        val playback = CloudPlayback(base)
        playback.applyQualities(Result.failure(HttpException(Response.error<Any>(404, "".toResponseBody()))))
        assertEquals(base, playback.url)
        assertEquals(false, playback.fallback())
        assertEquals("local", CloudPlayback("local").url)
    }
}
