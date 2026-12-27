package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvAppRelease
import com.chee.videos.core.model.TvReleaseApk
import com.google.gson.Gson
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TvUpdateTest {
    private val arm32 = TvReleaseApk("armeabi-v7a", 456)
    private val arm64 = TvReleaseApk("arm64-v8a", 789)
    private val ba102 = listOf("armeabi-v7a", "armeabi")
    private val release = Gson().fromJson(
        """{"id":7,"client_type":"android_tv","package_name":"com.chee.videos.tv",
            "version_code":177,"version_name":"0.1.177","release_notes":"修复播放",
            "abi_items":[{"abi":"arm64-v8a","file_size":789},{"abi":"armeabi-v7a","file_size":456}]}""",
        TvAppRelease::class.java,
    )

    @Test
    fun ba102UsesOnlyThe32BitPackageAndSkipsANewerArm64OnlyRelease() {
        val newest = release.copy(id = 9, versionCode = 179, abiItems = listOf(arm64))
        val older = release.copy(id = 5, versionCode = 176)
        val result = selectTvUpdate(listOf(older, newest, release), 174, ba102)
        assertEquals(TvUpdateResult.Available(release, arm32), result)
        assertEquals("修复播放", release.releaseNotes)
    }

    @Test
    fun followsDeviceAbiPreferenceEvenIfTheServerLists32BitFirst() {
        val both = release.copy(abiItems = listOf(arm32, arm64))
        val device = listOf(arm64.abi, arm32.abi)
        assertEquals(TvUpdateResult.Available(both, arm64), selectTvUpdate(listOf(both), 176, device))
        assertEquals(TvUpdateResult.Incompatible, selectTvUpdate(listOf(both), 176, listOf("x86")))
    }

    @Test
    fun comparesVersionCodeAndNeverOffersRollbackOrAnotherClient() {
        val releases = listOf(
            release.copy(versionName = "99.9.9"),
            release.copy(versionCode = 178, clientType = "android_phone"),
            release.copy(versionCode = 179, packageName = "com.chee.videos"),
        )
        assertEquals(TvUpdateResult.Current, selectTvUpdate(releases, 177, ba102))
        assertEquals(TvUpdateResult.Current, selectTvUpdate(releases, 182, ba102))
        assertEquals(TvUpdateResult.Empty, selectTvUpdate(emptyList(), 176, ba102))
    }

    @Test
    fun incompleteOrInvalidPackagesDoNotTriggerAnUpdate() {
        val incomplete = listOf(
            release.copy(abiItems = listOf(arm64)),
            release.copy(abiItems = listOf(arm32.copy(fileSize = 0))),
            release.copy(abiItems = listOf(TvReleaseApk("armeabi", 123))),
            release.copy(id = 0),
        )
        assertTrue(selectTvUpdate(incomplete, 174, ba102) is TvUpdateResult.Incompatible)
    }
}
