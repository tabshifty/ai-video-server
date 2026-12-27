package com.chee.videos.feature.tv

import com.chee.videos.core.util.MovieMemberPrefix
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

const val TvLongFormVideoIdArg = "videoId"
const val TvLongFormVideoTypeArg = "videoType"
const val TvLongFormStartFromBeginningArg = "startFromBeginning"
internal const val TvQuickPlayArg = "quickPlay"
internal const val AvDirectoryKind = "av-collections"
internal const val AvMemberPrefix = "av-members-"
const val TvCatalogWallKindArg = "kind"
const val TvCatalogWallTitleArg = "title"
const val TvShortFeedRoute = "tv/shorts"
const val TvDramaIdArg = "dramaId"
const val TvDramaEpisodeArg = "episode"
const val TvDramaPlayerRoutePattern = "tv/drama/{$TvDramaIdArg}?$TvDramaEpisodeArg={$TvDramaEpisodeArg}"

fun buildTvDramaPlayerRoute(dramaId: String, videoId: String? = null): String =
    "tv/drama/${encodeTvRouteSegment(dramaId)}" +
        if (videoId.isNullOrBlank()) "" else "?$TvDramaEpisodeArg=${encodeTvRouteSegment(videoId)}"

const val TvLongFormDetailRoutePattern = "tv/detail/{$TvLongFormVideoIdArg}?$TvLongFormVideoTypeArg={$TvLongFormVideoTypeArg}"
const val TvLongFormPlayerRoutePattern = "tv/long-form-player/{$TvLongFormVideoIdArg}?$TvLongFormVideoTypeArg={$TvLongFormVideoTypeArg}&$TvLongFormStartFromBeginningArg={$TvLongFormStartFromBeginningArg}&$TvQuickPlayArg={$TvQuickPlayArg}"
const val TvCatalogWallRoutePattern = "tv/wall/{$TvCatalogWallKindArg}?$TvCatalogWallTitleArg={$TvCatalogWallTitleArg}"

fun buildTvLongFormDetailRoute(videoId: String, videoType: String): String {
    return "tv/detail/${encodeTvRouteSegment(videoId)}?$TvLongFormVideoTypeArg=${normalizeTvLongFormVideoType(videoType)}"
}

fun buildTvLongFormPlayerRoute(
    videoId: String,
    videoType: String,
    startFromBeginning: Boolean = false,
    quickPlay: Boolean = false,
): String {
    return "tv/long-form-player/${encodeTvRouteSegment(videoId)}" +
        "?$TvLongFormVideoTypeArg=${normalizeTvLongFormVideoType(videoType)}" +
        "&$TvLongFormStartFromBeginningArg=$startFromBeginning" +
        if (quickPlay && !startFromBeginning) "&$TvQuickPlayArg=true" else ""
}

fun buildTvCatalogWallRoute(kind: String, title: String = ""): String {
    val encodedTitle = title.trim().takeIf { it.isNotBlank() }
        ?.let { encodeTvRouteSegment(it) }
        .orEmpty()
    return "tv/wall/${encodeTvRouteSegment(kind)}?$TvCatalogWallTitleArg=$encodedTitle"
}

internal fun TvCatalogWallItemUiModel.posterWallRoute(): String =
    if (type == "movie_collection") buildTvCatalogWallRoute(MovieMemberPrefix + id, title)
    else buildTvLongFormDetailRoute(id, type)

internal fun decodeTvRouteArg(value: String?): String {
    val raw = value.orEmpty().trim()
    if (raw.isBlank()) {
        return ""
    }
    return URLDecoder.decode(raw, StandardCharsets.UTF_8.toString()).trim()
}

internal fun encodeTvRouteSegment(value: String): String {
    return URLEncoder.encode(value.trim(), StandardCharsets.UTF_8.toString())
        .replace("+", "%20")
}

internal fun buildTvCatalogItemRoute(id: String, type: String): String =
    if (normalizeTvLongFormVideoType(type) == "av") buildTvLongFormPlayerRoute(id, "av")
    else buildTvLongFormDetailRoute(id, type)

internal const val TvSeriesIdArg = "seriesId"
internal const val TvSeriesDetailRoute = "tv/series/{$TvSeriesIdArg}"
internal const val TvPlayerRoutePattern = "tv/series/{$TvSeriesIdArg}/play/{$TvLongFormVideoIdArg}/{$TvLongFormStartFromBeginningArg}?$TvQuickPlayArg={$TvQuickPlayArg}"

internal fun buildTvSeriesDetailRoute(id: String) = "tv/series/${encodeTvRouteSegment(id)}"
internal fun buildTvSeriesPlayerRoute(series: String, video: String, restart: Boolean, quickPlay: Boolean = false) =
    "${buildTvSeriesDetailRoute(series)}/play/${encodeTvRouteSegment(video)}/$restart" +
        if (quickPlay && !restart) "?$TvQuickPlayArg=true" else ""
