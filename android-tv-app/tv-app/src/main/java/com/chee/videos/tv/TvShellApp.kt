package com.chee.videos.tv

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.os.SystemClock
import androidx.activity.compose.BackHandler
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionLayout
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.LocalRippleConfiguration
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.chee.videos.core.model.AppRootState
import com.chee.videos.core.model.tvDramaAccountKey
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.AppDarkColors
import com.chee.videos.core.ui.LocalTvAnimatedContentScope
import com.chee.videos.core.ui.LocalTvSharedTransitionScope
import com.chee.videos.core.ui.TvMinimalBringIntoViewSpec
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.TvTypography
import com.chee.videos.core.util.MovieDirectoryKind
import com.chee.videos.core.util.MovieMemberPrefix
import com.chee.videos.core.viewmodel.AppRootViewModel
import com.chee.videos.feature.connection.ConnectionScreen
import com.chee.videos.feature.tv.AvDirectoryKind
import com.chee.videos.feature.tv.AvMemberPrefix
import com.chee.videos.feature.tv.LocalPlaybackErrors
import com.chee.videos.feature.tv.LocalTvScreensaverController
import com.chee.videos.feature.tv.TvCatalogViewModel
import com.chee.videos.feature.tv.TvCatalogWallKindArg
import com.chee.videos.feature.tv.TvCatalogWallRoutePattern
import com.chee.videos.feature.tv.TvCatalogWallTitleArg
import com.chee.videos.feature.tv.TvDramaEpisodeArg
import com.chee.videos.feature.tv.TvDramaIdArg
import com.chee.videos.feature.tv.TvDramaPlayerRoutePattern
import com.chee.videos.feature.tv.TvDramaPlayerScreen
import com.chee.videos.feature.tv.TvHomeMenuItem
import com.chee.videos.feature.tv.TvHomeTopBar
import com.chee.videos.feature.tv.TvLongFormDetailRoutePattern
import com.chee.videos.feature.tv.TvLongFormDetailScreen
import com.chee.videos.feature.tv.TvLongFormPlayerRoutePattern
import com.chee.videos.feature.tv.TvLongFormPlayerScreen
import com.chee.videos.feature.tv.TvLongFormStartFromBeginningArg
import com.chee.videos.feature.tv.TvLongFormVideoIdArg
import com.chee.videos.feature.tv.TvLongFormVideoTypeArg
import com.chee.videos.feature.tv.TvMoviePlayback
import com.chee.videos.feature.tv.TvWatchProgress
import com.chee.videos.feature.tv.TvQuickPlayArg
import com.chee.videos.feature.tv.decodeTvRouteArg
import com.chee.videos.feature.tv.TvPlaybackErrors
import com.chee.videos.feature.tv.TvPlayerRoutePattern
import com.chee.videos.feature.tv.TvRemotePlaybackRoutePattern
import com.chee.videos.feature.tv.TvRemotePlaybackScreen
import com.chee.videos.feature.tv.TvRemotePlaybackSessionIdArg
import com.chee.videos.feature.tv.TvScreensaverHost
import com.chee.videos.feature.tv.TvSeriesDetailRoute
import com.chee.videos.feature.tv.TvSeriesDetailScreen
import com.chee.videos.feature.tv.TvSeriesIdArg
import com.chee.videos.feature.tv.TvSeriesPlayerScreen
import com.chee.videos.feature.tv.TvShortFeedRoute
import com.chee.videos.feature.tv.TvShortFeedScreen
import com.chee.videos.feature.tv.TvUpdateHost
import com.chee.videos.feature.tv.TvUpdateViewModel
import com.chee.videos.feature.tv.buildTvCatalogItemRoute
import com.chee.videos.feature.tv.buildTvCatalogWallRoute
import com.chee.videos.feature.tv.buildTvDramaPlayerRoute
import com.chee.videos.feature.tv.buildTvLongFormDetailRoute
import com.chee.videos.feature.tv.buildTvLongFormPlayerRoute
import com.chee.videos.feature.tv.buildTvRemotePlaybackRoute
import com.chee.videos.feature.tv.buildTvSeriesDetailRoute
import com.chee.videos.feature.tv.buildTvSeriesPlayerRoute
import kotlinx.coroutines.delay

private const val MovieProgressResult = "movieProgress"

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun TvTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = AppDarkColors, typography = TvTypography) {
        // TV 控件自行绘制焦点与按压反馈。关闭 Material 默认状态层，避免圆角卡片外多出灰色矩形。
        CompositionLocalProvider(LocalRippleConfiguration provides null, content = content)
    }
}

@Composable
fun TvShellApp(
    appRootViewModel: AppRootViewModel = hiltViewModel(),
) {
    val appState by appRootViewModel.appState.collectAsStateWithLifecycle()
    val readyState = appState as? AppRootState.Ready

    TvTheme {
        Surface(modifier = Modifier.fillMaxSize(), color = AppChrome.Canvas) {
            TvScreensaverHost(baseUrl = readyState?.baseUrl, accessToken = readyState?.accessToken) {
            when (val state = appState) {
                AppRootState.Loading -> {
                    TvPageLoadingState(message = "正在准备 TV 首页")
                }

                AppRootState.NeedServer -> ConnectionScreen()
                AppRootState.NeedLogin -> TvPairingScreen(
                    onSwitchServer = appRootViewModel::switchToServerSelection,
                )
                is AppRootState.Ready -> TvAuthenticatedNav(
                    baseUrl = state.baseUrl,
                    accessToken = state.accessToken,
                    onLogout = appRootViewModel::logout,
                    onRepair = appRootViewModel::logout,
                    onSwitchServer = appRootViewModel::switchToServerSelection,
                )
            }
            }
        }
    }
}

// 以 960 × 540 为目录设计尺寸。不同电视的系统密度并不总与输出分辨率成比例。
// 只归一化浏览区，播放器和系统字幕仍由设备原生密度控制。
@Composable
private fun TvCatalogViewport(content: @Composable () -> Unit) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val scale = minOf(constraints.maxWidth / 960f, constraints.maxHeight / 540f)
        if (scale > 0f) {
            CompositionLocalProvider(LocalDensity provides Density(scale, LocalDensity.current.fontScale), content = content)
        }
    }
}

internal fun isTvRemotePlaybackRoute(route: String?): Boolean =
    route?.startsWith("tv/remote-shorts/") == true

@OptIn(ExperimentalSharedTransitionApi::class, ExperimentalFoundationApi::class)
@Composable
private fun TvAuthenticatedNav(
    baseUrl: String,
    accessToken: String,
    onLogout: () -> Unit,
    onRepair: () -> Unit,
    onSwitchServer: () -> Unit,
) {
    val navController = rememberNavController()
    val seriesAccount = remember(baseUrl, accessToken) { tvDramaAccountKey(baseUrl, accessToken).orEmpty() }
    val playSeries: (String, String, Boolean) -> Unit = { seriesId, videoId, restart ->
        navController.navigate(buildTvSeriesPlayerRoute(seriesId, videoId, restart))
    }
    val playbackErrors: TvPlaybackErrors = hiltViewModel()
    val updates: TvUpdateViewModel = hiltViewModel()
    val remoteCoordinatorViewModel: TvRemoteCoordinatorViewModel = hiltViewModel()
    val remoteCoordinatorState by remoteCoordinatorViewModel.uiState.collectAsStateWithLifecycle()
    val navBackStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = navBackStackEntry?.destination?.route
    val handleShellBack = shouldHandleTvShellBack(currentRoute)
    val handleRootExitConfirm = shouldHandleTvRootExitConfirm(currentRoute)
    val homeContentFocusRequester = remember { FocusRequester() }
    var homeMenuFocusTarget by remember { mutableStateOf<TvHomeMenuItem?>(null) }
    val activity = LocalContext.current.findActivity()
    val lifecycleOwner = LocalLifecycleOwner.current
    val screensaver = LocalTvScreensaverController.current
    LaunchedEffect(screensaver, baseUrl, accessToken) {
        if (screensaver != null) playbackErrors.observePlayback(baseUrl, accessToken, screensaver.runtime)
    }
    var rootExitPromptAtMillis by remember { mutableStateOf<Long?>(null) }
    var showRootExitPrompt by remember { mutableStateOf(false) }

    fun handleRootBack() {
        val now = SystemClock.uptimeMillis()
        when (resolveTvRootBackAction(rootExitPromptAtMillis, now)) {
            TvRootBackAction.ShowPrompt -> {
                rootExitPromptAtMillis = now
                showRootExitPrompt = true
            }

            TvRootBackAction.Exit -> {
                rootExitPromptAtMillis = null
                showRootExitPrompt = false
                activity?.finish()
            }
        }
    }

    BackHandler(enabled = handleShellBack) {
        navController.popBackStack()
    }

    BackHandler(enabled = handleRootExitConfirm, onBack = ::handleRootBack)

    LaunchedEffect(currentRoute) {
        screensaver?.userActivity()
        rootExitPromptAtMillis = null
        showRootExitPrompt = false
    }

    LaunchedEffect(showRootExitPrompt, rootExitPromptAtMillis) {
        val promptAt = rootExitPromptAtMillis
        if (showRootExitPrompt && promptAt != null) {
            delay(TvRootExitConfirmWindowMillis)
            if (rootExitPromptAtMillis == promptAt) {
                showRootExitPrompt = false
            }
        }
    }

    DisposableEffect(lifecycleOwner, remoteCoordinatorViewModel) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_START -> {
                    remoteCoordinatorViewModel.setPollingEnabled(true)
                    remoteCoordinatorViewModel.refreshNow()
                }

                Lifecycle.Event.ON_STOP -> remoteCoordinatorViewModel.setPollingEnabled(false)
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        if (lifecycleOwner.lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) {
            remoteCoordinatorViewModel.setPollingEnabled(true)
            remoteCoordinatorViewModel.refreshNow()
        }
        onDispose {
            remoteCoordinatorViewModel.setPollingEnabled(false)
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    LaunchedEffect(remoteCoordinatorState.activeSessionId, currentRoute) {
        val activeSessionId = remoteCoordinatorState.activeSessionId ?: return@LaunchedEffect
        val targetRoute = buildTvRemotePlaybackRoute(activeSessionId)
        val currentEntry = navBackStackEntry
        if (currentRoute == targetRoute) {
            return@LaunchedEffect
        }
        screensaver?.userActivity()
        navController.navigate(targetRoute) {
            launchSingleTop = true
            if (isTvRemotePlaybackRoute(currentRoute) && currentEntry != null) {
                popUpTo(currentEntry.destination.id) { inclusive = true }
            }
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(AppChrome.PageGradient),
    ) {
        // 用 TvMinimalBringIntoViewSpec 覆盖 Compose Foundation 1.7 在 leanback 设备上默认启用的
        // PivotBringIntoViewSpec，避免焦点目标已可见时仍把 LazyColumn 拉到 30% pivot 位置；
        // 否则 TV 首页 hero 大海报会在初始焦点落到底部播放按钮时被强制上滑裁切。
        CompositionLocalProvider(LocalBringIntoViewSpec provides TvMinimalBringIntoViewSpec) {
        SharedTransitionLayout(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(
                LocalTvSharedTransitionScope provides this@SharedTransitionLayout,
                LocalPlaybackErrors provides { failure -> playbackErrors.report(baseUrl, accessToken, failure) },
            ) {
                NavHost(
                    navController = navController,
                    startDestination = "tv-home",
                    modifier = Modifier
                        .fillMaxSize()
                        .onPreviewKeyEvent { event ->
                            if (event.type == KeyEventType.KeyDown && event.key != Key.Back) {
                                rootExitPromptAtMillis = null
                                showRootExitPrompt = false
                            }
                            false
                        }
                        .background(AppChrome.PageGradient),
                ) {
                    composable("tv-home") {
                        TvCatalogViewport {
                            com.chee.videos.feature.tv.TvCatalogScreen(
                                baseUrl = baseUrl,
                                seriesAccount = seriesAccount,
                                onSeries = { navController.navigate(buildTvSeriesDetailRoute(it)) },
                                onResumeSeries = playSeries,
                                onPlayDrama = { drama, episode -> navController.navigate(buildTvDramaPlayerRoute(drama, episode)) },
                                onOpenLongForm = { videoId, videoType ->
                                    navController.navigate(buildTvCatalogItemRoute(videoId, videoType))
                                },
                                onPlayLongForm = { videoId, videoType ->
                                    navController.navigate(buildTvLongFormPlayerRoute(videoId, videoType))
                                },
                                onQuickPlayMovie = { id ->
                                    navController.navigate(buildTvLongFormPlayerRoute(id, "movie", quickPlay = true))
                                },
                                onOpenCatalogWall = { kind, title ->
                                    navController.navigate(buildTvCatalogWallRoute(kind, title))
                                },
                                onOpenShorts = {
                                    navController.navigate(TvShortFeedRoute)
                                },
                                homeContentFocusRequester = homeContentFocusRequester,
                                requestedMenuFocusItem = homeMenuFocusTarget,
                                onRequestedMenuFocusConsumed = { homeMenuFocusTarget = null },
                                onRepair = onRepair,
                                onLogout = onLogout,
                                onSwitchServer = onSwitchServer,
                                onCheckUpdate = { updates.manualCheck(baseUrl, accessToken) },
                            )
                        }
                    }
                    composable(
                        route = TvCatalogWallRoutePattern,
                        arguments = listOf(
                            navArgument(TvCatalogWallKindArg) { type = NavType.StringType },
                            navArgument(TvCatalogWallTitleArg) {
                                type = NavType.StringType
                                defaultValue = ""
                            },
                        ),
                    ) {
                        val kind = it.arguments?.getString(TvCatalogWallKindArg).orEmpty()
                        val member = kind.startsWith(AvMemberPrefix)
                        val inMovieCollection = kind == MovieDirectoryKind || kind.startsWith(MovieMemberPrefix)
                        val tab = when {
                            member || kind == AvDirectoryKind -> TvHomeMenuItem.AVCollections
                            kind == "av" -> TvHomeMenuItem.Adult
                            else -> TvHomeMenuItem.Movie
                        }
                        val homeEntry = remember(it) { navController.getBackStackEntry("tv-home") }
                        val homeModel = hiltViewModel<TvCatalogViewModel>(homeEntry)
                        val focus = LocalFocusManager.current
                        val leave = {
                            if (!member && !inMovieCollection) homeMenuFocusTarget = tab
                            navController.popBackStack()
                            Unit
                        }
                        BackHandler(onBack = leave)
                        TvCatalogViewport {
                            Column(Modifier.fillMaxSize().background(AppChrome.Canvas)) {
                                TvHomeTopBar(
                                    selectedMenu = tab,
                                    baseUrl = baseUrl,
                                    onOpenMovie = { id -> navController.navigate(buildTvLongFormDetailRoute(id, "movie")) },
                                    menuFocusRequesters = remember { TvHomeMenuItem.defaults().associateWith { FocusRequester() } },
                                    onSelect = { item ->
                                        when {
                                            item == tab && !member && !inMovieCollection -> focus.moveFocus(FocusDirection.Down)
                                            item == TvHomeMenuItem.Shorts -> homeModel.selectMenu(item)
                                            else -> {
                                                val wall = when (item) {
                                                    TvHomeMenuItem.Movie -> buildTvCatalogWallRoute("movie", "全部电影")
                                                    TvHomeMenuItem.Adult -> buildTvCatalogWallRoute("av", "18+ 片库")
                                                    TvHomeMenuItem.AVCollections -> buildTvCatalogWallRoute(AvDirectoryKind, "18+ 合集")
                                                    else -> null
                                                }
                                                if (wall != null) {
                                                    navController.navigate(wall) { popUpTo("tv-home") }
                                                } else {
                                                    homeModel.selectMenu(item)
                                                    homeMenuFocusTarget = item
                                                    navController.popBackStack("tv-home", false)
                                                }
                                            }
                                        }
                                    },
                                    onOpenShorts = { navController.navigate(TvShortFeedRoute) { popUpTo("tv-home") } },
                                )
                                if (tab != TvHomeMenuItem.Movie) {
                                    com.chee.videos.feature.tv.TvAvCatalog(
                                        baseUrl = baseUrl, accessToken = accessToken, onBack = leave,
                                        onCollection = { id, title ->
                                            navController.navigate(buildTvCatalogWallRoute(AvMemberPrefix + id, title))
                                        },
                                        onPlay = { id -> navController.navigate(buildTvLongFormPlayerRoute(id, "av")) },
                                    )
                                } else {
                                    CompositionLocalProvider(LocalTvAnimatedContentScope provides this@composable) {
                                        com.chee.videos.feature.tv.TvPosterWallScreen(
                                            baseUrl = baseUrl,
                                            accessToken = accessToken,
                                            onBack = leave,
                                            onNavigate = { route -> navController.navigate(route) },
                                        )
                                    }
                                }
                            }
                        }
                    }
                    composable(
                        route = TvLongFormDetailRoutePattern,
                        arguments = listOf(
                            navArgument(TvLongFormVideoIdArg) { type = NavType.StringType },
                            navArgument(TvLongFormVideoTypeArg) {
                                type = NavType.StringType
                                defaultValue = "movie"
                            },
                        ),
                    ) {
                        val returnedProgress by it.savedStateHandle
                            .getStateFlow<TvWatchProgress?>(MovieProgressResult, null)
                            .collectAsStateWithLifecycle()
                        TvLongFormDetailScreen(
                            returnedProgress = returnedProgress,
                            onRelated = { id -> navController.navigate(buildTvLongFormDetailRoute(id, "av")) },
                            onBack = { navController.popBackStack() },
                            onPlay = { videoId, videoType, startFromBeginning ->
                                navController.navigate(buildTvLongFormPlayerRoute(videoId, videoType, startFromBeginning))
                            },
                        )
                    }
                    composable(
                        route = TvLongFormPlayerRoutePattern,
                        arguments = listOf(
                            navArgument(TvLongFormVideoIdArg) { type = NavType.StringType },
                            navArgument(TvLongFormVideoTypeArg) {
                                type = NavType.StringType
                                defaultValue = "movie"
                            },
                            navArgument(TvLongFormStartFromBeginningArg) {
                                type = NavType.BoolType
                                defaultValue = false
                            },
                            navArgument(TvQuickPlayArg) {
                                type = NavType.BoolType
                                defaultValue = false
                            },
                        ),
                        enterTransition = { EnterTransition.None },
                        exitTransition = { ExitTransition.None },
                        popEnterTransition = { EnterTransition.None },
                        popExitTransition = { ExitTransition.None },
                    ) { entry ->
                        val previous = remember(entry) { navController.previousBackStackEntry }
                        val collection = previous?.takeIf {
                            it.destination.route == TvCatalogWallRoutePattern &&
                                it.arguments?.getString(TvCatalogWallKindArg)?.startsWith(AvMemberPrefix) == true
                        }
                        val movie = if (entry.arguments?.getString(TvLongFormVideoTypeArg) == "movie") {
                            val home = remember(entry) { navController.getBackStackEntry("tv-home") }
                            val catalog = hiltViewModel<TvCatalogViewModel>(home)
                            remember(entry) {
                                val id = decodeTvRouteArg(entry.arguments?.getString(TvLongFormVideoIdArg))
                                val detail = previous?.takeIf { it.destination.route == TvLongFormDetailRoutePattern }
                                TvMoviePlayback(
                                    quickPlay = entry.arguments?.getBoolean(TvQuickPlayArg) == true,
                                    returnedProgress = detail?.savedStateHandle?.get(MovieProgressResult),
                                    submit = { catalog.reportMovieProgress(id, it) },
                                ) { progress, showDetail ->
                                    if (detail == null && showDetail) {
                                        navController.navigate(buildTvLongFormDetailRoute(id, "movie")) {
                                            popUpTo(entry.destination.id) { inclusive = true }
                                        }
                                        navController.currentBackStackEntry?.savedStateHandle?.set(MovieProgressResult, progress)
                                    } else {
                                        detail?.savedStateHandle?.set(MovieProgressResult, progress)
                                        navController.popBackStack()
                                    }
                                }
                            }
                        } else null
                        TvLongFormPlayerScreen(
                            movie = movie,
                            collection = collection?.let { hiltViewModel<com.chee.videos.feature.tv.TvAvCatalogViewModel>(it) },
                            onBack = { navController.popBackStack() },
                        )
                    }
                    composable(
                        route = TvRemotePlaybackRoutePattern,
                        arguments = listOf(navArgument(TvRemotePlaybackSessionIdArg) { type = NavType.StringType }),
                        enterTransition = { EnterTransition.None },
                        exitTransition = { ExitTransition.None },
                        popEnterTransition = { EnterTransition.None },
                        popExitTransition = { ExitTransition.None },
                    ) {
                        TvRemotePlaybackScreen(
                            accessToken = accessToken,
                            onSessionEnded = remoteCoordinatorViewModel::dismissSession,
                            onBack = { navController.popBackStack() },
                        )
                    }
                    composable(
                        route = TvSeriesDetailRoute,
                        arguments = listOf(navArgument(TvSeriesIdArg) { type = NavType.StringType }),
                    ) {
                        androidx.compose.runtime.key(seriesAccount) {
                            TvSeriesDetailScreen(
                                baseUrl, seriesAccount, it.arguments?.getString(TvSeriesIdArg).orEmpty(),
                                onPlay = { series, video, restart, quickPlay ->
                                    navController.navigate(buildTvSeriesPlayerRoute(series, video, restart, quickPlay))
                                },
                                onBack = { navController.popBackStack() },
                            )
                        }
                    }
                    composable(
                        route = TvPlayerRoutePattern,
                        arguments = listOf(
                            navArgument(TvSeriesIdArg) { type = NavType.StringType },
                            navArgument(TvLongFormVideoIdArg) { type = NavType.StringType },
                            navArgument(TvLongFormStartFromBeginningArg) { type = NavType.BoolType },
                            navArgument(TvQuickPlayArg) { type = NavType.BoolType; defaultValue = false },
                        ),
                        enterTransition = { EnterTransition.None },
                        exitTransition = { ExitTransition.None },
                        popEnterTransition = { EnterTransition.None },
                        popExitTransition = { ExitTransition.None },
                    ) { entry ->
                        val seriesId = entry.arguments?.getString(TvSeriesIdArg).orEmpty()
                        val fromDetail = remember(entry) {
                            navController.previousBackStackEntry?.destination?.route == TvSeriesDetailRoute
                        }
                        TvSeriesPlayerScreen(
                            seriesAccount, seriesId, baseUrl = baseUrl,
                            quickPlay = entry.arguments?.getBoolean(TvQuickPlayArg) == true,
                            onExit = { showDetail ->
                                if (showDetail && !fromDetail) {
                                    navController.navigate(buildTvSeriesDetailRoute(seriesId)) {
                                        popUpTo(entry.destination.id) { inclusive = true }
                                    }
                                } else navController.popBackStack()
                            },
                        )
                    }
                    composable(
                        route = TvDramaPlayerRoutePattern,
                        arguments = listOf(
                            navArgument(TvDramaIdArg) { type = NavType.StringType },
                            navArgument(TvDramaEpisodeArg) { type = NavType.StringType; nullable = true; defaultValue = null },
                        ),
                        enterTransition = { EnterTransition.None },
                        exitTransition = { ExitTransition.None },
                        popEnterTransition = { EnterTransition.None },
                        popExitTransition = { ExitTransition.None },
                    ) {
                        TvDramaPlayerScreen(baseUrl = baseUrl, accessToken = accessToken,
                            onBack = { navController.popBackStack() })
                    }
                    composable(
                        route = TvShortFeedRoute,
                        enterTransition = { EnterTransition.None },
                        exitTransition = { ExitTransition.None },
                        popEnterTransition = { EnterTransition.None },
                        popExitTransition = { ExitTransition.None },
                    ) {
                        TvShortFeedScreen(
                            baseUrl = baseUrl,
                            accessToken = accessToken,
                            onBack = {
                                homeMenuFocusTarget = TvHomeMenuItem.Shorts
                                navController.popBackStack()
                            },
                        )
                    }
                }
            }
        }
        }

        if (showRootExitPrompt) {
            TvRootExitConfirmPrompt(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = 48.dp),
            )
        }
        TvCatalogViewport {
            TvUpdateHost(updates, baseUrl, accessToken,
                homeVisible = currentRoute == "tv-home" && remoteCoordinatorState.activeSessionId == null)
        }
    }
}

internal fun shouldShowTvGlobalSettings(route: String?): Boolean = route == "__disabled_tv_global_settings__"

internal const val TvRootExitConfirmWindowMillis = 2_000L

internal enum class TvRootBackAction {
    ShowPrompt,
    Exit,
}

internal fun shouldHandleTvRootExitConfirm(route: String?): Boolean = route == "tv-home"

internal fun resolveTvRootBackAction(
    previousPromptUptimeMillis: Long?,
    nowUptimeMillis: Long,
    confirmWindowMillis: Long = TvRootExitConfirmWindowMillis,
): TvRootBackAction {
    val previous = previousPromptUptimeMillis ?: return TvRootBackAction.ShowPrompt
    val elapsed = nowUptimeMillis - previous
    return if (elapsed in 0..confirmWindowMillis) {
        TvRootBackAction.Exit
    } else {
        TvRootBackAction.ShowPrompt
    }
}

@Composable
private fun TvRootExitConfirmPrompt(
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier,
        color = AppChrome.SurfaceMuted,
        shape = AppChrome.SurfaceShape,
    ) {
        Text(
            text = "再按一次退出",
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
            color = AppChrome.TextPrimary,
            style = MaterialTheme.typography.bodySmall,
        )
    }
}

private tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}

internal enum class TvShellSettingsFocusDirection {
    Left,
    Down,
    Right,
    Up,
}

internal enum class TvShellSettingsFocusTarget {
    HomeContent,
    Boundary,
}

internal fun resolveTvShellSettingsFocusTarget(
    direction: TvShellSettingsFocusDirection,
): TvShellSettingsFocusTarget = when (direction) {
    TvShellSettingsFocusDirection.Left,
    TvShellSettingsFocusDirection.Down,
    -> TvShellSettingsFocusTarget.HomeContent

    TvShellSettingsFocusDirection.Right,
    TvShellSettingsFocusDirection.Up,
    -> TvShellSettingsFocusTarget.Boundary
}

@OptIn(ExperimentalComposeUiApi::class)
private fun tvShellSettingsFocusRequesterFor(
    direction: TvShellSettingsFocusDirection,
    homeContentFocusRequester: FocusRequester,
): FocusRequester = when (resolveTvShellSettingsFocusTarget(direction)) {
    TvShellSettingsFocusTarget.HomeContent -> homeContentFocusRequester
    TvShellSettingsFocusTarget.Boundary -> FocusRequester.Cancel
}

internal fun shouldHandleTvShellBack(route: String?): Boolean {
    val value = route ?: return false
    if (value == "tv-home") {
        return false
    }
    if (value.isTvPlaybackRoute()) {
        return false
    }
    return value == TvCatalogWallRoutePattern ||
        value.startsWith("tv/wall/") ||
        value == TvLongFormDetailRoutePattern ||
        value.startsWith("tv/detail/")
}

private fun String.isTvPlaybackRoute(): Boolean =
    this == TvPlayerRoutePattern ||
        this == TvLongFormPlayerRoutePattern ||
        startsWith("tv/long-form-player/") ||
        this == TvRemotePlaybackRoutePattern ||
        startsWith("tv/remote-shorts/")
