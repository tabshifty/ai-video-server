package com.chee.videos.feature.tv

import androidx.lifecycle.SavedStateHandle
import com.chee.videos.core.model.*
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class TvDramaViewModelTest {
    @get:Rule val mainDispatcherRule = MainDispatcherRule()
    private fun detail() = TvDramaDetail("drama", "测试短剧", listOf(
        TvDramaEpisode("v1", 1), TvDramaEpisode("v3", 3), TvDramaEpisode("v5", 5)), "v3", 12)

    @Test fun explicitEpisodeUsesVideoIdAndNeverInheritsAnotherEpisodesProgress() = runTest {
        val store = FakeDramaStore(detail())
        val vm = TvDramaPlayerViewModel(SavedStateHandle(mapOf(TvDramaIdArg to "drama", TvDramaEpisodeArg to "v5")), store)
        advanceUntilIdle()
        assertEquals("v5", vm.uiState.value.episode?.videoId)
        assertEquals(0L, vm.uiState.value.startMs)
        assertEquals("tv/drama/a%2Fb?episode=v%2F5", buildTvDramaPlayerRoute("a/b", "v/5"))
    }

    @Test fun resumeAndManualSelectionHaveDifferentStartPositionsAndDoNotWrap() = runTest {
        val store = FakeDramaStore(detail())
        val vm = TvDramaPlayerViewModel(SavedStateHandle(mapOf(TvDramaIdArg to "drama")), store)
        advanceUntilIdle()
        assertEquals("v3", vm.uiState.value.episode?.videoId)
        assertEquals(12_000L, vm.uiState.value.startMs)
        assertTrue(vm.select(2))
        assertEquals("v5", vm.uiState.value.episode?.videoId)
        assertEquals(0L, vm.uiState.value.startMs)
        assertFalse(vm.select(3))
        assertTrue(vm.select(0))
        assertFalse(vm.select(-1))
        vm.record("v1", 8_000, false)
        assertEquals(TvDramaProgress("v1", 8, false), store.saved.single())
    }
    @Test fun retryKeepsPositionAndNetworkFailureDoesNotMeanDeletion() = runTest {
        val store = FakeDramaStore(detail())
        val vm = TvDramaPlayerViewModel(SavedStateHandle(mapOf(TvDramaIdArg to "drama")), store)
        advanceUntilIdle()
        store.failure = java.io.IOException("offline")
        vm.retry(18_000)
        advanceUntilIdle()
        assertFalse(vm.uiState.value.removed)
        assertNotNull(vm.uiState.value.error)
        store.failure = null
        vm.retry(18_000)
        advanceUntilIdle()
        assertEquals("v3", vm.uiState.value.episode?.videoId)
        assertEquals(18_000L, vm.uiState.value.startMs)
        store.payload = detail().copy(episodes = listOf(TvDramaEpisode("v1", 1)))
        vm.retry(18_000)
        advanceUntilIdle()
        assertTrue(vm.uiState.value.removed)
    }
    @Test fun staleRetryCannotReplaceTheLatestAttempt() = runTest {
        val store = FakeDramaStore(detail())
        val vm = TvDramaPlayerViewModel(SavedStateHandle(mapOf(TvDramaIdArg to "drama")), store)
        advanceUntilIdle()
        val old = CompletableDeferred<Result<TvDramaDetail>>()
        store.pending = old
        vm.retry(8_000)
        runCurrent()
        store.pending = null
        vm.retry(15_000)
        advanceUntilIdle()
        old.complete(Result.success(detail().copy(title = "过期结果")))
        advanceUntilIdle()
        assertEquals("测试短剧", vm.uiState.value.detail?.title)
        assertEquals(15_000L, vm.uiState.value.startMs)
    }
    @Test fun reenterRefreshesAnEmptyCatalogAndFailedRefreshKeepsExistingCards() = runTest {
        val store = FakeDramaStore(detail())
        val vm = TvDramaCatalogViewModel(store)
        advanceUntilIdle()
        assertFalse(vm.uiState.value.hasMore)
        store.pages[1] = Result.success(TvDramaCatalog(listOf(TvDramaCard("new", "新短剧")), 1))
        vm.refresh(); advanceUntilIdle()
        assertEquals("new", vm.uiState.value.items.single().id)
        store.pages[1] = Result.failure(java.io.IOException())
        vm.refresh(); advanceUntilIdle()
        assertEquals("new", vm.uiState.value.items.single().id)
        store.pages[1] = Result.success(TvDramaCatalog())
        vm.loadMore(); advanceUntilIdle()
        assertTrue(vm.uiState.value.items.isEmpty())
        assertEquals(listOf(1, 1, 1, 1), store.pageRequests)
    }

    @Test fun failedPaginationRetriesSamePageWithoutDiscardingCards() = runTest {
        val store = FakeDramaStore(detail())
        store.pages[1] = Result.success(TvDramaCatalog(listOf(TvDramaCard("one", "第一部")), 2))
        store.pages[2] = Result.failure(java.io.IOException())
        val vm = TvDramaCatalogViewModel(store)
        advanceUntilIdle()
        vm.loadMore(); advanceUntilIdle()
        assertEquals(listOf("one"), vm.uiState.value.items.map { it.id })
        store.pages[2] = Result.success(TvDramaCatalog(listOf(TvDramaCard("two", "第二部")), 2))
        vm.loadMore(); advanceUntilIdle()
        assertEquals(listOf(1, 2, 2), store.pageRequests)
        assertFalse(vm.uiState.value.hasMore)
        assertEquals(2, vm.uiState.value.items.size)
    }
}

private class FakeDramaStore(var payload: TvDramaDetail) : TvDramaStore {
    var failure: Throwable? = null
    var pending: CompletableDeferred<Result<TvDramaDetail>>? = null
    val saved = mutableListOf<TvDramaProgress>()
    val pages = mutableMapOf<Int, Result<TvDramaCatalog>>()
    val pageRequests = mutableListOf<Int>()
    override suspend fun accountKey() = "http://server|user|"
    override suspend fun catalog(page: Int): Result<TvDramaCatalog> {
        pageRequests += page
        return pages[page] ?: Result.success(TvDramaCatalog())
    }
    override suspend fun detail(id: String) = pending?.await() ?: failure?.let { Result.failure(it) } ?: Result.success(payload)
    override fun save(account: String, dramaId: String, progress: TvDramaProgress) { saved += progress }
}
