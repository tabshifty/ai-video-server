package com.chee.videos.feature.tv

import androidx.lifecycle.SavedStateHandle
import com.chee.videos.core.model.TvRemoteSessionDto
import com.chee.videos.core.model.TvRemoteSessionItemDto
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class TvRemotePlaybackViewModelTest {
    @get:Rule val mainDispatcherRule = MainDispatcherRule()

    private val items = listOf("a", "b", "c").map { TvRemoteSessionItemDto(it, "标题 $it") }
    private fun session(index: Int) = TvRemoteSessionDto(
        sessionId = "session", deviceId = "tv", status = "active", items = items,
        currentIndex = index, currentVideoId = items[index].videoId, currentItem = items[index],
        hasPrevious = index > 0, hasNext = index < items.lastIndex,
    )

    private fun viewModel(repository: TvRepository) = TvRemotePlaybackViewModel(
        repository, SavedStateHandle(mapOf(TvRemotePlaybackSessionIdArg to "session")),
    )

    @Test fun onlyAnExistingNextShortFromTheActiveSessionMayBePreloaded() {
        assertEquals("b", session(0).nextKnownShort()?.videoId)
        assertNull(session(0).copy(hasNext = false).nextKnownShort())
        assertNull(session(0).copy(status = "ended").nextKnownShort())
        assertNull(session(0).copy(currentIndex = -1).nextKnownShort())
        assertNull(session(2).copy(hasNext = true).nextKnownShort())
        assertNull(session(0).copy(items = listOf(items[0], items[1].copy(type = "movie"))).nextKnownShort())
    }

    @Test fun sameVideoAtAnotherPositionStartsANewPlaybackButMetadataChangesDoNot() {
        val original = TvRemotePlaybackUiState(session = session(0))
        val updated = original.copy(session = session(0).copy(autoplayNextEnabled = false))
        val repeated = original.copy(session = session(0).copy(currentIndex = 1, items = listOf(items[0], items[0])))
        assertEquals(original.autoplayKey, updated.autoplayKey)
        assertNotEquals(original.autoplayKey, repeated.autoplayKey)
    }

    @Test fun stoppingWhileQueryIsSuspendedDoesNotSurfaceCancellationAsAnError() = runTest {
        val wait = CompletableDeferred<Result<TvRemoteSessionDto>>()
        val vm = viewModel(object : TvRepository by FakeTvRepository() {
            override suspend fun fetchTvRemoteSession(sessionId: String) =
                runCatching { wait.await().getOrThrow() }
        })
        vm.setPollingEnabled(true)
        vm.setPollingEnabled(false)
        runCurrent()
        assertNull(vm.uiState.value.session)
        assertNull(vm.uiState.value.errorMessage)
        assertTrue(vm.uiState.value.loading)
    }

    @Test fun foregroundPollsOncePerSecondBacksOffOnFailureAndStopsOnExit() = runTest {
        var calls = 0
        val vm = viewModel(object : TvRepository by FakeTvRepository() {
            override suspend fun fetchTvRemoteSession(sessionId: String) = when (++calls) {
                1 -> Result.success(session(0))
                2 -> Result.success(session(1))
                3 -> Result.failure(IllegalStateException("暂时不可用"))
                else -> Result.success(session(2))
            }
        })
        vm.setPollingEnabled(true)
        vm.setPollingEnabled(true)
        try {
            assertEquals(1, calls)
            advanceTimeBy(1_000)
            runCurrent()
            assertEquals("b", vm.uiState.value.session?.currentVideoId)
            assertEquals("https://example.com/api/v1/videos/b/source", vm.uiState.value.currentSourceUrl)
            advanceTimeBy(1_000)
            runCurrent()
            assertEquals(3, calls)
            assertEquals("b", vm.uiState.value.session?.currentVideoId)
            advanceTimeBy(4_999)
            assertEquals(3, calls)
            advanceTimeBy(1)
            runCurrent()
            assertEquals("c", vm.uiState.value.session?.currentVideoId)
            assertNull(vm.uiState.value.errorMessage)
        } finally {
            vm.setPollingEnabled(false)
        }
        advanceTimeBy(10_000)
        assertEquals(4, calls)
    }

    @Test fun slowPollCannotUndoRemoteActionEvenWhenBothReturnOutOfOrder() = runTest {
        val slowPoll = CompletableDeferred<Result<TvRemoteSessionDto>>()
        var calls = 0
        val vm = viewModel(object : TvRepository by FakeTvRepository() {
            override suspend fun fetchTvRemoteSession(sessionId: String) =
                if (++calls == 1) Result.success(session(0)) else slowPoll.await()
            override suspend fun tvRemoteNext(sessionId: String) = Result.success(session(1))
        })
        vm.setPollingEnabled(true)
        try {
            advanceTimeBy(5_000)
            runCurrent()
            assertEquals(2, calls)
            vm.next()
            slowPoll.complete(Result.success(session(0)))
            runCurrent()
            assertEquals("b", vm.uiState.value.session?.currentVideoId)
            assertFalse(vm.uiState.value.actionLoading)
        } finally {
            vm.setPollingEnabled(false)
        }
    }

    @Test fun previousWinsEvenIfAPollWasAlreadyReadingTheBaseUrl() = runTest {
        val pendingUrl = CompletableDeferred<String>()
        var reads = 0
        val vm = viewModel(object : TvRepository by FakeTvRepository() {
            override suspend fun fetchTvRemoteSession(sessionId: String) = Result.success(session(1))
            override suspend fun tvRemotePrevious(sessionId: String) = Result.success(session(0))
            override suspend fun readActiveBaseUrl() =
                if (++reads == 2) pendingUrl.await() else "https://example.com"
        })
        vm.setPollingEnabled(true)
        try {
            advanceTimeBy(1_000)
            runCurrent()
            assertEquals(2, reads)
            vm.previous()
            pendingUrl.complete("https://old.example.com")
            runCurrent()
            assertEquals("a", vm.uiState.value.session?.currentVideoId)
            assertEquals("https://example.com/api/v1/videos/a/source", vm.uiState.value.currentSourceUrl)
        } finally {
            vm.setPollingEnabled(false)
        }
    }

    @Test fun autoNextWaitsForServerAndDoesNotRaceWithPollingOrAnotherCommand() = runTest {
        val action = CompletableDeferred<Result<TvRemoteSessionDto>>()
        var calls = 0
        var actions = 0
        val vm = viewModel(object : TvRepository by FakeTvRepository() {
            override suspend fun fetchTvRemoteSession(sessionId: String): Result<TvRemoteSessionDto> {
                calls++
                return Result.success(session(0))
            }
            override suspend fun tvRemoteAutoNext(sessionId: String): Result<TvRemoteSessionDto> {
                actions++
                return action.await()
            }
        })
        vm.setPollingEnabled(true)
        try {
            vm.autoNext()
            vm.autoNext()
            advanceTimeBy(5_500)
            assertEquals("a", vm.uiState.value.session?.currentVideoId)
            assertEquals(1, actions)
            assertEquals(1, calls)
            action.complete(Result.success(session(2)))
            runCurrent()
            assertEquals("c", vm.uiState.value.session?.currentVideoId)
        } finally {
            vm.setPollingEnabled(false)
        }
    }
}
