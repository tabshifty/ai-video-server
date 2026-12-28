package com.chee.videos.feature.tv

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class TvPlaybackHeartbeatTest {
    @Test fun onlyActivePlayerReportsAndFailuresDoNotStopPlayback() = runTest {
        val runtime = MutableStateFlow(TvScreensaverRuntime(sessionKey = "甲", foreground = true))
        var calls = 0
        backgroundScope.launch {
            playbackHeartbeats(runtime, "甲") {
                if (++calls == 1) error("旧服务器无此接口")
            }
        }
        advanceTimeBy(30_000)
        assertEquals(0, calls)
        runtime.value = runtime.value.copy(playbackBusy = true)
        runCurrent()
        assertEquals(1, calls)
        runtime.value = runtime.value.copy(interactionSequence = 10)
        advanceTimeBy(20_001)
        assertEquals(2, calls)
        runtime.value = runtime.value.copy(playbackBusy = false)
        advanceTimeBy(60_000)
        runtime.value = runtime.value.copy(playbackBusy = true, foreground = false)
        advanceTimeBy(60_000)
        runtime.value = runtime.value.copy(sessionKey = "乙", foreground = true)
        advanceTimeBy(60_000)
        assertEquals(2, calls)
    }
}
