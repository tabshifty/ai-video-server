package com.chee.videos.feature.tv

data class TvCatalogWallItemUiModel(
    val id: String,
    val type: String,
    val title: String,
    val description: String,
    val posterUrl: String? = null,
    val backdropUrl: String? = null,
    val videoId: String? = null,
    val progressPercent: Int = 0,
    val videoCount: Int = 0,
)

data class TvHomeShelfItemUiModel(
    val id: String,
    val type: String,
    val title: String,
    val description: String,
    val posterUrl: String? = null,
    val backdropUrl: String? = null,
    val videoId: String? = null,
    val progressPercent: Int = 0,
    val remainingSeconds: Int = 0,
    val metaLine: String = "",
    val rating: String? = null,
    val originalTitle: String? = null,
    val inWatchlist: Boolean? = null,
    val episodeLabel: String? = null,
    val startFromBeginning: Boolean = false,
    val nearMovieEnd: Boolean = false,
) {
    val playbackId get() = videoId?.trim()?.ifEmpty { null } ?: id.trim()
    val progressLabel get() = if (remainingSeconds > 0) {
        "剩余 ${(remainingSeconds + 59L) / 60} 分钟"
    } else {
        "已观看 ${progressPercent.coerceIn(0, 100)}%"
    }
}

data class TvSearchResultUiModel(
    val id: String,
    val type: String,
    val title: String,
    val description: String,
    val posterUrl: String? = null,
    val backdropUrl: String? = null,
)

data class TvContinueWatchingUiModel(
    val type: String,
    val title: String,
    val videoId: String? = null,
    val posterUrl: String? = null,
    val backdropUrl: String? = null,
    val watchSeconds: Int = 0,
    val progressPercent: Int,
    val durationSeconds: Int = 0,
)

data class TvCatalogWallUiState(
    val loading: Boolean = true,
    val loadingMore: Boolean = false,
    val refreshing: Boolean = false,
    val kind: String = "",
    val title: String = "",
    val subtitle: String = "",
    val page: Int = 0,
    val totalCount: Int = 0,
    val items: List<TvCatalogWallItemUiModel> = emptyList(),
    val sortBy: String = "added",
    val sortOrder: String = "desc",
    val errorMessage: String? = null,
)
