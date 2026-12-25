package com.chee.videos.feature.tv

import com.chee.videos.tv.TvAccountMenuAction

enum class TvHomeMenuItem(
    val label: String,
    val homeKind: String,
) {
    Home("首页", "movie"),
    Movie("电影", ""),
    Series("电视剧", ""),
    Adult("18+", "av"),
    AVCollections("合集", ""),
    Drama("短剧", ""),
    Shorts("短视频", ""),
    Search("搜索", ""),
    Settings("设置", ""),
    ;

    val isContentKind: Boolean
        get() = this == Home || this == Adult

    companion object {
        fun defaults(): List<TvHomeMenuItem> = listOf(Home, Movie, Series, Drama, Shorts, Adult, AVCollections, Search, Settings)
        fun defaultSelected(): TvHomeMenuItem = Home
    }
}

data class TvTypedHomeSectionUiModel(
    val role: String,
    val title: String,
    val items: List<TvHomeShelfItemUiModel>,
)

enum class TvHomeFocusArea {
    Menu,
    Content,
}

enum class TvHomeFocusDirection {
    Left,
    Right,
    Up,
    Down,
}

data class TvHomeFocusMove(
    val from: TvHomeFocusArea,
    val direction: TvHomeFocusDirection,
)

fun resolveTvHomeFocusMove(area: TvHomeFocusArea, direction: TvHomeFocusDirection): TvHomeFocusArea {
    return when {
        area == TvHomeFocusArea.Menu && direction == TvHomeFocusDirection.Down -> TvHomeFocusArea.Content
        area == TvHomeFocusArea.Content && direction == TvHomeFocusDirection.Up -> TvHomeFocusArea.Menu
        else -> area
    }
}

object TvHomeSettingsPanelAction {
    val menuItem: TvHomeMenuItem = TvHomeMenuItem.Settings

    fun defaults(): List<TvAccountMenuAction> = TvAccountMenuAction.defaults()
}

object TvPlaybackSeekStepSetting {
    val allowedSeconds: List<Int> = listOf(5, 10, 15, 20, 30)
    const val defaultSeconds: Int = 10

    fun normalize(seconds: Int): Int =
        if (seconds in allowedSeconds) seconds else defaultSeconds

    fun labelFor(seconds: Int): String = "${normalize(seconds)}秒"
}

fun shouldShowTvHomeTopBar(route: String?): Boolean =
    route == "tv-home" || route == TvCatalogWallRoutePattern || route?.startsWith("tv/wall/") == true

fun buildTvTypedHomeSections(
    kind: String,
    featured: TvHomeShelfItemUiModel?,
    recentWatching: List<TvHomeShelfItemUiModel>,
    recentUpdates: List<TvHomeShelfItemUiModel>,
): List<TvTypedHomeSectionUiModel> {
    val normalizedKind = normalizeTvHomeKind(kind)
    return buildList {
        if (featured != null) {
            add(TvTypedHomeSectionUiModel(role = "featured", title = "巨幅推荐", items = listOf(featured)))
        }
        if (recentWatching.isNotEmpty()) {
            add(TvTypedHomeSectionUiModel(role = "recent_watching", title = "最近播放", items = recentWatching))
        }
        if (recentUpdates.isNotEmpty()) {
            add(TvTypedHomeSectionUiModel(role = "recent_updates", title = "最近更新", items = recentUpdates))
        }
        add(
            TvTypedHomeSectionUiModel(
                role = "all",
                title = when (normalizedKind) {
                    "av" -> "全部18+"
                    else -> "全部电影"
                },
                items = emptyList(),
            ),
        )
    }
}

fun normalizeTvHomeKind(kind: String): String {
    return when (kind.trim().lowercase()) {
        "av" -> "av"
        else -> "movie"
    }
}
