package com.chee.videos.core.model

import com.chee.videos.core.ui.CloudPlayback
import org.junit.Assert.assertEquals
import org.junit.Test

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

    @Test
    fun selectionUsesOnlyAdvertisedSourcesAndFallsBackOnce() {
        val playback = CloudPlayback(base)
        val original = CloudQuality("original", "原画")
        playback.choices = listOf(original)
        assertEquals(base, playback.url)
        playback.select("original")
        assertEquals(false, playback.fallback())
        playback.choices = listOf(CloudQuality("1234567890abcdef", "1080P"), original)
        assertEquals(true, playback.fallback())
        assertEquals("1234567890abcdef", playback.selectedId)
        playback.select("aaaaaaaaaaaaaaaa")
        assertEquals(base, playback.url)
        assertEquals(false, playback.fallback())
    }

    @Test
    fun fallbackStopsAtDefault() {
        assertEquals("", cloudQualityFallback("original"))
        assertEquals("", cloudQualityFallback("1234567890abcdef"))
        assertEquals(null, cloudQualityFallback(""))
    }
}
