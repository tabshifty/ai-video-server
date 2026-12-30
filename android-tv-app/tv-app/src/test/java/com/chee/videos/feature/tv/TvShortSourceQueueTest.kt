package com.chee.videos.feature.tv

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Test

class TvShortSourceQueueTest {
    private val a = TvShortTarget("a", "https://one/a")
    private val b = TvShortTarget("b", "https://one/b")
    private val c = TvShortTarget("c", "https://one/c")
    private val created = mutableListOf<TvShortPlaybackAttempt>()
    private val released = mutableListOf<TvShortPlaybackAttempt>()
    private val queue = TvShortSourceQueue<TvShortPlaybackAttempt>(
        TvShortPlaybackEntry.Local,
        create = { _, attempt, _ -> attempt.also { created.add(it) } },
        release = { released.add(it) },
    )

    @Test fun switchingReusesTheExactPreloadWithoutPlayingItEarly() {
        queue.switchTo(a) { _, _, hit -> assertFalse(hit) }
        val first = created.single()
        queue.preload(b)
        queue.preload(b)
        assertEquals(2, created.size)
        val warm = created.last()
        assertTrue(queue.isCurrent(first))
        assertFalse(queue.isCurrent(warm))
        assertTrue(released.isEmpty())

        queue.switchTo(b) { source, attempt, hit ->
            assertTrue(hit)
            assertSame(warm, source)
            assertSame(warm, attempt)
            assertTrue(queue.isCurrent(warm))
            assertTrue(released.isEmpty())
        }
        assertFalse(queue.isCurrent(first))
        assertEquals(listOf(first), released)
        queue.preload(c)
        queue.clear()
        queue.clear()
        assertEquals(created, released.sortedBy { it.attemptId })
        assertFalse(queue.isCurrent(warm))
    }

    @Test fun changingDirectionDroppingFailedPreloadAndRetryNeverReuseTheWrongSource() {
        queue.switchTo(b) { _, _, _ -> }
        queue.preload(c)
        val obsolete = created.last()
        queue.preload(a)
        assertEquals(listOf(obsolete), released)
        queue.discardPreload(obsolete)
        val previous = created.last()
        queue.switchTo(a) { source, _, hit -> assertTrue(hit); assertSame(previous, source) }
        queue.preload(b)
        queue.discardPreload(created.last())
        queue.switchTo(b) { _, _, hit -> assertFalse(hit) }
        queue.preload(c)
        queue.switchTo(c.copy(sourceUrl = "https://two/c")) { _, _, hit -> assertFalse(hit) }
        val beforeRetry = created.last()
        queue.switchTo(c.copy(sourceUrl = "https://two/c"), retries = 1) { _, attempt, hit ->
            assertFalse(hit)
            assertEquals(1, attempt.retries)
            assertFalse(queue.isCurrent(beforeRetry))
        }
        queue.clear()
        assertEquals(created, released.sortedBy { it.attemptId })
    }

    @Test fun fastSkippingDropsUnusedVideoAndLateFramesEvenOnReturnToSameId() {
        queue.switchTo(a) { _, _, _ -> }
        val first = created.single()
        queue.preload(b)
        queue.switchTo(c) { _, _, hit -> assertFalse(hit) }
        queue.switchTo(a) { _, _, hit -> assertFalse(hit) }
        assertFalse(queue.isCurrent(first))
        assertTrue(queue.isCurrent(created.last()))
        queue.preload(b)
        queue.discardPreload()
        queue.switchTo(b) { _, _, hit -> assertFalse(hit) }
        queue.clear()
        assertEquals(created, released.sortedBy { it.attemptId })
    }

    @Test fun nextPosterComesFirstWithNoDuplicateOrOutOfRangeRequests() {
        val paths = listOf("/two", "/before", "/current", "next", "https://one/before")
        assertEquals(
            listOf("https://one/next", "https://one/before", "https://one/two"),
            tvShortNearbyPosters("https://one/", 2, paths::getOrNull),
        )
        assertEquals(
            listOf("https://one/before", "https://one/current"),
            tvShortNearbyPosters("https://one", 0, paths::getOrNull),
        )
        assertTrue(tvShortNearbyPosters("https://one", 0) { null }.isEmpty())
    }

    @Test fun repeatingTheSameVideoAsANewEntryRequiresANewFirstFrame() {
        queue.switchTo(a) { _, _, _ -> }
        val previous = created.single()
        queue.preload(a)
        assertEquals(1, created.size)
        queue.switchTo(a) { _, attempt, hit ->
            assertFalse(hit)
            assertFalse(queue.isCurrent(previous))
            assertTrue(queue.isCurrent(attempt))
        }
        assertEquals(listOf(previous), released)
    }

    @Test fun videoPreloadingWaitsForHeadroomExceptWhenCurrentVideoIsFullyBuffered() {
        assertFalse(canPreloadTvShort(1_000, 2_000, 8_000))
        assertFalse(canPreloadTvShort(1_000, 2_000, -1))
        assertTrue(canPreloadTvShort(3_000, 4_000, 8_000))
        assertTrue(canPreloadTvShort(500, 2_000, 2_000))
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test fun shortBufferingDoesNotFlashTheSpinnerAndLongBufferingStillShowsIt() = runTest {
        var shown = false
        val fast = launch { delayTvShortLoading { shown = true } }
        advanceTimeBy(100)
        fast.cancel()
        advanceTimeBy(400)
        assertFalse(shown)
        launch { delayTvShortLoading { shown = true } }
        advanceTimeBy(200)
        runCurrent()
        assertTrue(shown)
    }
}
