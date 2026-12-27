package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import org.junit.Assert.*
import org.junit.Test

class TvSeriesPolicyTest {
    private fun episode(number: Int, season: Int = 2) = TvSeriesEpisode(
        id = "$season-$number", videoId = "v$season-$number", season = season, number = number, playable = true,
    )

    @Test fun horizontalFocusDrivesTheEpisodeHighlightLabelAndDescriptionTogether() {
        val detail = java.io.File("src/main/java/com/chee/videos/feature/tv/TvSeriesCatalog.kt").readText()
            .substringAfter("internal fun TvSeriesDetailScreen(")
        val content = detail.substringAfter("Banner(base, series) {")
        assertTrue("详情内容必须直接观察选集变化", content.contains("series.preferred(selected, season)"))
        assertTrue("每张卡片获焦时直接更新当前集", content.contains("if (it.isFocused) selected = ep.id"))
        assertTrue("焦点框与文字共用选中集", content.contains("episodesFocused && isTarget"))
        assertTrue("同一行内换集也重新对齐介绍", content.contains("LaunchedEffect(target.id, episodesFocused, pageEnd)"))
        assertTrue("不可在每次横移时重新请求初始焦点", content.contains("LaunchedTvInitialFocus(series.id, target.season)"))
    }

    @Test fun selectingAnotherEpisodeInTheSameSeasonOverridesHistoryEvenForEqualLengthDescriptions() {
        val series = TvSeries(episodes = (1..7).map {
            episode(it, 1).copy(description = if (it == 5) "" else "第 $it 集正文", watchedOrder = if (it == 1) 10 else 0)
        })
        for (number in listOf(1, 2, 3, 4, 5, 7, 4)) {
            val target = requireNotNull(series.preferred("1-$number", 1))
            assertEquals("第 1 季 · 第 $number 集", target.label)
            assertEquals(if (number == 5) "" else "第 $number 集正文", target.description)
            assertEquals("v1-$number", target.videoId)
        }
    }

    @Test fun selectedEpisodeDescriptionIsNotTruncatedAndSupportsRemoteReading() {
        val detail = java.io.File("src/main/java/com/chee/videos/feature/tv/TvSeriesCatalog.kt").readText()
            .substringAfter("internal fun TvSeriesDetailScreen(")
        val description = detail.substringAfter("Text(target.description,")
        assertFalse("分集介绍不能限制行数", description.contains("maxLines"))
        assertTrue("选集时页面要滚至介绍区域", detail.contains("pageScroll.animateScrollTo"))
        assertTrue("向下先露出介绍开头再翻动长文",
            detail.contains("pageScroll.scrollTo(pageEnd)") &&
                detail.indexOf("pageScroll.scrollTo(pageEnd)") < detail.indexOf("descriptionScroll.dispatchRawDelta"))
        assertTrue("换集从介绍第一行开始", detail.contains("key(target.id) { rememberScrollState() }"))
        assertTrue("超过可用高度的介绍仍能读完", description.contains(".verticalScroll(descriptionScroll)"))
        assertTrue("方向键只在选集行处理阅读", detail.contains("descriptionScroll.dispatchRawDelta"))
    }

    @Test fun longDescriptionsScrollInBothDirectionsAndReleaseUpAtTheStart() {
        fun move(offset: Int, down: Boolean, viewport: Int = 360, end: Int = 200) =
            tvEpisodeDescriptionDelta(down, offset, end, viewport, lineHeight = 40f)

        assertEquals(80f, move(0, true), 0f)
        assertEquals(40f, move(160, true), 0f)
        assertEquals(0f, move(200, true), 0f)
        assertEquals(-80f, move(200, false), 0f)
        assertEquals(-15f, move(15, false), 0f)
        assertEquals(0f, move(0, false), 0f)
        assertEquals(40f, move(0, true, viewport = 50), 0f)
        assertEquals(0f, move(0, true, end = 0), 0f)
        assertEquals(0f, move(0, true, end = Int.MAX_VALUE), 0f)
    }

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
        assertEquals(754_000L, previous.watchProgress.initialPositionMs(false))
        assertEquals(0L, previous.copy(duration = 720).watchProgress.initialPositionMs(false))
        assertEquals(0L, previous.copy(completed = true, seconds = 1200).watchProgress.initialPositionMs(false))
        assertEquals(episode(8), show.copy(episodes = listOf(first, episode(8), previous.copy(playable = false))).preferred())
    }

    @Test fun episodeChoicesAreScopedToTheSelectedEpisodeEvenWithLegacyCompletionFlags() {
        val middle = episode(8).copy(seconds = 754, duration = 2_000)
        val credits = episode(9).copy(seconds = 1_900, duration = 2_000, completed = true, watchedOrder = 3)
        val show = TvSeries(episodes = listOf(middle, credits, episode(10)))
        val choice = show.preferred()!!.watchProgress
        assertEquals("从头播放", choice.primaryLabel)
        assertTrue(choice.offerContinueAtEnd)
        assertEquals(0L, choice.initialPositionMs(true))
        assertEquals(1_900_000L, choice.initialPositionMs(false))
        assertFalse(choice.showTailNotice(quickPlay = false, fromBeginning = false))
        assertTrue(choice.showTailNotice(quickPlay = true, fromBeginning = false))
        val selected = show.preferred(middle.id)!!.watchProgress
        assertEquals("继续观看", selected.primaryLabel)
        assertFalse(selected.restartByDefault)
        assertFalse(selected.showTailNotice(quickPlay = true, fromBeginning = false))
        assertEquals(754_000L, selected.initialPositionMs(false))
        assertEquals("播放", show.preferred("2-10")!!.watchProgress.primaryLabel)
        val ended = credits.copy(seconds = 2_000).watchProgress
        assertEquals("已看完", ended.statusText)
        assertFalse(ended.offerContinueAtEnd)
        assertEquals(0L, ended.initialPositionMs(false))
        val drawer = show.episodeOptions(middle).single().episodes
        assertEquals("看到片尾", drawer[1].status)
        assertEquals(95, drawer[1].progressPercent)
    }

    @Test fun aPreviousCompletionCannotEraseNewProgressOrMakeAnOldEndFrameResumable() {
        val seen = episode(9).copy(seconds = 754, duration = 2_000, completed = true)
        assertEquals("继续观看", seen.watchProgress.primaryLabel)
        assertEquals(754_000L, seen.watchProgress.initialPositionMs(false))
        assertFalse(seen.watchProgress.restartByDefault)
        val oldEnd = seen.copy(seconds = 1_999)
        assertEquals("已看完", oldEnd.watchLabel)
        assertFalse(oldEnd.watchProgress.canResume)
        assertTrue(oldEnd.copy(completed = false).watchProgress.canResume)
    }

    @Test fun leavingDuringCreditsKeepsThisEpisodeResumableAndEndingAdvancesOnlyAfterPlayback() {
        val reports = mutableListOf<com.chee.videos.core.model.TvSeriesReport>()
        val active = TvSeriesSession("9", reports::add)
        active.capture(TvMedia3PlaybackSnapshot(1_970_000L, 2_000_000L))
        active.beforeSwitch()
        assertEquals(1_970, reports.single().seconds)
        assertFalse(reports.single().completed)
        val resumed = TvSeriesSession("9b", reports::add)
        resumed.report(TvMedia3PlaybackSnapshot(1_999_900L, 2_000_000L), ended = true)
        assertEquals(2_000, reports.last().seconds)
        assertTrue(reports.last().completed)
        val replay = TvSeriesSession("9c", reports::add)
        replay.capture(TvMedia3PlaybackSnapshot(8_000L, 2_000_000L))
        replay.beforeSwitch()
        assertEquals(2, reports.size)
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
        assertEquals(listOf(30, 754, 60), reports.map { it.seconds })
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
        assertEquals(754_000L, session.current(episode(9)).watchProgress.initialPositionMs(false))
        session.beforeSwitch()
        session.report(TvMedia3PlaybackSnapshot(2_000_000, 2_000_000), ended = true)
        assertEquals(754, reports.single().seconds)
        assertFalse(reports.single().completed)
    }
}
