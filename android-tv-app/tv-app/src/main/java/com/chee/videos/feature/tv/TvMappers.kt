package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvContinueWatchingDto
import com.chee.videos.core.model.TvHomeVideoDto
import com.chee.videos.core.model.TvSearchResultDto

@Suppress("UNCHECKED_CAST")
internal fun <T> coerceListOrEmpty(value: Any?): List<T> = value as? List<T> ?: emptyList()

internal fun tvContinueWatchingToUiModel(dto: TvContinueWatchingDto): TvContinueWatchingUiModel =
    TvContinueWatchingUiModel(
        type = normalizeTvVideoType(dto.type, fallback = "movie"),
        title = dto.title,
        videoId = dto.videoId,
        posterUrl = dto.posterUrl,
        backdropUrl = dto.backdropUrl,
        watchSeconds = dto.watchSeconds,
        durationSeconds = dto.durationSeconds,
        progressPercent = dto.progressPercent,
    )

internal fun tvHomeVideoToUiModel(dto: TvHomeVideoDto): TvHomeShelfItemUiModel =
    TvHomeShelfItemUiModel(
        id = dto.id,
        type = normalizeTvVideoType(dto.type, fallback = "movie"),
        title = dto.title,
        description = dto.overview.orEmpty().ifBlank { "暂无简介" },
        posterUrl = dto.posterUrl,
        backdropUrl = dto.backdropUrl,
        videoId = dto.videoId,
        progressPercent = dto.progressPercent,
    )

internal fun tvSearchResultToUiModel(dto: TvSearchResultDto): TvSearchResultUiModel =
    TvSearchResultUiModel(
        id = dto.id,
        type = normalizeTvVideoType(dto.type, fallback = "movie"),
        title = dto.title,
        description = dto.overview.orEmpty().ifBlank { "暂无简介" },
        posterUrl = dto.posterUrl,
        backdropUrl = dto.backdropUrl,
    )

private fun normalizeTvVideoType(raw: String?, fallback: String): String {
    return when (raw?.trim()?.lowercase()) {
        "movie", "av" -> raw.trim().lowercase()
        else -> fallback
    }
}
