package com.chee.videos.feature.tv

import android.view.KeyEvent
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.model.TvSeriesReport
import com.chee.videos.core.model.TvSkipSegment
import com.google.gson.Gson
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Test

class TvSeriesSkipTest {
    private val intro = TvSkipSegment("intro", 0, 107_000, true)
    private val recap = TvSkipSegment("recap", 107_000, 145_000, true)
    private val credits = TvSkipSegment("credits", 2_452_000, 2_520_000, true)
    private val ep = TvSeriesEpisode(id = "2", number = 2, season = 1, playable = true, duration = 2_520,
        videoId = "v2", revision = 2, skipSegments = listOf(credits, intro, recap))

    private fun session(
        episode: TvSeriesEpisode = ep, resumeMs: Long = 0, continuous: Boolean = false,
    ) = TvSeriesSkips(episode, resumeMs, continuous)

    @Test fun optionalPayloadDefaultsToNoActionAndOnlyExplicitTrueCanSkip() {
        fun parse(raw: String) = Gson().fromJson(raw, TvSeriesEpisode::class.java)
        for (raw in listOf("{}", """{"skip_segments":[]}""", """{"skip_segments":null}""",
            """{"skip_segments":[null,{"kind":"unknown"},{"kind":"intro","start_ms":-1,"end_ms":42}]}""")) {
            assertNull(session(parse(raw)).at(0, 2_520_000))
        }
        val episode = parse("""{"number":2,"duration":2520,"skip_segments":[
            {"kind":"intro","start_ms":200,"end_ms":42123},
            {"kind":"recap","start_ms":42123,"end_ms":70000,"automatic":true}]}""")
        val skips = session(episode, continuous = true)
        assertNull(skips.at(199, 2_520_000))
        val manual = requireNotNull(skips.at(200, 2_520_000))
        assertEquals(42_123L, manual.endMs)
        assertEquals(TvSkipAction.Prompt, manual.action)
        assertEquals(TvSkipAction.Seek, skips.at(42_123, 2_520_000)?.action)
        assertNull(skips.at(70_000, 2_520_000))
    }

    @Test fun automaticIntroPreservesSeasonPremieresAndExplicitSettings() {
        val first = session(ep.copy(season = 3, number = 1))
        assertEquals(TvSkipAction.Prompt, first.at(10, 2_520_000)?.action)
        assertEquals(TvSkipAction.Seek, first.at(10, 2_520_000, TvSkipSettings(keepFirst = false))?.action)
        assertEquals(TvSkipAction.Seek, session().at(10, 2_520_000)?.action)
        assertEquals(TvSkipAction.Prompt, session().at(10, 2_520_000, TvSkipSettings(intro = TvSkipMode.Prompt))?.action)
        assertNull(first.at(10, 2_520_000, TvSkipSettings(intro = TvSkipMode.Off)))
        assertNull(session(continuous = true).at(111_000, 2_520_000, TvSkipSettings(recap = TvSkipMode.Off)))
        assertNull(session().at(2_460_000, 2_520_000, TvSkipSettings(credits = TvSkipMode.Off), true))
    }

    @Test fun onlyUninterruptedAutoplayMayMergeTouchingIntroAndRecap() {
        assertEquals(TvSkipAction.Prompt, session().at(107_000, 2_520_000)?.action)
        assertEquals(107_000L, session().at(0, 2_520_000)?.endMs)
        val running = session(continuous = true)
        assertEquals(145_000L, running.at(0, 2_520_000)?.endMs)
        assertEquals(107_000L, running.at(0, 2_520_000, TvSkipSettings(recap = TvSkipMode.Prompt))?.endMs)
        val gap = session(ep.copy(skipSegments = listOf(intro, recap.copy(startMs = 107_001))), continuous = true)
        assertEquals(107_000L, gap.at(1, 2_520_000)?.endMs)
        assertNull(gap.at(107_000, 2_520_000))
        val unsure = session(ep.copy(skipSegments = listOf(intro, recap.copy(automatic = false))), continuous = true)
        assertEquals(107_000L, unsure.at(1, 2_520_000)?.endMs)
        assertEquals(TvSkipAction.Prompt, unsure.at(111_000, 2_520_000)?.action)
    }

    @Test fun explicitResumeSeekAndUndoSuppressOnlyAffectedSegmentsForThisPlayback() {
        assertEquals(TvSkipAction.Prompt, session(resumeMs = 30_000).at(30_250, 2_520_000)?.action)
        assertEquals(TvSkipAction.Prompt, session(resumeMs = 2_455_000).at(2_455_200, 2_520_000,
            canAdvance = true)?.action)
        val skips = session(continuous = true)
        val auto = requireNotNull(skips.at(250, 2_520_000))
        skips.protect(auto.endMs, auto.startMs)
        assertEquals(TvSkipAction.Prompt, skips.at(15_000, 2_520_000)?.action)
        assertEquals(TvSkipAction.Prompt, skips.at(110_000, 2_520_000)?.action)
        assertEquals(TvSkipAction.Advance, skips.at(2_460_000, 2_520_000, canAdvance = true)?.action)
        skips.protect(2_000_000, 2_470_000)
        assertEquals(TvSkipAction.Prompt, skips.at(2_470_000, 2_520_000, canAdvance = true)?.action)
        assertEquals(TvSkipAction.Seek, session().at(15_000, 2_520_000)?.action)
    }

    @Test fun forwardSeekCannotBeOverriddenByAStaleSnapshotOfTheStartingSegment() {
        val skips = session(continuous = true)
        skips.protect(250, 170_000)
        assertEquals(TvSkipAction.Prompt, skips.at(500, 2_520_000)?.action)
        assertEquals(TvSkipAction.Advance, skips.at(2_460_000, 2_520_000, canAdvance = true)?.action)
    }

    @Test fun recapBeforeTheOpeningPreservesColdOpenAndHonoursAllModes() {
        val episode = ep.copy(skipSegments = listOf(recap.copy(startMs = 42_000, endMs = 73_000),
            intro.copy(startMs = 73_000, endMs = 155_000)))
        val skips = session(episode, continuous = true)
        assertNull(skips.at(41_999, 2_520_000))
        assertEquals(155_000L, skips.at(42_000, 2_520_000)?.endMs)
        assertEquals(73_000L, skips.at(42_000, 2_520_000, TvSkipSettings(intro = TvSkipMode.Off))?.endMs)
        assertEquals(TvSkipAction.Prompt, session(episode).at(42_000, 2_520_000)?.action)
        assertEquals(TvSkipMode.Prompt, TvSkipMode.Auto.next())
        assertEquals(TvSkipMode.Off, TvSkipMode.Prompt.next())
        assertEquals(TvSkipMode.Auto, TvSkipMode.Off.next())
    }

    @Test fun creditsPreserveTheEpilogueAndRequirePlayableAutoplayForAnEarlyTransition() {
        val at = 2_452_250L
        assertEquals(TvSkipAction.Prompt, session().at(at, 2_520_000)?.action)
        assertEquals(TvSkipAction.Advance, session().at(at, 2_521_000, canAdvance = true)?.action)
        assertEquals(TvSkipAction.Prompt, session().at(at, 2_520_000,
            TvSkipSettings(credits = TvSkipMode.Prompt), true)?.action)
        val post = session(ep.copy(skipSegments = listOf(credits.copy(endMs = 2_490_400))))
        val skip = requireNotNull(post.at(at, 2_520_000, canAdvance = true))
        assertEquals(TvSkipAction.Seek, skip.action)
        assertEquals(2_490_400L, skip.endMs)
        assertNull(post.at(2_490_400, 2_520_000))
        assertNull(TvSeries(episodes = listOf(ep.copy(number = 3, videoId = ""))).next(ep))
    }

    @Test fun invalidOrInconsistentTimelinesCannotMoveThePlayhead() {
        assertNull(session().at(0, 0))
        assertEquals(TvSkipAction.Prompt, session(ep.copy(duration = 0)).at(0, 2_520_000)?.action)
        assertEquals(TvSkipAction.Prompt, session(ep.copy(duration = -1)).at(2_465_000, 2_520_000,
            canAdvance = true)?.action)
        assertNull(session().at(0, 2_516_000))
        assertNull(session().at(-1, 2_520_000))
        val overlap = session(ep.copy(skipSegments = listOf(intro, recap.copy(startMs = 106_000))))
        assertNull(overlap.at(100, 2_520_000))
        assertNull(overlap.at(130_000, 2_520_000))
        for (invalid in listOf(intro.copy(endMs = 0), intro.copy(endMs = 2_520_000),
            intro.copy(endMs = Long.MAX_VALUE), recap.copy(startMs = 150_000), credits.copy(startMs = 0))) {
            assertNull(session(ep.copy(skipSegments = listOf(invalid))).at(invalid.startMs, 2_520_000))
        }
    }

    @Test fun realFiveEpisodeMarkersKeepTheGapAndBothUncertainRecapsAtEveryPlayerTick() {
        // 五集实测的脱敏时间轴。按播放器每 250ms 一次的刷新频率跑完整时长。
        val ends = listOf(2_780_880L, 3_161_680L, 3_111_920L, 3_157_200L, 2_726_800L)
        val tails = listOf(2_624_880L, 3_005_600L, 2_955_960L, 3_001_120L, 2_570_760L)
        val recaps = mapOf(3 to 145_000L, 5 to 123_600L)
        for ((i, end) in ends.withIndex()) {
            val number = i + 1
            val segments = buildList {
                add(intro.copy(endMs = 106_600))
                recaps[number]?.let { add(TvSkipSegment("recap", 107_200, it, false)) }
                add(credits.copy(startMs = tails[i], endMs = end))
            }
            val playback = session(ep.copy(number = number, duration = (end / 1_000).toInt(),
                skipSegments = segments), continuous = number > 1)
            for (ms in 0L until end step 250) {
                val actual = playback.at(ms, end, canAdvance = number < 5)
                val expected = when {
                    ms < 106_600 -> if (number == 1) TvSkipAction.Prompt else TvSkipAction.Seek
                    ms in 107_200L until (recaps[number] ?: 0) -> TvSkipAction.Prompt
                    ms >= tails[i] -> if (number < 5) TvSkipAction.Advance else TvSkipAction.Prompt
                    else -> null
                }
                assertEquals("第 $number 集 $ms ms", expected, actual?.action)
                if (ms < 106_600) assertEquals(106_600L, actual?.endMs)
            }
        }
    }

    @Test fun manualNextReplayAndStaleSessionsNeverAuthorizeTheFollowingRecap() {
        val snapshot = TvMedia3PlaybackSnapshot(2_455_000, 2_520_000)
        fun history() = TvSeriesSession("2", {})
        val manual = history()
        manual.capture(snapshot)
        assertFalse(manual.beforeSwitch())
        assertFalse(manual.beforeSwitch(snapshot))
        val replay = history()
        replay.report(snapshot, ended = true)
        assertFalse(replay.beforeSwitch())
        val natural = history()
        natural.report(snapshot, ended = true)
        assertTrue(natural.beforeSwitch(snapshot))
        assertTrue(history().beforeSwitch(snapshot))
        val previous = ep.copy(number = 1, videoId = "v1", id = "1")
        val show = TvSeries(episodes = listOf(previous, ep))
        assertTrue(show.continuesFrom(previous, ep))
        assertFalse(show.continuesFrom(null, ep))
        assertFalse(show.continuesFrom(previous.copy(videoId = "old"), ep))
        assertFalse(show.copy(episodes = listOf(ep)).continuesFrom(previous, ep))
    }

    @Test fun reusedVideoIdAndSeasonChangesNeverAuthorizeRecap() {
        val previous = ep.copy(number = 1, videoId = "v1", id = "1")
        val show = TvSeries(episodes = listOf(previous, ep))
        assertFalse(show.continuesFrom(previous.copy(revision = 1), ep))
        assertFalse(show.continuesFrom(previous.copy(revision = 0), ep))
        val older = previous.copy(revision = 0)
        assertFalse(show.copy(episodes = listOf(older, ep)).continuesFrom(older, ep))
        val last = previous.copy(seasonEnd = true)
        val next = ep.copy(season = 2, number = 1)
        val boundary = show.copy(episodes = listOf(last, next))
        assertEquals(next, boundary.next(last))
        assertFalse(boundary.continuesFrom(last, next))
        assertEquals(TvSkipAction.Prompt, session(next, continuous = boundary.continuesFrom(last, next))
            .at(110_000, 2_520_000)?.action)
    }

    @Test fun startRequestUsesCurrentNumericRevisionAndOldServersRemainCompatible() {
        val gson = Gson()
        val wire = """{"id":"e","video_id":"v","revision":17,"number":4}"""
        val fresh = gson.fromJson(wire, TvSeriesEpisode::class.java)
        val body = gson.toJsonTree(fresh.startRequest()).asJsonObject
        assertEquals("e", body.get("episode_id").asString)
        assertEquals("v", body.get("video_id").asString)
        assertTrue(body.getAsJsonPrimitive("revision").isNumber)
        assertEquals(17, body.get("revision").asInt)
        val legacy = gson.fromJson("""{"id":"e","video_id":"v"}""", TvSeriesEpisode::class.java)
        assertFalse(gson.toJsonTree(legacy.startRequest()).asJsonObject.has("revision"))
    }

    @Test fun aRefreshedEpisodeMustStillBeTheSelectedEpisodeAndUseOnlyFreshProgress() {
        val old = ep.copy(seconds = 777)
        val fresh = ep.copy(seconds = 300, revision = 3, skipSegments = emptyList())
        val show = TvSeries(episodes = listOf(fresh))
        val selected = requireNotNull(show.playbackEpisode("v2", old))
        assertEquals(300_000L, selected.watchProgress.initialPositionMs(false))
        assertEquals(0L, selected.watchProgress.initialPositionMs(true))
        assertNull(session(selected).at(0, 2_520_000))
        assertNull(show.playbackEpisode("v2", old.copy(number = 1)))
        assertNull(show.playbackEpisode("v2", old.copy(id = "another")))
        assertNull(show.playbackEpisode("removed", null))
    }

    @Test fun playingHiddenAndRenderedAreMandatoryEvenWhenAutoplayIsOn() {
        val hidden = TvLongFormInteractionMode.Hidden
        val playing = TvLongFormPlaybackStatus.Playing
        for (status in TvLongFormPlaybackStatus.entries) {
            for (mode in TvLongFormInteractionMode.entries) {
                assertEquals(mode == hidden && status == playing, canRunTvSkips(mode, status,
                    playing = true, rendered = true, blocked = false))
            }
        }
        assertFalse(canRunTvSkips(hidden, playing, playing = false, rendered = true, blocked = false))
        assertFalse(canRunTvSkips(hidden, playing, playing = true, rendered = false, blocked = false))
        assertFalse(canRunTvSkips(hidden, playing, playing = true, rendered = true, blocked = true))
    }

    @Test fun cancellingTheCreditsCountdownDoesNotMarkTheEpisodeFinished() = runTest {
        val reports = mutableListOf<TvSeriesReport>()
        val history = TvSeriesSession("2", reports::add)
        val ticks = mutableListOf<Int>()
        suspend fun advance() {
            countDownTvCredits(ticks::add)
            history.report(TvMedia3PlaybackSnapshot(2_457_000, 2_520_000), ended = true)
        }
        val countdown = launch { advance() }
        delay(2_500)
        countdown.cancel()
        assertTrue(reports.isEmpty())
        assertEquals(listOf(5, 4, 3), ticks)
        ticks.clear()
        advance()
        assertEquals(listOf(5, 4, 3, 2, 1), ticks)
        history.beforeSwitch()
        assertEquals(2_520, reports.single().seconds)
        assertTrue(reports.single().completed)
    }

    @Test fun promptDoesNotHijackPauseOrAnOutstandingSeek() {
        val gate = TvPlaybackConfirmKey()
        val hidden = TvLongFormInteractionMode.Hidden
        val center = KeyEvent.KEYCODE_DPAD_CENTER
        fun press(selected: Boolean, pending: Boolean = false) = gate.resolve(
            center, KeyEvent.ACTION_DOWN, 0, hidden, pending, skipSelected = selected)
        assertEquals(TvConfirmAction.Toggle, press(false))
        assertEquals(TvConfirmAction.FinishStep, press(true, pending = true))
        assertEquals(TvConfirmAction.Skip, press(true))
        assertEquals(TvConfirmAction.Consume, gate.resolve(center, KeyEvent.ACTION_DOWN, 1, hidden, false))
        assertEquals(TvConfirmAction.Consume, gate.resolve(center, KeyEvent.ACTION_UP, 0, hidden, false))
        assertEquals(TvConfirmAction.Toggle, press(false))
    }
}
