package com.chee.videos.feature.tv

import android.view.KeyEvent as AndroidKeyEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TvLongFormPlaybackSessionTest {
    @Test
    fun quickStepsUseOneAnchorEvenWhileThePlayerContinues() {
        val forward = nextTvStepSeek(null, 25_000, 40_000, 10_000)
        val end = nextTvStepSeek(forward, 25_250, 40_000, 10_000)
        assertEquals(TvStepSeek(25_000, 40_000), end)
        assertEquals(TvStepSeek(25_000, 30_000), nextTvStepSeek(end, 25_500, 40_000, -10_000))
        assertEquals(TvStepSeek(3_000, 0), nextTvStepSeek(null, 3_000, 0, -10_000))
    }

    @Test
    fun confirmDuringSeekNeverActivatesPlayPauseAfterFocusMoves() {
        val hidden = TvLongFormInteractionMode.Hidden
        val controls = TvLongFormInteractionMode.Controls
        val timeline = TvLongFormInteractionMode.PrecisionSeek
        val down = AndroidKeyEvent.ACTION_DOWN
        val up = AndroidKeyEvent.ACTION_UP
        for (key in listOf(AndroidKeyEvent.KEYCODE_DPAD_CENTER, AndroidKeyEvent.KEYCODE_ENTER, AndroidKeyEvent.KEYCODE_NUMPAD_ENTER)) {
            val gate = TvPlaybackConfirmKey()
            assertEquals(TvConfirmAction.FinishStep, gate.resolve(key, down, 0, hidden, true))
            assertEquals(TvConfirmAction.Consume, gate.resolve(key, down, 1, hidden, false))
            assertEquals(TvConfirmAction.Consume, gate.resolve(key, up, 0, hidden, false))
            assertEquals(TvConfirmAction.CommitTimeline, gate.resolve(key, down, 0, timeline, false))
            assertEquals(TvConfirmAction.Consume, gate.resolve(key, down, 1, controls, false))
            assertEquals(TvConfirmAction.Consume, gate.resolve(key, up, 0, controls, false))
            assertEquals(TvConfirmAction.Pass, gate.resolve(key, down, 0, controls, false))
            assertEquals(TvConfirmAction.Pass, gate.resolve(key, up, 0, controls, false))
            assertEquals(TvConfirmAction.Toggle, gate.resolve(key, down, 0, hidden, false))
            assertEquals(TvConfirmAction.Consume, gate.resolve(key, up, 0, controls, false))
        }
    }

    @Test
    fun confirmationWhileStepFeedbackIsStillVisibleOnlyClosesTheFeedback() {
        val gate = TvPlaybackConfirmKey()
        val key = AndroidKeyEvent.KEYCODE_DPAD_CENTER
        val hidden = TvLongFormInteractionMode.Hidden
        assertEquals(TvConfirmAction.FinishStep, gate.resolve(key, AndroidKeyEvent.ACTION_DOWN, 0, hidden,
            pending = false, stepFeedback = true))
        assertEquals(TvConfirmAction.Consume, gate.resolve(key, AndroidKeyEvent.ACTION_UP, 0, hidden, false))
        assertEquals(TvConfirmAction.Toggle, gate.resolve(key, AndroidKeyEvent.ACTION_DOWN, 0, hidden, false))
    }

    @Test
    fun dialogueHistoryKeepsOnlyRecentRealTextAndDeduplicatesRepeatedRenderEvents() {
        val history = TvDialogueHistory()
        history.record(0, "  ")
        history.record(350, "  开始  ")
        history.record(500, "开始")
        assertEquals(listOf(TvTimedText(350, "开始")), history.latest())
        repeat(50) { history.record(2000L * it + 1000L, "对白 $it") }
        assertEquals(30, history.latest().size)
        assertEquals("对白 49", history.latest().first().text)
        assertEquals("对白 20", history.latest().last().text)
    }

    @Test
    fun heldArrowsAccelerateOnlyAfterTheFirstFewPreviewSteps() {
        assertEquals(10_000L, tvPreviewSeekStepMs(10, 0))
        assertEquals(20_000L, tvPreviewSeekStepMs(20, 4))
        assertEquals(60_000L, tvPreviewSeekStepMs(20, 5))
    }

    @Test
    fun speedAndBookmarksRespectPlaybackBoundaries() {
        assertEquals(60_000L, tvRemainingPlaybackMs(120_000, 30_000, 1.5f))
        assertEquals(0L, tvRemainingPlaybackMs(0, 30_000, 0f))
        assertEquals(0L, tvRemainingPlaybackMs(120_000, 121_000, 2f))
        assertEquals(120_000L, tvRemainingPlaybackMs(120_000, 0, 0f))
        assertEquals(listOf(3_000L, 12_000L), tvPlaybackMarks(listOf("12", "3", "3", "40", "-1", "x"), 40_000))
        assertEquals(TvLongFormBackAction.ClosePanel, resolveTvLongFormBackAction(TvLongFormInteractionMode.SpeedPanel))
        assertEquals(TvLongFormBackAction.ClosePanel, resolveTvLongFormBackAction(TvLongFormInteractionMode.BookmarkPanel))
    }

    @Test
    fun dedicatedMediaKeysResolveToExplicitPlaybackCommands() {
        assertEquals(
            TvLongFormMediaPlaybackCommand.Play,
            resolveTvLongFormMediaPlaybackCommand(AndroidKeyEvent.KEYCODE_MEDIA_PLAY),
        )
        assertEquals(
            TvLongFormMediaPlaybackCommand.Pause,
            resolveTvLongFormMediaPlaybackCommand(AndroidKeyEvent.KEYCODE_MEDIA_PAUSE),
        )
        assertEquals(
            TvLongFormMediaPlaybackCommand.Toggle,
            resolveTvLongFormMediaPlaybackCommand(AndroidKeyEvent.KEYCODE_MEDIA_PLAY_PAUSE),
        )
        assertNull(resolveTvLongFormMediaPlaybackCommand(AndroidKeyEvent.KEYCODE_DPAD_CENTER))
    }

    @Test
    fun qualityPanelIsAvailableOnlyWithCloudChoices() {
        val actions = buildTvLongFormVisibleActions(TvLongFormPlaybackCapabilities(hasQualities = true))
        assertTrue(TvLongFormControlAction.Quality in actions)
        assertEquals(TvLongFormBackAction.ClosePanel, resolveTvLongFormBackAction(TvLongFormInteractionMode.QualityPanel))
    }

    @Test
    fun originalPlaybackOffersSubtitleDiscoveryBeforeTracksLoad() {
        val actions = buildTvLongFormVisibleActions(TvLongFormPlaybackCapabilities(hasOriginal = true))
        assertTrue(TvLongFormControlAction.Subtitles in actions)
        assertTrue(TvLongFormControlAction.AudioTracks in actions)
        assertTrue(TvLongFormControlAction.AudioTracks in buildTvLongFormVisibleActions(
            TvLongFormPlaybackCapabilities(hasQualities = true, audioTrackCount = 1),
        ))
    }

    @Test
    fun capabilitiesExposeOnlyRealControls() {
        val actions = buildTvLongFormVisibleActions(
            TvLongFormPlaybackCapabilities(
                subtitleTrackCount = 0,
                audioTrackCount = 1,
                hasEpisodePicker = false,
                hasNextEpisode = false,
            ),
        )

        assertEquals(
            listOf(
                TvLongFormControlAction.PlayPause,
                TvLongFormControlAction.Rewind,
                TvLongFormControlAction.Forward,
                TvLongFormControlAction.Bookmarks,
                TvLongFormControlAction.Speed,
            ),
            actions,
        )
    }

    @Test
    fun seriesCapabilitiesAddNextTracksAndEpisodePanel() {
        val actions = buildTvLongFormVisibleActions(
            TvLongFormPlaybackCapabilities(
                subtitleTrackCount = 2,
                audioTrackCount = 3,
                hasEpisodePicker = true,
                hasNextEpisode = true,
            ),
        )

        assertEquals(
            listOf(
                TvLongFormControlAction.PlayPause,
                TvLongFormControlAction.Rewind,
                TvLongFormControlAction.Forward,
                TvLongFormControlAction.Bookmarks,
                TvLongFormControlAction.NextEpisode,
                TvLongFormControlAction.Episodes,
                TvLongFormControlAction.Subtitles,
                TvLongFormControlAction.AudioTracks,
                TvLongFormControlAction.Speed,
            ),
            actions,
        )
    }

    @Test
    fun holdingBackDoesNotDismissAnotherLayerOrExitAfterFocusMoves() {
        for (key in listOf(AndroidKeyEvent.KEYCODE_BACK, AndroidKeyEvent.KEYCODE_ESCAPE)) {
            val back = TvPlaybackBackKey()
            var dispatched = 0
            fun send(mode: TvLongFormInteractionMode, action: Int, repeats: Int = 0) =
                back.handle(key, action, repeats, mode) { dispatched++ }

            val controls = TvLongFormInteractionMode.Controls
            val hidden = TvLongFormInteractionMode.Hidden
            assertTrue(send(TvLongFormInteractionMode.SpeedPanel, AndroidKeyEvent.ACTION_DOWN))
            assertTrue(send(controls, AndroidKeyEvent.ACTION_DOWN, repeats = 1))
            assertTrue(send(controls, AndroidKeyEvent.ACTION_UP))
            assertEquals(1, dispatched)
            assertTrue(send(controls, AndroidKeyEvent.ACTION_DOWN))
            assertTrue(send(hidden, AndroidKeyEvent.ACTION_DOWN, repeats = 1))
            assertTrue(send(hidden, AndroidKeyEvent.ACTION_UP))
            assertEquals(2, dispatched)
            assertFalse(send(hidden, AndroidKeyEvent.ACTION_DOWN))
            assertFalse(send(hidden, AndroidKeyEvent.ACTION_UP))
            assertEquals(2, dispatched)
        }
    }

    @Test
    fun backActionClosesDeepestLayerBeforeExit() {
        assertEquals(
            TvLongFormBackAction.ClosePanel,
            resolveTvLongFormBackAction(TvLongFormInteractionMode.EpisodePanel),
        )
        assertEquals(
            TvLongFormBackAction.CancelPrecisionSeek,
            resolveTvLongFormBackAction(TvLongFormInteractionMode.PrecisionSeek),
        )
        assertEquals(
            TvLongFormBackAction.HideControls,
            resolveTvLongFormBackAction(TvLongFormInteractionMode.Controls),
        )
        assertEquals(
            TvLongFormBackAction.ExitPlayback,
            resolveTvLongFormBackAction(TvLongFormInteractionMode.Hidden),
        )
    }

    @Test
    fun controlsAutoHideOnlyDuringPlainPlayback() {
        assertTrue(
            shouldAutoHideTvLongFormControls(
                isPlaying = true,
                mode = TvLongFormInteractionMode.Controls,
                idleMs = 4_000L,
            ),
        )
        assertFalse(
            shouldAutoHideTvLongFormControls(
                isPlaying = false,
                mode = TvLongFormInteractionMode.Controls,
                idleMs = 30_000L,
            ),
        )
        assertFalse(
            shouldAutoHideTvLongFormControls(
                isPlaying = true,
                mode = TvLongFormInteractionMode.PrecisionSeek,
                idleMs = 30_000L,
            ),
        )
    }

    @Test
    fun keepScreenOnFollowsPlayIntentAndActivePlayerState() {
        assertTrue(shouldKeepTvLongFormScreenOn(true, TvLongFormPlaybackStatus.Playing))
        assertTrue(shouldKeepTvLongFormScreenOn(true, TvLongFormPlaybackStatus.Buffering))
        assertTrue(shouldKeepTvLongFormScreenOn(true, TvLongFormPlaybackStatus.Preparing))
        assertFalse(shouldKeepTvLongFormScreenOn(false, TvLongFormPlaybackStatus.Paused))
        assertFalse(shouldKeepTvLongFormScreenOn(true, TvLongFormPlaybackStatus.Ended))
        assertFalse(shouldKeepTvLongFormScreenOn(true, TvLongFormPlaybackStatus.Error))
    }

    @Test
    fun delayedLoadingFeedbackAvoidsSpinnerFlashAndTimesOut() {
        assertEquals(
            TvLongFormLoadingFeedback.Hidden,
            resolveTvLongFormLoadingFeedback(hasRenderedFirstFrame = false, waitingMs = 299L),
        )
        assertEquals(
            TvLongFormLoadingFeedback.Startup,
            resolveTvLongFormLoadingFeedback(hasRenderedFirstFrame = false, waitingMs = 300L),
        )
        assertEquals(
            TvLongFormLoadingFeedback.Hidden,
            resolveTvLongFormLoadingFeedback(hasRenderedFirstFrame = true, waitingMs = 499L),
        )
        assertEquals(
            TvLongFormLoadingFeedback.Buffering,
            resolveTvLongFormLoadingFeedback(hasRenderedFirstFrame = true, waitingMs = 500L),
        )
        assertEquals(
            TvLongFormLoadingFeedback.TimedOut,
            resolveTvLongFormLoadingFeedback(hasRenderedFirstFrame = true, waitingMs = 15_000L),
        )
    }

    @Test
    fun automaticRetryUsesTwoBoundedDelays() {
        assertEquals(1_000L, tvLongFormAutomaticRetryDelayMs(attempt = 1))
        assertEquals(3_000L, tvLongFormAutomaticRetryDelayMs(attempt = 2))
        assertNull(tvLongFormAutomaticRetryDelayMs(attempt = 3))
    }

    @Test
    fun temporaryFailureSchedulesAtMostTwoAutomaticRetries() {
        assertEquals(
            TvLongFormErrorAction.ScheduleRetry(attempt = 1, delayMs = 1_000L),
            resolveTvLongFormErrorAction(retryable = true, completedAutomaticRetries = 0),
        )
        assertEquals(
            TvLongFormErrorAction.ScheduleRetry(attempt = 2, delayMs = 3_000L),
            resolveTvLongFormErrorAction(retryable = true, completedAutomaticRetries = 1),
        )
        assertEquals(
            TvLongFormErrorAction.ShowFinalError,
            resolveTvLongFormErrorAction(retryable = true, completedAutomaticRetries = 2),
        )
    }

    @Test
    fun deterministicFailureSkipsAutomaticRetry() {
        assertEquals(
            TvLongFormErrorAction.ShowFinalError,
            resolveTvLongFormErrorAction(retryable = false, completedAutomaticRetries = 0),
        )
    }

    @Test
    fun horizontalFocusStopsAtEdges() {
        val actions = listOf(
            TvLongFormControlAction.Rewind,
            TvLongFormControlAction.PlayPause,
            TvLongFormControlAction.Forward,
        )

        assertEquals(
            TvLongFormControlAction.Rewind,
            resolveTvLongFormHorizontalFocus(
                current = TvLongFormControlAction.Rewind,
                move = TvLongFormFocusMove.Left,
                actions = actions,
            ),
        )
        assertEquals(
            TvLongFormControlAction.Forward,
            resolveTvLongFormHorizontalFocus(
                current = TvLongFormControlAction.Forward,
                move = TvLongFormFocusMove.Right,
                actions = actions,
            ),
        )
        assertEquals(
            TvLongFormControlAction.PlayPause,
            resolveTvLongFormHorizontalFocus(
                current = TvLongFormControlAction.Rewind,
                move = TvLongFormFocusMove.Right,
                actions = actions,
            ),
        )
    }

    @Test
    fun chromeRestoresFocusAfterBlockingOverlayDisappears() {
        val source = java.nio.file.Path.of(
            "src/main/java/com/chee/videos/feature/tv/TvLongFormPlaybackChrome.kt",
        ).toFile().readText()

        assertTrue(source.contains("LaunchedEffect(mode, blockingUiVisible)"))
        assertTrue(source.contains("if (blockingUiVisible) return@LaunchedEffect"))
        assertTrue(source.contains("if (blockingUiVisible && mode != TvLongFormInteractionMode.Hidden)"))
        assertTrue(source.contains("updateMode(TvLongFormInteractionMode.Hidden)"))
    }
}
