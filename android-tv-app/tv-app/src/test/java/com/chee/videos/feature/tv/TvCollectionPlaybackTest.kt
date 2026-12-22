package com.chee.videos.feature.tv

import org.junit.Assert.*
import org.junit.Test

class TvCollectionPlaybackTest {
    @Test fun sequentialCrossesPagesAndStopsAtEnd() {
        assertEquals(24, nextCollectionIndex(23, 25, false))
        assertNull(nextCollectionIndex(24, 25, false))
    }

    @Test fun randomSkipsCurrentAcrossWholeCollection() {
        assertEquals((0..24).toSet() - 12, (0..23).map { draw ->
            nextCollectionIndex(12, 25, true) { draw }
        }.toSet())
        assertEquals(0, nextCollectionIndex(1, 2, true))
    }

    @Test fun missingOrOnlyItemDoesNotAdvance() {
        for (shuffle in listOf(true, false)) {
            assertNull(nextCollectionIndex(-1, 12, shuffle))
            assertNull(nextCollectionIndex(0, 1, shuffle))
            assertNull(nextCollectionIndex(0, 0, shuffle))
        }
    }
}
