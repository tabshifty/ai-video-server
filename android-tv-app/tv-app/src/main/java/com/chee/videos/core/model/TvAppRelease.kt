package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

internal data class TvAppReleases(val items: List<TvAppRelease>?)

internal data class TvAppRelease(
    val id: Long,
    @SerializedName("client_type") val clientType: String,
    @SerializedName("package_name") val packageName: String,
    @SerializedName("version_code") val versionCode: Long,
    @SerializedName("version_name") val versionName: String,
    @SerializedName("release_notes") val releaseNotes: String? = null,
    @SerializedName("abi_items") val abiItems: List<TvReleaseApk> = emptyList(),
)

internal data class TvReleaseApk(
    val abi: String,
    @SerializedName("file_size") val fileSize: Long,
)
