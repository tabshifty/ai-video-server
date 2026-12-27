package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvAppRelease
import com.chee.videos.core.model.TvReleaseApk
import com.chee.videos.tv.BuildConfig

internal sealed interface TvUpdateResult {
    data object Empty : TvUpdateResult
    data object Current : TvUpdateResult
    data object Incompatible : TvUpdateResult
    data class Available(val release: TvAppRelease, val apk: TvReleaseApk) : TvUpdateResult
}

internal fun selectTvUpdate(
    items: List<TvAppRelease>,
    currentVersion: Int,
    supportedAbis: List<String>,
): TvUpdateResult {
    val releases = items.filter {
        it.clientType == "android_tv" && it.packageName == BuildConfig.APPLICATION_ID &&
            it.id > 0 && it.versionCode > 0 && !it.versionName.isNullOrBlank()
    }
    if (releases.isEmpty()) return TvUpdateResult.Empty
    val newer = releases.filter { it.versionCode > currentVersion }.sortedByDescending { it.versionCode }
    if (newer.isEmpty()) return TvUpdateResult.Current

    // 家庭页的推荐版可能只发布了一个 ABI。先选最高可用版本，再按设备顺序选包。
    val abis = supportedAbis.filter { it == "arm64-v8a" || it == "armeabi-v7a" }
    for (release in newer) {
        for (abi in abis) {
            val apk = release.abiItems.orEmpty().firstOrNull { it.abi == abi && it.fileSize > 0 }
            if (apk != null) return TvUpdateResult.Available(release, apk)
        }
    }
    return TvUpdateResult.Incompatible
}
