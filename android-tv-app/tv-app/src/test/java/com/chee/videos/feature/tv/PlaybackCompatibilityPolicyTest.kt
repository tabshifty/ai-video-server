package com.chee.videos.feature.tv

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlaybackCompatibilityPolicyTest {
    @Test
    fun missingPlaybackCompatibilityMetadata_allowsHistoricalVideos() {
        val decision = resolveTvPlaybackCompatibilityDecision(metadata = emptyMap())

        assertTrue(decision.allowed)
        assertEquals(null, decision.blockMessage)
    }

    @Test
    fun oldPlaybackCompatibilityVersion_allowsHistoricalVideosOnNormalPath() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 0,
                    "status" to "ok",
                ),
            ),
        )

        assertTrue(decision.allowed)
        assertEquals(null, decision.blockMessage)
    }

    @Test
    fun futurePlaybackCompatibilityVersion_blocksAsIncomplete() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 2,
                    "status" to "ok",
                    "source" to mapOf("dolby_vision" to false),
                    "output" to mapOf("dolby_vision" to false),
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("播放兼容信息不完整，暂不能确认安全播放", decision.blockMessage)
    }

    @Test
    fun probeFailed_blocksPlayback() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 1,
                    "status" to "probe_failed",
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("播放兼容信息不完整，暂不能确认安全播放", decision.blockMessage)
    }

    @Test
    fun incompleteOkPayload_blocksPlayback() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 1,
                    "status" to "ok",
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("播放兼容信息不完整，暂不能确认安全播放", decision.blockMessage)
    }

    @Test
    fun sourceDolbyVisionButOutputIsNotDolbyVision_blocksTranscodedOutput() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 1.0,
                    "status" to "ok",
                    "source" to mapOf("dolby_vision" to true),
                    "output" to mapOf("dolby_vision" to false),
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("该视频来源为杜比视界，当前压缩结果可能无法安全播放", decision.blockMessage)
    }

    @Test
    fun sourceDolbyVisionEpisodeWithPreservedSource_stillBlocksGenericSafePlaybackDecision() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 1,
                    "status" to "ok",
                    "source_playback_path" to "/storage/videos/e1/source-dv.mkv",
                    "source" to mapOf("dolby_vision" to true),
                    "output" to mapOf("dolby_vision" to false),
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("该视频来源为杜比视界，当前压缩结果可能无法安全播放", decision.blockMessage)
    }

    @Test
    fun outputDolbyVision_blocksUntilDedicatedSystemPlaybackExists() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to "1",
                    "status" to "ok",
                    "source" to mapOf("dolby_vision" to "true"),
                    "output" to mapOf("dolby_vision" to true),
                ),
            ),
        )

        assertFalse(decision.allowed)
        assertEquals("该视频可能为杜比视界，当前设备或播放链路不支持安全播放", decision.blockMessage)
    }

    @Test
    fun nonDolbyVisionOkPayload_allowsPlayback() {
        val decision = resolveTvPlaybackCompatibilityDecision(
            mapOf(
                "playback_compat" to mapOf(
                    "version" to 1,
                    "status" to "ok",
                    "source" to mapOf("dolby_vision" to false),
                    "output" to mapOf("dolby_vision" to false),
                ),
            ),
        )

        assertTrue(decision.allowed)
        assertEquals(null, decision.blockMessage)
    }
}
