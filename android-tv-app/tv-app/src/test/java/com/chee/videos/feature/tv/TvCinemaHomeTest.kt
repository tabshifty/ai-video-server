package com.chee.videos.feature.tv

import com.chee.videos.core.model.HistoryItemDto
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.VideoDetailDto
import org.junit.Assert.*
import org.junit.Test

class TvCinemaHomeTest {
    private fun film(id: String, type: String = "movie") =
        TvHomeShelfItemUiModel(id, type, "影片$id", "简介", videoId = "play-$id")

    @Test fun recommendationsPreferFeaturedThenUpdatesAndKeepOnlyUniqueMovies() {
        val home = TvCatalogUiState(
            featured = film("2"),
            recentUpdates = listOf(film("1"), film("2"), film("av", "av"), film("3")),
            movies = listOf(film("4")),
        )
        assertEquals(listOf("2", "1", "3"), home.recommendations().map { it.id })
        assertEquals("play-2", home.recommendations().first().playbackId)
        assertEquals("4", home.copy(featured = null, recentUpdates = emptyList()).recommendations().single().id)
        assertTrue(TvCatalogUiState(av = listOf(film("av", "av"))).recommendations().isEmpty())
        assertEquals(5, home.copy(recentUpdates = (1..12).map { film("$it") }).recommendations().size)
    }

    @Test fun historyIgnoresOtherKindsDuplicatesAndCompletedMovies() {
        fun entry(id: String, kind: String = "movie", seconds: Int = 60) =
            HistoryItemDto(id, "影片$id", kind, duration = 361, watchSeconds = seconds)
        val results = movieResumeCards(listOf(entry("a", "av"), entry("b", "short"), entry("c", seconds = 360),
            entry("d"), entry("d"), entry("e", seconds = 15), entry("")))
        assertEquals(listOf("d"), results.map { it.playbackId })
        assertEquals("剩余 6 分钟", results.first().progressLabel)
        assertEquals(16, results.first().progressPercent)
    }

    @Test fun unfinishedCreditsStayOnTheExplicitResumeRailWithoutChangingQuickPlay() {
        fun film(id: String, seconds: Int) =
            HistoryItemDto(id, id, "movie", duration = 10_140, watchSeconds = seconds)
        val cards = movieResumeCards(listOf(
            film("finished", 10_140), film("credits", 9_940), film("middle", 4_356), film("trial", 29),
        ))
        assertEquals(listOf("credits", "middle"), cards.map { it.playbackId })
        assertEquals(200, cards.first().remainingSeconds)
        assertTrue(cards.first().nearMovieEnd)
        assertFalse(cards.last().nearMovieEnd)
        assertFalse(cards.first().startFromBeginning)
    }

    @Test fun resumeRailKeepsEachPlaybackRouteAndSkipsUnavailableOrPrivateItems() {
        val shows = listOf(TvSeries(id = "s", resumeVideo = "episode", resumeSeason = 2, resumeNumber = 4, resumeSeconds = 12),
            TvSeries(id = "empty"), TvSeries(id = "next", resumeVideo = "episode-2"))
        val cards = mergeTvResumeCards(listOf(film("1"), film("2"), film("3", "av")), shows)
        assertEquals(listOf("play-1", "episode", "play-2", "episode-2"), cards.map { it.playbackId })
        assertEquals("s", cards[1].id)
        assertEquals("第 2 季 · 第 4 集", cards[1].episodeLabel)
        assertFalse(cards[1].startFromBeginning)
        assertTrue(cards.last().startFromBeginning)
    }

    @Test fun legacyHomeKeepsTheSameCreditsAndTrialRulesWhenTimesAreAvailable() {
        fun cards(seconds: Int) = TvCatalogUiState(
            recentWatching = listOf(film("1")),
            continueWatching = TvContinueWatchingUiModel("movie", "影片", "play-1",
                watchSeconds = seconds, progressPercent = 98, durationSeconds = 10_140),
        ).resumeFallback()
        assertTrue(cards(29).isEmpty())
        assertFalse(cards(4_356).single().nearMovieEnd)
        assertTrue(cards(9_940).single().nearMovieEnd)
        assertTrue(cards(10_140).isEmpty())
    }

    @Test fun legacyHomeUsesSingleResumeAndNeverTreatsTitleAsId() {
        val old = TvContinueWatchingUiModel("movie", "片名", "id", progressPercent = 42)
        val home = TvCatalogUiState(continueWatching = old)
        assertEquals("已观看 42%", home.resumeFallback().single().progressLabel)
        assertTrue(home.copy(continueWatching = old.copy(videoId = null)).resumeFallback().isEmpty())
        assertTrue(home.copy(continueWatching = old.copy(type = "av")).resumeFallback().isEmpty())
        val combined = home.copy(recentWatching = listOf(film("b"), film("a", "av")))
        assertEquals(listOf("play-b", "id"), combined.resumeFallback().map { it.playbackId })
    }

    @Test fun onlyMatchingDetailsMayEnrichTheCurrentRecommendation() {
        val movie = film("3")
        val info = VideoDetailDto("play-3", "影片3", description = "影片的故事", duration = 7200,
            metadata = mapOf("tmdb" to mapOf("original_title" to "Example", "vote_average" to 8.23, "release_date" to "2024-03-01")))
        assertEquals(movie, movie.withMovieDetail(info.copy(id = "old")))
        val actual = movie.withMovieDetail(info)
        assertEquals("影片的故事", actual.description)
        assertEquals("8.2", actual.rating)
        assertEquals("Example", actual.originalTitle)
        assertEquals(false, actual.inWatchlist)
        assertTrue(actual.metaLine.contains("2024"))
        assertTrue(actual.metaLine.contains("2小时"))
        assertNull(movie.withMovieDetail(info.copy(metadata = null)).rating)
        val local = info.copy(metadata = mapOf("tmdb" to mapOf("backdrop_path" to "/videos/backdrop.jpg")))
        assertEquals("/api/v1/videos/play-3/thumbnail?variant=backdrop", movie.withMovieDetail(local).backdropUrl)
    }
}
