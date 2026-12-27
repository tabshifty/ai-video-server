package com.chee.videos.feature.tv

import org.junit.Assert.assertEquals
import org.junit.Test

class TvRoutesTest {

    @Test
    fun tvShortFeedRoute_isFixedFullScreenRoute() {
        assertEquals("tv/shorts", TvShortFeedRoute)
    }

    @Test
    fun buildTvLongFormDetailRoute_includesVideoType() {
        assertEquals(
            "tv/detail/movie-1?videoType=movie",
            buildTvLongFormDetailRoute(videoId = "movie-1", videoType = "movie"),
        )
    }

    @Test
    fun buildTvLongFormDetailRoute_encodesReservedCharactersInVideoId() {
        assertEquals(
            "tv/detail/movie%2F2026%3Fcut%3Dtv?videoType=movie",
            buildTvLongFormDetailRoute(videoId = "movie/2026?cut=tv", videoType = "movie"),
        )
    }

    @Test
    fun buildTvLongFormDetailRoute_preservesAvType() {
        assertEquals(
            "tv/detail/av-1?videoType=av",
            buildTvLongFormDetailRoute(videoId = "av-1", videoType = "av"),
        )
    }

    @Test
    fun buildTvLongFormPlayerRoute_defaultsToMovieForUnsupportedType() {
        assertEquals(
            "tv/long-form-player/demo?videoType=movie&startFromBeginning=false",
            buildTvLongFormPlayerRoute(videoId = "demo", videoType = "unknown"),
        )
    }

    @Test
    fun buildTvLongFormPlayerRoute_encodesReservedCharactersInVideoIdAndPreservesAvType() {
        assertEquals(
            "tv/long-form-player/av%2F2026%23scene-1?videoType=av&startFromBeginning=false",
            buildTvLongFormPlayerRoute(videoId = "av/2026#scene-1", videoType = "av"),
        )
    }

    @Test
    fun buildTvLongFormPlayerRoute_carriesExplicitStartFromBeginningIntent() {
        assertEquals(
            "tv/long-form-player/demo?videoType=movie&startFromBeginning=true",
            buildTvLongFormPlayerRoute(videoId = "demo", videoType = "movie", startFromBeginning = true),
        )
    }

    @Test
    fun seriesQuickPlayKeepsExplicitContinueAndAutomaticNextSilent() {
        assertEquals("tv/series/s/play/9/false?quickPlay=true", buildTvSeriesPlayerRoute("s", "9", false, true))
        assertEquals("tv/series/s/play/9/false", buildTvSeriesPlayerRoute("s", "9", false))
        assertEquals("tv/series/s/play/10/true", buildTvSeriesPlayerRoute("s", "10", true, true))
    }

    @Test
    fun buildTvCatalogWallRoute_encodesKindAndTitle() {
        assertEquals(
            "tv/wall/recent%2Fupdates?title=%E6%9C%80%E8%BF%91%E6%9B%B4%E6%96%B0",
            buildTvCatalogWallRoute(kind = "recent/updates", title = "最近更新"),
        )
    }
}
