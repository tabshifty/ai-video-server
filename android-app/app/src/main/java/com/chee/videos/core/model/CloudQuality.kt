package com.chee.videos.core.model

import com.google.gson.annotations.SerializedName

data class CloudQuality(
    @SerializedName("id") val id: String,
    @SerializedName("label") val label: String,
)

private val qualityId = Regex("[a-f0-9]{16}")

internal fun cloudQualityUrl(defaultUrl: String?, id: String): String? {
    if (defaultUrl == null || !defaultUrl.endsWith("/cloud/index.m3u8")) return defaultUrl
    return when {
        id == "original" -> defaultUrl.substringBeforeLast('/') + "/original"
        qualityId.matches(id) -> "$defaultUrl?quality=$id"
        else -> defaultUrl
    }
}

internal fun cloudQualityFallback(id: String): String? = if (id.isEmpty()) null else ""
