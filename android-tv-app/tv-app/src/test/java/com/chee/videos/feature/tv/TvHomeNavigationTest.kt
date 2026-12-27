package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvHomePayload
import java.nio.file.Path
import kotlin.io.path.exists
import kotlin.io.path.readText
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class TvHomeNavigationTest {
    @get:Rule
    val mainDispatcherRule = MainDispatcherRule()

    @Test
    fun movieExitWaitsForEarlierWritesBeforeRefreshingResumeCards() = runTest {
        val release = CompletableDeferred<Unit>()
        val events = mutableListOf<String>()
        val repository = object : TvRepository by FakeTvRepository() {
            override suspend fun reportHistory(videoId: String, watchSeconds: Int, completed: Boolean) {
                if (watchSeconds == 120) release.await()
                events.add("$videoId/$watchSeconds/$completed")
            }

            override suspend fun fetchHomeHistory(): List<com.chee.videos.core.model.HistoryItemDto> {
                events.add("读取")
                return emptyList()
            }
        }
        val catalog = TvCatalogViewModel(repository)
        catalog.reportMovieProgress("m", TvWatchProgress(120, 10_140))
        catalog.reportMovieProgress("m", TvWatchProgress(9_940, 10_140))
        val cards = async { catalog.resumeMovies() }
        runCurrent()
        assertTrue(events.isEmpty())
        release.complete(Unit)
        cards.await()
        assertEquals(listOf("m/120/false", "m/9940/true", "读取"), events)
    }

    @Test
    fun menuDefaultsToHomeWithFixedOrderAndAvLabel() {
        assertEquals(
            listOf("首页", "电影", "电视剧", "短剧", "短视频", "18+", "合集", "搜索", "设置"),
            TvHomeMenuItem.defaults().map { it.label },
        )
        assertEquals("首页", TvHomeMenuItem.defaultSelected().label)
        assertEquals("movie", TvHomeMenuItem.defaultSelected().homeKind)
        assertFalse(TvHomeMenuItem.Movie.isContentKind)
        assertEquals("av", TvHomeMenuItem.Adult.homeKind)
        assertFalse(TvHomeMenuItem.Shorts.isContentKind)
    }

    @Test
    fun selectingTypeMenuRequestsMatchingKindAndMapsAdultToAv() = runTest {
        val repository = FakeTvRepository(
            homePayloads = mapOf(
                "movie" to TvHomePayload(kind = "movie"),
                "av" to TvHomePayload(kind = "av"),
            ),
        )
        val viewModel = TvCatalogViewModel(repository = repository)

        viewModel.awaitIdle()
        viewModel.selectMenu(TvHomeMenuItem.defaultSelected())
        viewModel.awaitIdle()
        viewModel.selectMenu(TvHomeMenuItem.Adult)
        viewModel.awaitIdle()

        assertEquals(listOf("movie", "av"), repository.homeRequests.map { it.kind })
        assertEquals(TvHomeMenuItem.Adult, viewModel.uiState.value.selectedMenu)
        assertEquals("18+", viewModel.uiState.value.selectedMenu.label)
    }

    @Test
    fun searchMenuDoesNotRequestTypedHomeAgainAndUsesSearchPayload() = runTest {
        val repository = FakeTvRepository(homePayload = TvHomePayload())
        val viewModel = TvCatalogViewModel(repository = repository)

        viewModel.awaitIdle()
        viewModel.selectMenu(TvHomeMenuItem.Search)
        viewModel.updateQuery("午夜")
        advanceTimeBy(300)
        runCurrent()
        advanceUntilIdle()

        assertEquals(listOf("movie"), repository.homeRequests.map { it.kind })
        assertEquals(listOf("午夜"), repository.searchRequests.map { it.query })
        assertEquals(TvHomeMenuItem.Search, viewModel.uiState.value.selectedMenu)
    }

    @Test
    fun typedHomeSectionsFollowFeaturedRecentWatchingRecentUpdatesAllAndSkipEmptySections() {
        val sections = buildTvTypedHomeSections(
            kind = "movie",
            featured = TvHomeShelfItemUiModel(id = "movie-1", type = "movie", title = "午夜列车", description = "悬疑长片"),
            recentWatching = listOf(
                TvHomeShelfItemUiModel(id = "movie-2", type = "movie", title = "旧片续看", description = "继续播放"),
            ),
            recentUpdates = emptyList(),
        )

        assertEquals(listOf("巨幅推荐", "最近播放", "全部电影"), sections.map { it.title })
        assertEquals("featured", sections[0].role)
        assertEquals("recent_watching", sections[1].role)
        assertEquals("all", sections[2].role)
    }

    @Test
    fun adultSearchResultsRequireExplicitSelection() {
        val state = TvCatalogUiState(searchResults = listOf(
            TvSearchResultUiModel("regular", "movie", "电影", ""),
            TvSearchResultUiModel("private", "av", "成人片库", ""),
            TvSearchResultUiModel("unknown", "unknown", "未知类型", ""),
        ))
        assertEquals(listOf("regular"), state.visibleSearchResults(false).map { it.id })
        assertEquals(listOf("regular", "private"), state.visibleSearchResults(true).map { it.id })
    }

    @Test
    fun settingsPanelUsesExistingAccountActions() {
        assertEquals(
            listOf("重新配对", "退出登录", "切换服务器", "检查更新"),
            TvHomeSettingsPanelAction.defaults().map { it.label },
        )
        assertEquals(TvHomeMenuItem.Settings, TvHomeSettingsPanelAction.menuItem)
    }

    @Test
    fun playbackSettingsExposeSeekStepPresets() {
        assertEquals(listOf(5, 10, 15, 20, 30), TvPlaybackSeekStepSetting.allowedSeconds)
        assertEquals(10, TvPlaybackSeekStepSetting.defaultSeconds)
        assertEquals("10秒", TvPlaybackSeekStepSetting.labelFor(10))
        assertEquals(10, TvPlaybackSeekStepSetting.normalize(7))
        assertEquals(20, TvPlaybackSeekStepSetting.normalize(20))
    }

    @Test
    fun focusPolicyMovesPredictablyBetweenTopBarAndContent() {
        assertEquals(
            TvHomeFocusArea.Content,
            resolveTvHomeFocusMove(TvHomeFocusArea.Menu, TvHomeFocusDirection.Down),
        )
        assertEquals(
            TvHomeFocusArea.Menu,
            resolveTvHomeFocusMove(TvHomeFocusArea.Content, TvHomeFocusDirection.Up),
        )
        assertEquals(
            TvHomeFocusArea.Menu,
            resolveTvHomeFocusMove(TvHomeFocusArea.Menu, TvHomeFocusDirection.Left),
        )
        assertFalse(shouldShowTvHomeTopBar("tv/player/7/1/1"))
        assertFalse(shouldShowTvHomeTopBar("tv/detail/movie-1?type=movie"))
        assertTrue(shouldShowTvHomeTopBar("tv-home"))
        assertTrue(shouldShowTvHomeTopBar(TvCatalogWallRoutePattern))
        assertTrue(shouldShowTvHomeTopBar(buildTvCatalogWallRoute(AvDirectoryKind, "合集")))
    }

    @Test
    fun topBarButtonsUseSingleFocusableTargetSoConfirmWorksOnce() {
        val screenPath = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt")

        assertTrue("TV 首页必须存在", screenPath.exists())

        val source = screenPath.readText()
        val topBarSource = source.substringAfter("internal fun TvHomeTopBar(")
            .substringBefore("@Composable\nprivate fun TvHomeTopBarButton(")
        val buttonSource = source.substringAfter("private fun TvHomeTopBarButton(")
            .substringBefore("@Composable\ninternal fun TvHomeSettingsPanel(")

        assertTrue(
            "短视频菜单点击前也必须先通知 ViewModel 离开目录状态域，并在其后再导航到独立短视频页",
            topBarSource.contains("if (item == TvHomeMenuItem.Shorts)") &&
                topBarSource.contains("onOpenShorts()") &&
                topBarSource.indexOf("if (item == TvHomeMenuItem.Shorts)") <
                topBarSource.indexOf("onOpenShorts()"),
        )
        assertFalse(
            "TV 首页顶栏按钮聚焦改用静态高亮，不再用 tvFocusableScaleOnly 表达聚焦（见 CONTEXT.md「TV 顶栏聚焦高亮」）",
            buttonSource.contains(".tvFocusableScaleOnly("),
        )
        assertTrue(
            "TV 首页顶栏按钮必须用单一 clickable 提供唯一焦点目标，且不与 tvFocusableScaleOnly 叠加，否则遥控确认键会先落到重复焦点层，表现为必须按两次才触发",
            buttonSource.contains(".clickable(onClick = onClick)") && !buttonSource.contains(".focusable()"),
        )

        val settingsSource = source.substringAfter("@Composable\ninternal fun TvHomeSettingsPanel(")
        assertTrue(settingsSource.contains("播放设置"))
        assertTrue(settingsSource.contains("快进/快退步长"))
    }

    @Test
    fun homeShelvesDoNotShowSubtitleCopyUnderTheTitle() {
        val screenPath = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt")

        assertTrue("TV 首页必须存在", screenPath.exists())

        val source = screenPath.readText()
        val shelfSource = source.substringAfter("private fun TvHomeShelf(")
            .substringBefore("@Composable\nprivate fun TvPosterMoreCard(")
        val moreCardSource = source.substringAfter("private fun TvPosterMoreCard(")
            .substringBefore("@Composable\nprivate fun TvHomeShelfCard(")

        assertFalse(
            "货架标题下不应再显示副文案，避免把最近更新/最近播放的语义再解释一遍",
            shelfSource.contains("text = subtitle") || shelfSource.contains("subtitle = \"最近更新\""),
        )
        assertFalse(
            "查看更多卡片不应再显示数量副文案，避免标题下出现多余说明",
            moreCardSource.contains("text = subtitle") || moreCardSource.contains("subtitle = \"共 "),
        )
    }
}
