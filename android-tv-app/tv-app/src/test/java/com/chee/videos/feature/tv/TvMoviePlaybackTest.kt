package com.chee.videos.feature.tv

import org.junit.Assert.*
import org.junit.Test

class TvMoviePlaybackTest {
    private val middle = TvWatchProgress(4_356, 10_140)
    private val credits = TvWatchProgress(9_940, 10_140)

    @Test fun shortTrialAndCompletedMovieNeverStartAtTheOldPosition() {
        for (at in listOf(-5, 0, 29)) {
            val movie = TvWatchProgress(at, 10_140)
            assertEquals("播放", movie.primaryLabel)
            assertEquals(0L, movie.initialPositionMs(false))
            assertNull(movie.statusText)
            assertFalse(movie.offerContinueAtEnd)
        }
        for (at in listOf(10_140, 12_000)) {
            val movie = TvWatchProgress(at, 10_140)
            assertEquals("从头播放", movie.primaryLabel)
            assertEquals("已看完", movie.statusText)
            assertEquals(0L, movie.initialPositionMs(false))
            assertFalse(movie.offerContinueAtEnd)
            assertFalse(movie.showTailNotice(quickPlay = true, fromBeginning = false))
        }
    }

    @Test fun midMovieHasOneResumeActionAndNoNoticeEvenFromQuickPlay() {
        for (movie in listOf(middle, TvWatchProgress(30, 200), TvWatchProgress(60, 0))) {
            assertEquals("继续观看", movie.primaryLabel)
            assertFalse(movie.restartByDefault)
            assertFalse(movie.offerContinueAtEnd)
            assertFalse(movie.showTailNotice(quickPlay = true, fromBeginning = false))
            assertEquals(movie.watchSeconds * 1000L, movie.initialPositionMs(false))
        }
        assertTrue(middle.statusText.orEmpty().contains("1:12:36"))
        assertEquals(0L, middle.initialPositionMs(true))
    }

    @Test fun nearEndUsesShorterOfFinalFivePercentAndFiveMinutes() {
        assertFalse(TvWatchProgress(3_419, 3_600).restartByDefault)
        assertTrue(TvWatchProgress(3_420, 3_600).restartByDefault)
        assertFalse(TvWatchProgress(9_839, 10_140).offerContinueAtEnd)
        assertTrue(TvWatchProgress(9_840, 10_140).offerContinueAtEnd)
        assertTrue(credits.restartByDefault)
        assertEquals("从头播放", credits.primaryLabel)
        assertEquals("上次看到片尾 · 还剩 3 分 20 秒", credits.statusText)
        assertEquals(0L, credits.initialPositionMs(true))
        assertEquals(9_940_000L, credits.initialPositionMs(false))
        assertTrue(credits.showTailNotice(quickPlay = true, fromBeginning = false))
        assertFalse(credits.showTailNotice(quickPlay = false, fromBeginning = false))
        assertFalse(credits.showTailNotice(quickPlay = true, fromBeginning = true))
    }

    @Test fun returningFromPlaybackUsesActualProgressNotTheOriginalDetailOrLastPollAtEnd() {
        fun progress(ms: Long, ended: Boolean = false) = tvWatchProgressForReport(
            TvMedia3PlaybackSnapshot(ms, 10_140_500L), 10_140, ended,
        )
        assertNull(progress(29_999L))
        assertEquals(middle, progress(4_356_023L))
        assertEquals(credits, progress(9_940_999L))
        val completed = progress(10_139_900L, ended = true)!!
        assertEquals(10_140, completed.watchSeconds)
        assertFalse(completed.offerContinueAtEnd)
        assertFalse(completed.canResume)
        assertEquals(0L, completed.initialPositionMs(false))
        assertEquals(TvWatchProgress(3_420, 3_600),
            tvWatchProgressForReport(TvMedia3PlaybackSnapshot(3_420_000L, 3_600_000L), 0, false))
    }

    @Test fun quickPlayHasADistinctRouteAndOtherEntryPointsDoNotOptIn() {
        assertTrue(buildTvLongFormPlayerRoute("m", "movie", quickPlay = true).endsWith("&quickPlay=true"))
        assertFalse(buildTvLongFormPlayerRoute("m", "movie").contains("quickPlay"))
        assertFalse(buildTvLongFormPlayerRoute("m", "movie", startFromBeginning = true).contains("quickPlay"))
        assertFalse(buildTvLongFormPlayerRoute("m", "av").contains("quickPlay"))
    }

    @Test fun onlyQuickPlayReturnsToDetailFromCreditsAndEveryExitKeepsTheLastPosition() {
        for (quick in listOf(true, false)) {
            val saved = mutableListOf<TvWatchProgress>()
            val exits = mutableListOf<Pair<TvWatchProgress, Boolean>>()
            val movie = TvMoviePlayback(quick, null, { saved.add(it) }) { p, showDetail -> exits.add(p to showDetail) }
            val snapshot = TvMedia3PlaybackSnapshot(9_940_001L, 10_140_000L)
            movie.report(snapshot, 10_140, false)
            movie.exit(middle, snapshot, false)
            movie.report(snapshot.copy(positionMs = 1_000_000L), 10_140, false)
            movie.exit(middle, snapshot, false)
            assertEquals(listOf(credits), saved)
            assertEquals(listOf(credits to quick), exits)
        }
    }

    @Test fun earlyExitAfterRestartPreservesHistoryAndNaturalEndReturnsToDetail() {
        val results = mutableListOf<Pair<TvWatchProgress, Boolean>>()
        val saved = mutableListOf<TvWatchProgress>()
        fun session() = TvMoviePlayback(false, credits, { saved.add(it) }) { p, show -> results.add(p to show) }
        val snapshot = TvMedia3PlaybackSnapshot(28_000L, 10_140_000L)
        session().exit(credits, snapshot, false)
        assertTrue(saved.isEmpty())
        assertEquals(credits to false, results.single())
        session().exit(credits, snapshot.copy(positionMs = 10_139_990L), true)
        assertEquals(TvWatchProgress(10_140, 10_140) to true, results.last())
        assertEquals(results.last().first, saved.single())
    }

    @Test fun pressingLeftFromPlayNeverMovesToAnotherAction() {
        val buttons = buildTvLongFormVisibleActions(TvLongFormPlaybackCapabilities())
        assertEquals(TvLongFormControlAction.PlayPause, buttons.first())
        assertEquals(buttons.first(), resolveTvLongFormHorizontalFocus(buttons.first(), TvLongFormFocusMove.Left, buttons))
    }
}
