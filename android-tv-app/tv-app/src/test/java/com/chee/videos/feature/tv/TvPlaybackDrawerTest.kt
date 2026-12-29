package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import java.io.File
import org.junit.Assert.*
import org.junit.Test

class TvPlaybackDrawerTest {
    private val missing = TvSeriesEpisode(id = "missing", season = 1, number = 1)
    private val available = missing.copy(id = "available", playable = true, number = 2, videoId = "v2")
    private val current = available.copy(id = "current", number = 3, videoId = "v3", still = "/frame.jpg")
    private val show = TvSeries(backdrop = "/wide.jpg", poster = "/poster.jpg",
        episodes = listOf(missing, available, current, missing.copy(season = 3, id = "other")))

    @Test fun seriesAndCollectionUseTheSameFloatingPanelAndFocusRows() {
        val dir = File("src/main/java/com/chee/videos/feature/tv")
        val series = dir.resolve("TvSeriesPlayerScreen.kt").readText()
            .substringAfter("if (drawer && show != null)").substringBefore("private fun SkipSettingsPanel")
        val collection = dir.resolve("TvCollectionPlayback.kt").readText()
        for (screen in listOf(series, collection)) {
            assertTrue(screen.contains("TvPlaybackDrawer("))
            assertFalse(screen.contains("AppChrome.Canvas.copy("))
        }
        val panel = dir.resolve("TvPlaybackDrawer.kt").readText()
        assertTrue(panel.contains("window.setBackgroundBlurRadius("))
        assertFalse(panel.contains("Modifier.blur("))
        assertTrue(collection.contains("TvDrawerRow("))
        assertTrue(dir.resolve("TvLongFormPlaybackChrome.kt").readText().contains("TvDrawerRow("))
    }

    @Test fun drawerAppliesEndPositionSynchronouslyBeforeFirstLayout() {
        val setup = File("src/main/java/com/chee/videos/feature/tv/TvPlaybackDrawer.kt").readText()
            .substringAfter("as DialogWindowProvider).window")
            .substringBefore("CompositionLocalProvider(")
        assertFalse("窗口定位不能延迟到协程执行", setup.contains("LaunchedEffect("))
        assertTrue(setup.contains("DisposableEffect(window, density)"))
        assertTrue(setup.contains("gravity = Gravity.END or Gravity.CENTER_VERTICAL"))
        assertTrue(setup.contains("x = with(density) { DrawerInset.roundToPx() }"))
        assertTrue(setup.contains("dimAmount = 0f"))
    }

    @Test fun currentEpisodeWinsAndSeasonChangesSkipGaps() {
        val seasons = show.episodeOptions(current, "https://tv.test")
        assertEquals(2, seasons.first().drawerFocusIndex(current.id))
        assertEquals(1, show.episodeOptions(null, "https://tv.test").first().drawerFocusIndex(missing.id))
        assertEquals(-1, seasons.last().drawerFocusIndex(current.id))
        assertEquals(3, seasons.stepSeason(1, 1))
        assertEquals(3, seasons.stepSeason(1, -1))
        assertEquals(1, seasons.stepSeason(3, 1))
        assertEquals(1, seasons.take(1).stepSeason(1, 1))
    }

    @Test fun openingDrawerUsesSessionProgressAndBestAvailableStill() {
        val episodes = show.episodeOptions(current.copy(seconds = 42, duration = 100), "https://tv.test").first().episodes
        assertEquals(42, episodes.last().progressPercent)
        assertEquals("https://tv.test/frame.jpg", episodes.last().artwork)
        assertEquals("https://tv.test/wide.jpg", episodes.first().artwork)
        fun fallback(series: TvSeries) = series.episodeOptions(null, "https://tv.test").first().episodes.first().artwork
        assertEquals("https://tv.test/poster.jpg", fallback(show.copy(backdrop = "")))
        assertNull(fallback(show.copy(backdrop = "", poster = "")))
    }

    @Test fun collectionProgressUsesCurrentPositionUnlessDurationIsUnknown() {
        assertEquals(42, TvMedia3PlaybackSnapshot(4200, 10000).drawerProgress(7))
        assertEquals(7, TvMedia3PlaybackSnapshot(0, 0).drawerProgress(7))
        assertEquals(0, TvMedia3PlaybackSnapshot(-1, 10000).drawerProgress(7))
        assertEquals(100, TvMedia3PlaybackSnapshot(11000, 10000).drawerProgress(7))
    }
}
