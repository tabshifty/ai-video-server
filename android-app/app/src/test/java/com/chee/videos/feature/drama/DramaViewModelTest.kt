package com.chee.videos.feature.drama

import androidx.lifecycle.SavedStateHandle
import com.chee.videos.core.model.*
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.*
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.*
import com.chee.videos.core.testing.MainDispatcherRule
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class DramaViewModelTest {
    @get:Rule val mainDispatcherRule = MainDispatcherRule()
    private fun detail() = DramaDetail("drama", "测试短剧", listOf(
        DramaEpisode("v1", 1), DramaEpisode("v3", 3), DramaEpisode("v5", 5)), "v3", 12)

    @Test fun resumeAndManualSelectionHaveDifferentStartPositionsAndDoNotWrap() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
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
        assertEquals(DramaProgress("v1", 8, false), store.saved.single())
    }
    @Test fun retryKeepsPositionAndNetworkFailureDoesNotMeanDeletion() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
        advanceUntilIdle()
        store.failure = java.io.IOException("offline")
        vm.retry(18_000)
        advanceUntilIdle()
        assertFalse(vm.uiState.value.removed)
        assertNotNull(vm.uiState.value.error)
        assertEquals(18_000L, vm.uiState.value.startMs)
        store.failure = null
        vm.retry(18_000)
        advanceUntilIdle()
        assertEquals("v3", vm.uiState.value.episode?.videoId)
        assertEquals(18_000L, vm.uiState.value.startMs)
        store.payload = detail().copy(episodes = listOf(DramaEpisode("v1", 1)))
        vm.retry(18_000)
        advanceUntilIdle()
        assertTrue(vm.uiState.value.removed)
    }
    @Test fun staleRetryCannotReplaceTheLatestAttempt() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
        advanceUntilIdle()
        val old = CompletableDeferred<Result<DramaDetail>>()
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

    @Test fun missingResumeEpisodeStartsAtFirstEpisodeWithoutOldOffset() = runTest {
        val store = FakeDramaStore(detail().copy(resumeVideoId = "deleted"))
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
        advanceUntilIdle()
        assertEquals("v1", vm.uiState.value.episode?.videoId)
        assertEquals(0L, vm.uiState.value.startMs)
    }

    @Test fun http404MeansRemovedButServerFailureDoesNot() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
        advanceUntilIdle()
        store.failure = AppException("服务暂不可用", 500)
        vm.retry(12_000); advanceUntilIdle()
        assertFalse(vm.uiState.value.removed)
        store.failure = retrofit2.HttpException(retrofit2.Response.error<Unit>(404,
            "".toResponseBody()))
        vm.retry(vm.uiState.value.startMs); advanceUntilIdle()
        assertTrue(vm.uiState.value.removed)
    }

    @Test fun accountChangeWhileLoadingCannotInstallAnotherAccountsResume() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaPlayerViewModel(SavedStateHandle(mapOf(DramaIdArg to "drama")), store)
        advanceUntilIdle()
        val result = CompletableDeferred<Result<DramaDetail>>()
        store.pending = result
        vm.retry(7_000); runCurrent()
        store.account = "http://server|another|"
        result.complete(Result.success(detail().copy(resumeSeconds = 99)))
        advanceUntilIdle()
        assertNotNull(vm.uiState.value.error)
        assertEquals(7_000L, vm.uiState.value.startMs)
        assertEquals(1L, vm.uiState.value.attempt)
    }
    @Test fun reenterRefreshesAnEmptyCatalogAndFailedRefreshKeepsExistingCards() = runTest {
        val store = FakeDramaStore(detail())
        val vm = DramaCatalogViewModel(store)
        advanceUntilIdle()
        assertFalse(vm.uiState.value.hasMore)
        store.pages[1] = Result.success(DramaCatalog(listOf(DramaCard("new", "新短剧")), 1))
        vm.refresh(); advanceUntilIdle()
        assertEquals("new", vm.uiState.value.items.single().id)
        store.pages[1] = Result.failure(java.io.IOException())
        vm.refresh(); advanceUntilIdle()
        assertEquals("new", vm.uiState.value.items.single().id)
        store.pages[1] = Result.success(DramaCatalog())
        vm.loadMore(); advanceUntilIdle()
        assertTrue(vm.uiState.value.items.isEmpty())
        assertEquals(listOf(1, 1, 1, 1), store.pageRequests)
    }

    @Test fun failedPaginationRetriesSamePageWithoutDiscardingCards() = runTest {
        val store = FakeDramaStore(detail())
        store.pages[1] = Result.success(DramaCatalog(listOf(DramaCard("one", "第一部")), 2))
        store.pages[2] = Result.failure(java.io.IOException())
        val vm = DramaCatalogViewModel(store)
        advanceUntilIdle()
        vm.loadMore(); advanceUntilIdle()
        assertEquals(listOf("one"), vm.uiState.value.items.map { it.id })
        store.pages[2] = Result.success(DramaCatalog(listOf(DramaCard("two", "第二部")), 2))
        vm.loadMore(); advanceUntilIdle()
        assertEquals(listOf(1, 2, 2), store.pageRequests)
        assertFalse(vm.uiState.value.hasMore)
        assertEquals(2, vm.uiState.value.items.size)
    }
}

private class FakeDramaStore(var payload: DramaDetail) : DramaStore {
    var account = "http://server|user|"
    var failure: Throwable? = null
    var pending: CompletableDeferred<Result<DramaDetail>>? = null
    val saved = mutableListOf<DramaProgress>()
    val pages = mutableMapOf<Int, Result<DramaCatalog>>()
    val pageRequests = mutableListOf<Int>()
    override suspend fun accountKey() = account
    override suspend fun catalog(page: Int): Result<DramaCatalog> {
        pageRequests += page
        return pages[page] ?: Result.success(DramaCatalog())
    }
    override suspend fun detail(id: String) = pending?.await() ?: failure?.let { Result.failure(it) } ?: Result.success(payload)
    override fun save(account: String, dramaId: String, progress: DramaProgress) { saved += progress }
}
