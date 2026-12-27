package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvAppRelease
import com.chee.videos.core.model.TvReleaseApk
import com.chee.videos.core.testing.MainDispatcherRule
import java.io.File
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class TvUpdateViewModelTest {
    @get:Rule val main = MainDispatcherRule()
    private val apk = TvReleaseApk("armeabi-v7a", 456)
    private val update = TvUpdateResult.Available(
        TvAppRelease(1, "android_tv", "com.chee.videos.tv", 180, "0.1.180", abiItems = listOf(apk)), apk,
    )
    private var checks = 0
    private var downloads = 0
    private var result: suspend () -> TvUpdateResult = { update }
    private val model = TvUpdateViewModel(object : TvUpdateSource {
        override suspend fun check(baseUrl: String, token: String): TvUpdateResult {
            checks++
            return result()
        }

        override suspend fun download(
            baseUrl: String, token: String, update: TvUpdateResult.Available, progress: suspend (Int) -> Unit,
        ): File {
            downloads++
            progress(50)
            return File("test.apk")
        }
    })

    @Test
    fun automaticChecksAreSilentUnlessANewerPackageExists() = runTest {
        result = { TvUpdateResult.Incompatible }
        model.foreground("server", "token")
        advanceUntilIdle()
        assertNull(model.state.value)
        model.manualCheck("server", "token")
        advanceUntilIdle()
        assertTrue(model.state.value is TvUpdateUi.Message)
        model.dismiss()
        result = { error("断网") }
        model.background()
        model.foreground("server", "token")
        advanceUntilIdle()
        assertNull(model.state.value)
        model.manualCheck("server", "token")
        advanceUntilIdle()
        assertTrue(model.state.value is TvUpdateUi.Message)
    }

    @Test
    fun tokenRefreshAndReturningFromSettingsDoNotDuplicatePromptsOrDownloads() = runTest {
        model.foreground("server", "old")
        advanceUntilIdle()
        assertEquals(TvUpdateUi.Offer(update), model.state.value)
        model.dismiss()
        model.foreground("server", "fresh")
        advanceUntilIdle()
        assertEquals(1, checks)
        assertNull(model.state.value)
        model.background()
        model.foreground("server", "fresh")
        advanceUntilIdle()
        assertEquals(2, checks)
        assertEquals(0, downloads)
        model.download("server", "fresh")
        model.download("server", "fresh")
        advanceUntilIdle()
        model.background()
        model.foreground("server", "fresh")
        advanceUntilIdle()
        assertEquals(1, downloads)
        assertEquals(2, checks)
        assertTrue(model.state.value is TvUpdateUi.Ready)
        model.dismiss()
        model.foreground("server", "renewed")
        advanceUntilIdle()
        assertNull(model.state.value)
        assertEquals(2, checks)
    }

    @Test
    fun failedAutomaticCheckRetriesAfterLoginRefreshButManualDismissalIsRespected() = runTest {
        result = { error("登录已过期") }
        model.foreground("server", "old")
        advanceUntilIdle()
        assertNull(model.state.value)
        result = { TvUpdateResult.Current }
        model.foreground("server", "new")
        advanceUntilIdle()
        assertEquals(2, checks)
        assertNull(model.state.value)
        model.manualCheck("server", "new")
        advanceUntilIdle()
        assertEquals(TvUpdateUi.Message("当前已是最新版本"), model.state.value)
        model.dismiss()
        model.foreground("server", "renewed")
        advanceUntilIdle()
        assertEquals(3, checks)
    }

    @Test
    fun manualCheckJoinsTheStartupRequestAndCancellationIgnoresLateResponses() = runTest {
        val delayed = CompletableDeferred<TvUpdateResult>()
        result = { withContext(NonCancellable) { delayed.await() } }
        model.foreground("server", "token")
        runCurrent()
        model.manualCheck("server", "token")
        runCurrent()
        assertEquals(1, checks)
        assertEquals(TvUpdateUi.Checking, model.state.value)
        model.dismiss()
        delayed.complete(update)
        advanceUntilIdle()
        assertNull(model.state.value)
        model.foreground("server", "renewed")
        advanceUntilIdle()
        assertEquals(1, checks)
    }
}
