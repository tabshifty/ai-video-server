package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import org.junit.Assert.*
import org.junit.Test

class TvSeriesPolicyTest {
    private fun episode(number: Int, season: Int = 2) = TvSeriesEpisode(
        id = "$season-$number", videoId = "v$season-$number", season = season, number = number, playable = true,
    )

    @Test fun gapsAndUnconfirmedSeasonsCannotAdvance() {
        val nine = episode(9)
        val nextSeason = episode(1, 3)
        val ten = episode(10)
        val show = TvSeries(episodes = listOf(nine, ten.copy(playable = false), episode(11), nextSeason))
        assertNull(show.next(nine))
        assertTrue(show.ending(nine).contains("10"))
        assertNull(show.next(episode(11)))
        assertEquals(nextSeason, show.next(episode(11).copy(seasonEnd = true)))
        assertEquals(ten, show.copy(episodes = listOf(nine, ten)).next(nine))
    }

    @Test fun resumeOnValidTargetAndFallBackWithinSeason() {
        val previous = episode(9).copy(seconds = 754, duration = 1200, watchedOrder = 2)
        val first = episode(1, 1)
        val show = TvSeries(episodes = listOf(first, episode(8), previous))
        assertEquals(previous, show.preferred())
        assertEquals(episode(8), show.preferred("2-8"))
        assertEquals(754, previous.resumeSeconds)
        assertEquals(0, previous.copy(duration = 720).resumeSeconds)
        assertEquals(0, previous.copy(completed = true).resumeSeconds)
        assertEquals(episode(8), show.copy(episodes = listOf(first, episode(8), previous.copy(playable = false))).preferred())
    }

    @Test fun countdownFreezesDuringInteractionAndOnlyAdvancesOnce() {
        assertEquals(10, tvSeriesCountdown(10_000))
        assertEquals(1, tvSeriesCountdown(32))
        assertNull(tvSeriesCountdown(10_001))
        assertFalse(allowSeriesAdvance(TvLongFormInteractionMode.EpisodePanel, false))
        assertFalse(allowSeriesAdvance(TvLongFormInteractionMode.PrecisionSeek, false))
        assertFalse(allowSeriesAdvance(TvLongFormInteractionMode.Hidden, true))
        assertTrue(allowSeriesAdvance(TvLongFormInteractionMode.Hidden, false))
    }

    @Test fun panelFreezesCountdownEvenWhileVideoKeepsPlaying() {
        val timer = SeriesEndTimer()
        for (i in 10 downTo 7) assertEquals(i, timer.update(i * 1000L, true))
        for (i in 6 downTo 3) assertEquals(7, timer.update(i * 1000L, false))
        assertEquals(6, timer.update(2_000, true))
        assertNull(timer.update(60_000, true))
    }

    @Test fun unfinishedReportsAndLateEndStayWithTheirOwnEpisode() {
        val reports = mutableListOf<com.chee.videos.core.model.TvSeriesReport>()
        val active = TvSeriesSession("9", reports::add)
        val stale = TvSeriesSession("8", reports::add)
        active.report(TvMedia3PlaybackSnapshot(29_999, 2_000_000))
        assertTrue(reports.isEmpty())
        active.report(TvMedia3PlaybackSnapshot(30_000, 2_000_000))
        active.report(TvMedia3PlaybackSnapshot(754_000, 2_000_000))
        stale.report(TvMedia3PlaybackSnapshot(59_000, 60_000), ended = true)
        stale.report(TvMedia3PlaybackSnapshot(45_000, 60_000))
        stale.report(TvMedia3PlaybackSnapshot(60_000, 60_000), ended = true)
        assertEquals(listOf("9", "9", "8"), reports.map { it.session })
        assertEquals(listOf(1, 2, 1), reports.map { it.sequence })
        assertEquals(listOf(30, 754, 59), reports.map { it.seconds })
        assertEquals(listOf(false, false, true), reports.map { it.completed })
    }

    @Test fun drawerDistinguishesCompletedCurrentAndUnavailable() {
        val nine = episode(9).copy(seconds = 754, duration = 2000)
        val episodes = TvSeries(episodes = listOf(episode(8).copy(completed = true), nine, episode(10).copy(playable = false)))
            .episodeOptions(nine).single().episodes
        assertEquals("已看完", episodes[0].status)
        assertEquals(100, episodes[0].progressPercent)
        assertTrue(episodes[1].current)
        assertEquals(37, episodes[1].progressPercent)
        assertFalse(episodes[2].playable)
        assertEquals("缺集", episodes[2].status)
    }

    @Test fun sparseManualSeasonShowsUnavailableRowsWithoutJumping() {
        val show = TvSeries(episodes = listOf(episode(9), episode(11), episode(1, 3))).withEpisodeGaps()
        assertEquals(listOf(9, 10, 11, 1), show.episodes.map { it.number })
        assertFalse(show.episodes[1].playable)
        assertNull(show.next(show.episodes.first()))
    }

    @Test fun switchingSavesCurrentPositionAndRejectsOldCallbacks() {
        val reports = mutableListOf<com.chee.videos.core.model.TvSeriesReport>()
        val session = TvSeriesSession("9", reports::add)
        session.capture(TvMedia3PlaybackSnapshot(754_000, 2_000_000))
        assertEquals(754, session.current(episode(9)).resumeSeconds)
        session.beforeSwitch()
        session.report(TvMedia3PlaybackSnapshot(2_000_000, 2_000_000), ended = true)
        assertEquals(754, reports.single().seconds)
        assertFalse(reports.single().completed)
    }
}
