package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvCatalogWallItemDto
import org.junit.Assert.*
import org.junit.Test

class TvAvCatalogTest {
    private val item = TvCatalogWallItemDto("片源", "av", "ABC-001", overview = "  ", posterUrl = "  ")

    @Test fun bothLayoutsFillCoverBoundsAndKeepTheAlternativeImage() {
        val source = java.io.File("src/main/java/com/chee/videos/feature/tv/TvAvCatalog.kt").readText()
        val poster = source.substringAfter("private fun AvPoster(").substringBefore("private fun EmptyPoster(")
        assertTrue(poster.contains("contentScale = ContentScale.Crop"))
        assertFalse(poster.contains("ContentScale.Fit"))
        assertTrue(poster.contains("item.coverFor(!compact)"))
        assertTrue(poster.contains("onAspect(image.intrinsicWidth > image.intrinsicHeight)"))
    }

    @Test fun missingDataKeepsPlaybackTargetAndPlaceholders() {
        val card = tvAvCard(item)
        assertEquals("暂无简介", card.summary)
        assertEquals("演员未知", card.actors)
        assertNull(card.poster)
        assertEquals("片源", card.id)
        assertEquals("ABC-001", card.code)
        assertNull(card.saved)
    }

    @Test fun preferExplicitPlaybackIdAndTrimOnlyMissingFields() {
        val card = tvAvCard(item.copy(videoId = "视频", overview = "简介 ", actors = "甲、乙", posterUrl = "/poster"))
        assertEquals("视频", card.id)
        assertEquals("简介", card.summary)
        assertEquals("/poster", card.poster)
        assertEquals("甲、乙", card.actors)
        assertEquals(false, card.saved)
    }

    @Test fun layoutPicksTheMatchingCoverAndFallsBackToTheOnlyImage() {
        val card = tvAvCard(item.copy(posterUrl = "/portrait", backdropUrl = " /wide "))
        assertEquals("/portrait", card.coverFor(compact = false))
        assertEquals("/wide", card.coverFor(compact = true))
        assertEquals("/portrait", tvAvCard(item.copy(posterUrl = "/portrait")).coverFor(true))
        assertEquals("/wide", tvAvCard(item.copy(backdropUrl = "/wide")).coverFor(false))
        assertNull(tvAvCard(item).coverFor(true))
    }

    @Test fun verticalNavigationKeepsColumnAndHandlesLastOddCard() {
        assertEquals(5, tvAvMoveRow(3, 1, 7))
        assertEquals(6, tvAvMoveRow(5, 1, 7))
        assertEquals(2, tvAvMoveRow(4, -1, 7))
        assertEquals(6, tvAvMoveRow(6, 1, 7))
    }

    @Test fun avSearchGoesStraightToPlayerAndMoviesKeepDetails() {
        assertEquals(buildTvLongFormPlayerRoute("1", "av"), buildTvCatalogItemRoute("1", "av"))
        assertEquals(buildTvLongFormDetailRoute("2", "movie"), buildTvCatalogItemRoute("2", "movie"))
    }

    @Test fun posterRowsKeepColumnAndClampShortLastRow() {
        assertEquals(5, tvAvMoveRow(2, 1, 8, 3))
        assertEquals(7, tvAvMoveRow(5, 1, 8, 3))
        assertEquals(30, tvAvMoveRow(26, 1, 57, 4))
        assertEquals(56, tvAvMoveRow(55, 1, 57, 4))
        assertEquals(52, tvAvMoveRow(56, -1, 57, 4))
    }

    @Test fun appendAndRefreshPreservePositionAndDeduplicate() {
        val first = (1..AvPageSize).map { tvAvCard(item.copy(id = it.toString())) }
        val initial = TvAvState().mergePage(1, first, 25).copy(focus = 20)
        assertTrue(initial.hasMore)
        val last = tvAvCard(item.copy(id = "25"))
        val all = initial.mergePage(2, listOf(first.last(), last), 25)
        assertEquals(25, all.items.size)
        assertEquals(20, all.focus)
        assertFalse(all.hasMore)
        val removed = all.copy(focus = 24).mergePage(2, emptyList(), 24)
        assertEquals(23, removed.focus)
        assertFalse(removed.loading)
        assertEquals(all.focusRevision + 1, removed.focusRevision)
    }

    @Test fun directoryCardsHaveCountAndNoVideoActions() {
        val card = tvAvCard(item.copy(type = "av_collection", videoCount = 12))
        assertEquals(12, card.count)
        assertNull(card.saved)
    }
}
