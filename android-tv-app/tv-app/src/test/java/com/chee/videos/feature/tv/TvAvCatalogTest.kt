package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvCatalogWallItemDto
import org.junit.Assert.*
import org.junit.Test

class TvAvCatalogTest {
    private val item = TvCatalogWallItemDto("片源", "av", "ABC-001", overview = "  ", posterUrl = "  ")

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
}
