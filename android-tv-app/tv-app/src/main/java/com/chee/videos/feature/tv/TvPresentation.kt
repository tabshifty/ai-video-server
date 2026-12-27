package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.HistoryItemDto
import com.chee.videos.core.model.VideoDetailDto
import com.chee.videos.core.model.TvCatalogWallItemDto
import com.chee.videos.core.model.resolveAvPoster
import com.chee.videos.core.model.resolveAvPosterUrl
import com.chee.videos.core.util.MovieDirectoryKind
import com.chee.videos.core.util.MovieMemberPrefix
import com.chee.videos.core.util.UrlBuilder
import java.util.Locale

internal data class TvLongFormDetailHeroUiModel(
    val eyebrow: String,
    val title: String,
    val metaLine: String,
    val summary: String,
    val posterUrl: String? = null,
    val backdropUrl: String? = null,
    val usesPosterAsBackdropFallback: Boolean = false,
    val actors: List<TvLongFormDetailActorUiModel> = emptyList(),
    val primaryActionLabel: String,
    val secondaryActionLabel: String,
)

internal data class TvLongFormDetailActorUiModel(
    val name: String,
    val avatarUrl: String?,
    val hasAvatar: Boolean,
)

internal data class TvCatalogWallSpec(
    val kind: String,
    val title: String,
    val subtitle: String,
) {
    val showMovieCollections get() = kind == "movie"
    val movieDirectory get() = kind == MovieDirectoryKind
    val movieMembers get() = kind.startsWith(MovieMemberPrefix)
}

internal fun TvCatalogUiState.visibleSearchResults(includeAdult: Boolean) =
    searchResults.filter { it.type == "movie" || (includeAdult && it.type == "av") }

internal fun TvCatalogUiState.updatedMovies() = recentUpdates.ifEmpty { movies }
    .filter { it.type == "movie" && it.playbackId.isNotBlank() }
    .distinctBy { it.playbackId }

internal fun TvCatalogUiState.recommendations(updates: List<TvHomeShelfItemUiModel> = updatedMovies()) =
    (listOfNotNull(featured) + updates)
        .filter { it.type == "movie" && it.playbackId.isNotBlank() }
        .distinctBy { it.playbackId }
        .take(5)

// 兼容只提供 continue_watching 的旧服务端。片名不能用作播放标识。
internal fun TvCatalogUiState.resumeFallback(): List<TvHomeShelfItemUiModel> {
    val record = continueWatching?.takeIf { it.type == "movie" && !it.videoId.isNullOrBlank() }
    val progress = record?.let { TvWatchProgress(it.watchSeconds, it.durationSeconds) }
    val legacy = record?.let {
        TvHomeShelfItemUiModel(
            id = it.videoId.orEmpty(), type = it.type, title = it.title, description = "",
            posterUrl = it.posterUrl, backdropUrl = it.backdropUrl, progressPercent = it.progressPercent,
            remainingSeconds = (it.durationSeconds - it.watchSeconds).coerceAtLeast(0),
            nearMovieEnd = progress?.offerContinueAtEnd == true,
        )
    }
    return (recentWatching + listOfNotNull(legacy))
        .filter { it.type == "movie" && it.playbackId.isNotBlank() && it.progressPercent < 100 }
        .filterNot {
            it.playbackId == legacy?.playbackId && progress != null &&
                progress.durationSeconds > 0 && !progress.showOnResumeShelf
        }
        .distinctBy { it.playbackId }
        .map {
            if (it.playbackId == legacy?.playbackId) {
                it.copy(remainingSeconds = legacy.remainingSeconds, nearMovieEnd = legacy.nearMovieEnd)
            } else it
        }
}

internal fun movieResumeCards(history: List<HistoryItemDto>): List<TvHomeShelfItemUiModel> =
    history.asSequence()
        .filter { it.type == "movie" && it.videoId.isNotBlank() }
        .mapNotNull {
            val progress = TvWatchProgress(it.watchSeconds, it.duration)
            if (!progress.showOnResumeShelf) return@mapNotNull null
            TvHomeShelfItemUiModel(
                id = it.videoId, type = it.type, title = it.title, description = "",
                posterUrl = it.thumbnailPath,
                progressPercent = progress.percent,
                remainingSeconds = it.duration - it.watchSeconds,
                nearMovieEnd = progress.offerContinueAtEnd,
            )
        }.distinctBy { it.playbackId }.toList()

// 两种接口的时间口径不同。各自保持最近观看顺序，交替展示，跳转仍使用原来的剧集和视频标识。
internal fun mergeTvResumeCards(movies: List<TvHomeShelfItemUiModel>, shows: List<TvSeries>): List<TvHomeShelfItemUiModel> {
    val films = movies.filter { it.type == "movie" && it.playbackId.isNotEmpty() }
    val episodes = shows.filter { it.id.isNotBlank() && !it.resumeVideo.isNullOrBlank() }
        .sortedByDescending { it.watchedOrder }.distinctBy { it.id }.map { series ->
            val episode = series.episodes.firstOrNull { it.videoId == series.resumeVideo }
            TvHomeShelfItemUiModel(
                id = series.id, videoId = series.resumeVideo, type = "series", title = series.title, description = "",
                posterUrl = series.poster, backdropUrl = series.backdrop, progressPercent = episode?.watchProgress?.percent ?: 0,
                episodeLabel = "第 ${series.resumeSeason} 季 · 第 ${series.resumeNumber} 集",
                startFromBeginning = series.resumeSeconds == 0,
            )
        }
    return buildList {
        repeat(maxOf(films.size, episodes.size)) { i ->
            films.getOrNull(i)?.let(::add)
            episodes.getOrNull(i)?.let(::add)
        }
    }.distinctBy { it.playbackId }
}

internal fun TvHomeShelfItemUiModel.withMovieDetail(detail: VideoDetailDto): TvHomeShelfItemUiModel {
    if (detail.id != playbackId) return this
    val tmdb = detail.metadata?.get("tmdb") as? Map<*, *>
    val year = extractTvLongFormYear(detail.metadata)
        ?: anyString(tmdb?.get("release_date"))?.let { YEAR_REGEX.find(it)?.value }
    val genres = (tmdb?.get("genres") as? List<*>)?.mapNotNull { anyString((it as? Map<*, *>)?.get("name")) }
    val score = (tmdb?.get("vote_average") as? Number)?.toDouble()
    return copy(
        backdropUrl = if (hasLocalMovieBackdrop(detail.metadata)) {
            "/api/v1/videos/$playbackId/thumbnail?variant=backdrop"
        } else backdropUrl,
        description = detail.description?.trim()?.takeIf { it.isNotEmpty() } ?: description,
        originalTitle = anyString(tmdb?.get("original_title"))?.takeIf { !it.equals(title, ignoreCase = true) },
        inWatchlist = detail.userState.isFavorited,
        rating = score?.takeIf { it > 0 && it <= 10 }?.let { String.format(Locale.ROOT, "%.1f", it) },
        metaLine = buildList {
            year?.let(::add)
            addAll(genres.orEmpty().ifEmpty { detail.tags.orEmpty() }.filter { it.isNotBlank() }.take(2))
            if (detail.duration > 0) add(formatTvDuration(detail.duration))
        }.joinToString("  ·  "),
    )
}

internal fun buildTvLongFormDetailHero(
    baseUrl: String,
    detail: VideoDetailDto,
    videoType: String = "movie",
): TvLongFormDetailHeroUiModel {
    val posterUrl = resolveTvResourceUrl(baseUrl, detail.thumbnailPath)
    val normalizedVideoType = normalizeTvLongFormVideoType(videoType)
    val preferredBackdrop = if (normalizedVideoType == "av") {
        val avPoster = resolveAvPoster(detail)
        val url = resolveAvPosterUrl(baseUrl, detail)
        TvLongFormBackdropCandidate(
            url = url,
            isPosterFallback = url != null && !avPoster.isScrapedPoster,
        )
    } else {
        TvLongFormBackdropCandidate(url = resolveTvBackdropUrl(baseUrl, detail))
    }
    val preferredBackdropUrl = preferredBackdrop.url
    val backdropUrl = preferredBackdropUrl ?: posterUrl
    return TvLongFormDetailHeroUiModel(
        eyebrow = tvLongFormTypeLabel(normalizedVideoType),
        title = detail.av?.get("title")?.takeIf { it.isNotBlank() } ?: detail.title,
        metaLine = buildTvLongFormMetaLine(detail),
        summary = detail.description.orEmpty().ifBlank { "暂无简介" },
        posterUrl = posterUrl,
        backdropUrl = backdropUrl,
        usesPosterAsBackdropFallback = preferredBackdrop.isPosterFallback ||
            (preferredBackdropUrl.isNullOrBlank() && !posterUrl.isNullOrBlank()),
        actors = buildTvLongFormDetailActors(baseUrl, detail),
        primaryActionLabel = "播放",
        secondaryActionLabel = if (detail.userState.isFavorited) "取消收藏" else "收藏",
    )
}

private data class TvLongFormBackdropCandidate(
    val url: String?,
    val isPosterFallback: Boolean = false,
)

internal fun resolveTvCatalogWallSpec(kind: String, fallbackTitle: String = ""): TvCatalogWallSpec {
    val normalizedKind = kind.trim().lowercase()
    val title = fallbackTitle.trim().takeIf { it.isNotBlank() } ?: when (normalizedKind) {
        "movie" -> "电影"
        MovieDirectoryKind -> "电影合集"
        "av" -> "18+"
        else -> "海报墙"
    }
    val subtitle = when (normalizedKind) {
        "movie" -> "全部电影"
        MovieDirectoryKind -> "选择合集查看电影"
        "av" -> "全部18+"
        else -> "滚动到底部自动加载下一页"
    }
    return TvCatalogWallSpec(
        kind = normalizedKind,
        title = title,
        subtitle = subtitle,
    )
}

internal fun tvCatalogWallItemToUiModel(item: TvCatalogWallItemDto): TvCatalogWallItemUiModel {
    val normalizedType = normalizeTvWallItemType(item.type)
    return TvCatalogWallItemUiModel(
        id = item.id,
        type = normalizedType,
        title = item.title,
        description = item.overview.ifBlank { tvCatalogWallTypeLabel(normalizedType) },
        posterUrl = item.posterUrl,
        backdropUrl = item.backdropUrl,
        videoId = item.videoId,
        progressPercent = item.progressPercent,
        videoCount = item.videoCount,
    )
}

private fun normalizeTvWallItemType(raw: String): String {
    return when (raw.trim().lowercase()) {
        "movie_collection" -> "movie_collection"
        "av" -> "av"
        else -> "movie"
    }
}

private fun tvCatalogWallTypeLabel(type: String): String {
    return when (type) {
        "movie_collection" -> "电影合集"
        "movie" -> "电影"
        "av" -> "18+"
        else -> type.ifBlank { "长视频" }
    }
}

internal fun normalizeTvLongFormVideoType(videoType: String): String {
    return when (videoType.trim().lowercase()) {
        "movie", "av" -> videoType.trim().lowercase()
        else -> "movie"
    }
}

internal fun resolveTvLongFormPlayUrl(
    baseUrl: String,
    detail: VideoDetailDto,
    preferredPlaybackProfile: String,
    overridePlaybackProfile: String? = null,
): String? {
    val playbackProfile = overridePlaybackProfile?.trim().takeUnless { it.isNullOrBlank() } ?: preferredPlaybackProfile
    val raw = detail.playUrl?.trim().orEmpty()
    if (raw.isNotBlank()) {
        val resolved = resolveTvResourceUrl(baseUrl, raw) ?: return null
        return appendTvPlaybackProfileQuery(resolved, playbackProfile)
    }
    val normalizedBase = UrlBuilder.normalizeBaseUrl(baseUrl)
    if (normalizedBase.isBlank()) {
        return null
    }
    return UrlBuilder.source(normalizedBase, detail.id, playbackProfile)
}

internal fun resolveTvResourceUrl(baseUrl: String, rawUrl: String?): String? {
    val path = rawUrl?.trim().orEmpty()
    if (path.isBlank()) {
        return null
    }
    if (path.startsWith("http://") || path.startsWith("https://")) {
        return path
    }
    val normalizedBase = UrlBuilder.normalizeBaseUrl(baseUrl)
    if (normalizedBase.isBlank()) {
        return null
    }
    return if (path.startsWith("/")) "$normalizedBase$path" else "$normalizedBase/$path"
}

private fun resolveTvBackdropUrl(baseUrl: String, detail: VideoDetailDto): String? {
    if (hasLocalMovieBackdrop(detail.metadata)) {
        return UrlBuilder.thumbnail(baseUrl, detail.id, variant = "backdrop")
    }
    val candidates = listOf(
        anyString(detail.metadata?.get("backdrop_url")),
        anyString(detail.metadata?.get("backdrop_path")),
        anyString(detail.metadata?.get("fanart_url")),
        anyString(detail.metadata?.get("fanart_path")),
    )
    return candidates.firstNotNullOfOrNull { resolveTvResourceUrl(baseUrl, it) }
}

private fun hasLocalMovieBackdrop(metadata: Map<String, Any?>?): Boolean {
    if (metadata.isNullOrEmpty()) {
        return false
    }
    val direct = listOf(
        anyString(metadata["backdrop_url"]),
        anyString(metadata["backdrop_path"]),
    )
    if (direct.any(::isLocalMovieBackdropPath)) {
        return true
    }
    val tmdb = metadata["tmdb"] as? Map<*, *> ?: return false
    return listOf(
        anyString(tmdb["backdrop_url"]),
        anyString(tmdb["backdrop_path"]),
    ).any(::isLocalMovieBackdropPath)
}

private fun isLocalMovieBackdropPath(raw: String?): Boolean {
    val value = raw?.trim().orEmpty()
    if (value.isBlank()) {
        return false
    }
    if (value.startsWith("http://") || value.startsWith("https://") || value.startsWith("/api/")) {
        return false
    }
    return value.replace('\\', '/').contains("/videos/") && value.contains("backdrop", ignoreCase = true)
}

private fun buildTvLongFormMetaLine(detail: VideoDetailDto): String {
    val pieces = buildList {
        detail.av?.get("code")?.takeIf { it.isNotBlank() }?.let(::add)
        (detail.av?.get("release_date")?.takeIf { it.isNotBlank() } ?: extractTvLongFormYear(detail.metadata))?.let(::add)
        if (detail.duration > 0) {
            add(formatTvDuration(detail.duration))
        }
        detail.tags.orEmpty().take(2).forEach { tag ->
            if (tag.isNotBlank()) {
                add(tag)
            }
        }
    }
    return pieces.joinToString(" · ")
}

private fun buildTvLongFormDetailActors(
    baseUrl: String,
    detail: VideoDetailDto,
): List<TvLongFormDetailActorUiModel> {
    val apiActors = detail.actors.orEmpty()
        .mapNotNull { actor ->
            val name = actor.name.trim()
            if (name.isBlank()) {
                return@mapNotNull null
            }
            val avatarUrl = resolveTvResourceUrl(baseUrl, actor.avatarUrl)
            TvLongFormDetailActorUiModel(
                name = name,
                avatarUrl = avatarUrl,
                hasAvatar = !avatarUrl.isNullOrBlank(),
            )
        }
        .distinctBy { it.name.lowercase(Locale.ROOT) }
    val actors = apiActors.ifEmpty {
        (detail.av?.get("actors")?.split("、")?.filter { it.isNotBlank() }?.takeIf { it.isNotEmpty() } ?: anyStringList(detail.metadata?.get("actors"))).map { name ->
            TvLongFormDetailActorUiModel(
                name = name,
                avatarUrl = null,
                hasAvatar = false,
            )
        }
    }
    return actors.take(5)
}

private fun extractTvLongFormYear(metadata: Map<String, Any?>?): String? {
    val directYear = metadata?.get("year")
    when (directYear) {
        is Number -> return directYear.toInt().takeIf { it > 0 }?.toString()
        is String -> directYear.trim().takeIf { it.matches(Regex("""\d{4}""")) }?.let { return it }
    }
    return listOf("release_date", "released_at", "published_at", "premiered", "air_date")
        .firstNotNullOfOrNull { key ->
            anyString(metadata?.get(key))?.let { YEAR_REGEX.find(it)?.value }
        }
}

private fun formatTvDuration(totalSeconds: Int): String {
    if (totalSeconds <= 0) {
        return ""
    }
    val hours = totalSeconds / 3600
    val minutes = (totalSeconds % 3600) / 60
    return when {
        hours > 0 && minutes > 0 -> "${hours}小时${minutes}分钟"
        hours > 0 -> "${hours}小时"
        else -> "${minutes.coerceAtLeast(1)}分钟"
    }
}

private fun tvLongFormTypeLabel(videoType: String): String {
    return when (normalizeTvLongFormVideoType(videoType)) {
        "av" -> "18+"
        else -> "电影"
    }
}

private fun anyString(value: Any?): String? {
    return (value as? String)?.trim()?.takeIf { it.isNotBlank() }
}

private fun anyStringList(value: Any?): List<String> {
    return when (value) {
        is List<*> -> value.mapNotNull(::anyString).distinct()
        is String -> value.split(',', '、', '/', '|')
            .map { it.trim() }
            .filter { it.isNotBlank() }
            .distinct()
        else -> emptyList()
    }
}

private fun appendTvPlaybackProfileQuery(rawUrl: String, preferredPlaybackProfile: String): String {
    val normalizedProfile = preferredPlaybackProfile.trim()
    if (normalizedProfile.isBlank() || !rawUrl.contains("/source")) {
        return rawUrl
    }
    val separator = if (rawUrl.contains("?")) "&" else "?"
    return "$rawUrl${separator}profile=$normalizedProfile"
}

private val YEAR_REGEX = Regex("""\b(19|20)\d{2}\b""")
