package com.chee.videos.core.util

import okhttp3.HttpUrl.Companion.toHttpUrl

internal const val MovieDirectoryKind = "movie-collections"
internal const val MovieMemberPrefix = "movie-members-"

object UrlBuilder {
    fun normalizeBaseUrl(raw: String): String {
        var value = raw.trim()
        if (value.isBlank()) {
            return ""
        }
        if (!value.startsWith("http://") && !value.startsWith("https://")) {
            value = "http://$value"
        }
        return value.trimEnd('/')
    }

    fun health(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/healthz"

    fun login(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/auth/login"

    fun refresh(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/auth/refresh"

    fun recommend(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/recommend"

    fun randomShort(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/short/random"

    fun shortDiscover(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/short/discover"

    fun tvHome(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/tv/home"

    fun tvAppReleases(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/tv-app/releases"

    fun tvAppDownloadPage(baseUrl: String): String = normalizeBaseUrl(baseUrl).toHttpUrl().newBuilder()
        .username("").password("").query(null).fragment(null)
        .addPathSegments("downloads/android-tv").build().toString()

    fun tvSearch(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/tv/search"

    fun tvCatalogWall(baseUrl: String, kind: String = "movie"): String {
        val root = "${normalizeBaseUrl(baseUrl)}/api/v1/tv"
        if (kind == MovieDirectoryKind) return "$root/movie-collections"
        if (kind.startsWith(MovieMemberPrefix)) {
            val id = kind.removePrefix(MovieMemberPrefix)
            require(runCatching { java.util.UUID.fromString(id).toString() }.getOrNull() == id) { "电影合集编号无效" }
            return "$root/movie-collections/$id/videos"
        }
        return "$root/catalog"
    }

    fun tvAvCollections(baseUrl: String, collectionId: String? = null): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/tv/av-collections" + (collectionId?.let { "/$it/videos" } ?: "")

    fun tvAuthSessions(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/tv-auth/sessions"

    fun tvAuthSession(baseUrl: String, sessionId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/tv-auth/sessions/$sessionId"

    fun tvAuthApprove(baseUrl: String, sessionId: String): String =
        "${tvAuthSession(baseUrl, sessionId)}/approve"

    fun tvAuthDeny(baseUrl: String, sessionId: String): String =
        "${tvAuthSession(baseUrl, sessionId)}/deny"

    fun tvRemoteSessions(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/tv-remote/sessions"

    fun tvRemoteSession(baseUrl: String, sessionId: String): String =
        "${tvRemoteSessions(baseUrl)}/$sessionId"

    fun tvRemoteCurrentSessionForDevice(baseUrl: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/tv-remote/devices/current/session"

    fun tvRemotePrevious(baseUrl: String, sessionId: String): String =
        "${tvRemoteSession(baseUrl, sessionId)}/previous"

    fun tvRemoteNext(baseUrl: String, sessionId: String): String =
        "${tvRemoteSession(baseUrl, sessionId)}/next"

    fun tvRemoteAutoNext(baseUrl: String, sessionId: String): String =
        "${tvRemoteSession(baseUrl, sessionId)}/auto-next"

    fun tvRemoteEnd(baseUrl: String, sessionId: String): String =
        "${tvRemoteSession(baseUrl, sessionId)}/end"

    fun imageCollections(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/image-collections"

    fun imageCollectionDetail(baseUrl: String, collectionId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/image-collections/$collectionId"

    fun appImageView(baseUrl: String, imageId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/images/$imageId/view"

    fun search(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/search"

    fun detail(baseUrl: String, videoId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId"

    fun source(baseUrl: String, videoId: String, profile: String? = null): String {
        val base = "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId/source"
        val normalizedProfile = profile?.trim().orEmpty()
        return if (normalizedProfile.isBlank()) base else "$base?profile=$normalizedProfile"
    }

    fun thumbnail(baseUrl: String, videoId: String, variant: String? = null): String {
        val base = "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId/thumbnail"
        val normalizedVariant = variant?.trim().orEmpty()
        return if (normalizedVariant.isBlank()) base else "$base?variant=$normalizedVariant"
    }

    fun toggleLike(baseUrl: String, videoId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId/like"

    fun toggleFavorite(baseUrl: String, videoId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId/favorite"

    fun toggleDislike(baseUrl: String, videoId: String): String =
        "${normalizeBaseUrl(baseUrl)}/api/v1/videos/$videoId/dislike"

    fun history(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/history"

    fun historyContinue(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/history/continue"

    fun likedVideos(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/user/liked-videos"

    fun favoritedVideos(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/user/favorited-videos"

    fun userProfile(baseUrl: String): String = "${normalizeBaseUrl(baseUrl)}/api/v1/user/profile"
}
