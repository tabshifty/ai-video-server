package com.chee.videos.feature.tv

import com.chee.videos.core.util.MovieDirectoryKind
import com.chee.videos.core.util.MovieMemberPrefix
import com.chee.videos.core.util.UrlBuilder
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

class TvMovieCollectionsTest {
    @get:Rule val dispatcher = MainDispatcherRule()
    private val id = "01234567-89ab-cdef-0123-456789abcdef"
    private val root = "https://example.com"

    @Test
    fun movieWallDirectoryAndMembersHaveDistinctDestinations() {
        val path = "$root/api/v1/tv/movie-collections"
        assertEquals("$root/api/v1/tv/catalog", UrlBuilder.tvCatalogWall(root, "movie"))
        assertEquals(path, UrlBuilder.tvCatalogWall(root, MovieDirectoryKind))
        assertEquals("$path/$id/videos", UrlBuilder.tvCatalogWall(root, MovieMemberPrefix + id))
        assertTrue(runCatching { UrlBuilder.tvCatalogWall(root, MovieMemberPrefix + "../") }.isFailure)
        assertTrue(resolveTvCatalogWallSpec("movie").showMovieCollections)
        assertFalse(resolveTvCatalogWallSpec(MovieDirectoryKind).showMovieCollections)
        assertFalse(resolveTvCatalogWallSpec(MovieMemberPrefix + id).showMovieCollections)
        assertFalse(resolveTvCatalogWallSpec("av").showMovieCollections)
    }

    @Test
    fun directoryKeepsCountAndOpensMembersWithoutChangingAdminOrder() = runTest {
        val card = tvPosterWallItem(id, "movie_collection", "精选").copy(videoCount = 12)
        val repo = FakeTvRepository(posterWallPages = listOf(tvPosterWallPage(items = listOf(card))))
        val model = TvPosterWallViewModel(repo, MovieDirectoryKind)
        model.awaitIdle()
        model.changeSort("release", "asc")
        assertEquals(MovieDirectoryKind, repo.posterWallRequests.single().kind)
        assertEquals("电影合集", model.uiState.value.title)
        val item = model.uiState.value.items.single()
        assertEquals(12, item.videoCount)
        assertEquals("movie_collection", item.type)
        assertEquals(buildTvCatalogWallRoute(MovieMemberPrefix + id, "精选"), item.posterWallRoute())
        assertEquals(buildTvLongFormDetailRoute(id, "movie"), item.copy(type = "movie").posterWallRoute())
    }

    @Test
    fun coverAuthenticationOnlyAppliesToTheMatchingLocalCollection() {
        val cover = "/api/v1/movie-collections/$id/cover?v=23"
        val item = tvCatalogWallItemToUiModel(
            tvPosterWallItem(id, "movie_collection", "星海").copy(posterUrl = cover),
        )
        assertTrue(item.usesPrivateMovieCover())
        assertFalse(item.copy(posterUrl = "https://example.org$cover").usesPrivateMovieCover())
        assertFalse(item.copy(id = "other").usesPrivateMovieCover())
        assertFalse(item.copy(type = "movie").usesPrivateMovieCover())
    }

    @Test
    fun directoryRejectsMovieResultsWithoutOpeningTheFullCatalog() = runTest {
        val page = tvPosterWallPage(items = listOf(tvPosterWallItem()))
        val repo = FakeTvRepository(posterWallPages = listOf(page))
        val model = TvPosterWallViewModel(repo, MovieDirectoryKind)
        model.awaitIdle()
        assertTrue(model.uiState.value.items.isEmpty())
        assertFalse(model.uiState.value.errorMessage.isNullOrBlank())
        assertEquals(MovieDirectoryKind, repo.posterWallRequests.single().kind)
    }

    @Test
    fun memberListClearsWhenCollectionIsDisabledDuringPaging() = runTest {
        val first = tvPosterWallPage(totalCount = 2, items = listOf(tvPosterWallItem()))
        val repo = FakeTvRepository(posterWallPages = listOf(first, tvPosterWallPage(page = 2)))
        val model = TvPosterWallViewModel(repo, MovieMemberPrefix + id)
        model.awaitIdle()
        assertEquals(1, model.uiState.value.items.size)
        model.loadMoreIfNeeded(0)
        model.awaitIdle()
        assertEquals(0, model.uiState.value.totalCount)
        assertTrue(model.uiState.value.items.isEmpty())
    }

    @Test
    fun membersKeepCollectionScopeForSortingAndPaging() = runTest {
        val kind = MovieMemberPrefix + id
        val page = tvPosterWallPage(totalCount = 2, items = listOf(tvPosterWallItem()))
        val repo = FakeTvRepository(posterWallPages = listOf(page, page.copy(page = 2)))
        val model = TvPosterWallViewModel(repo, kind, "科幻 + 100%")
        model.awaitIdle()
        assertEquals("科幻 + 100%", model.uiState.value.title)
        model.loadMoreIfNeeded(0)
        model.awaitIdle()
        model.changeSort("release", "asc")
        model.awaitIdle()
        assertEquals(listOf(1, 2, 1), repo.posterWallRequests.map { it.page })
        assertTrue(repo.posterWallRequests.all { it.kind == kind })
        assertEquals("release", repo.posterWallRequests.last().sortBy)
    }
}
