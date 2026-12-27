package com.chee.videos.feature.tv

import android.widget.TextClock
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.ChevronLeft
import androidx.compose.material.icons.filled.ChevronRight
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Dns
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Movie
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.SystemUpdateAlt
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.util.lerp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.zIndex
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.TvEmptyState
import com.chee.videos.core.ui.TvErrorState
import com.chee.videos.core.ui.TvFocusSafeSpec
import com.chee.videos.core.ui.TvHeroMotionTokens
import com.chee.videos.core.ui.TvIconActionButton
import com.chee.videos.core.ui.TvInlineLoadingState
import com.chee.videos.core.ui.TvLayoutSpec
import com.chee.videos.core.ui.TvMotionTokens
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.calculateTvMinimalBringIntoViewScrollDistance
import com.chee.videos.core.ui.rememberTvReduceMotionEnabled
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.util.UrlBuilder
import com.chee.videos.tv.BuildConfig
import com.chee.videos.tv.TvAccountMenuAction
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

internal val TvHeaderHeight = 64.dp
private val HeroScrim = Brush.horizontalGradient(
    0f to AppChrome.Canvas.copy(.97f), .26f to AppChrome.Canvas.copy(.8f),
    .52f to AppChrome.Canvas.copy(.4f), .83f to Color.Transparent,
)
private val HeroFade = Brush.verticalGradient(
    0f to AppChrome.Canvas.copy(.62f), .28f to Color.Transparent,
    .65f to Color.Transparent, 1f to AppChrome.Canvas,
)

internal object TvCatalogFocusLayoutSpec {
    const val shelfHorizontalPaddingDp: Float = 8f
    const val shelfVerticalPaddingDp: Float = 8f
    const val shelfItemSpacingDp: Float = 16f
    const val contentBottomPaddingDp: Float = TvLayoutSpec.scrollBottomSafePaddingDp
    const val posterCardsUseFocusSafeContainer: Boolean = true
}

@Composable
fun TvCatalogScreen(
    onOpenLongForm: (String, String) -> Unit,
    onPlayLongForm: (String, String) -> Unit,
    onQuickPlayMovie: (String) -> Unit,
    onOpenCatalogWall: (String, String) -> Unit = { _, _ -> },
    onOpenShorts: () -> Unit = {},
    onPlayDrama: (String, String?) -> Unit = { _, _ -> },
    seriesAccount: String = "",
    onSeries: (String) -> Unit = {},
    onResumeSeries: (String, String, Boolean) -> Unit = { _, _, _ -> },
    baseUrl: String = "",
    homeContentFocusRequester: FocusRequester? = null,
    requestedMenuFocusItem: TvHomeMenuItem? = null,
    onRequestedMenuFocusConsumed: () -> Unit = {},
    onRepair: () -> Unit = {},
    onLogout: () -> Unit = {},
    onSwitchServer: () -> Unit = {},
    onCheckUpdate: () -> Unit,
    viewModel: TvCatalogViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val focusManager = LocalFocusManager.current
    val isSearching = uiState.selectedMenu == TvHomeMenuItem.Search
    var menuHasFocus by remember { mutableStateOf(false) }
    val localSearchFocusRequester = remember { FocusRequester() }
    val searchFocusRequester = homeContentFocusRequester ?: localSearchFocusRequester
    val menuFocusRequesters = remember {
        TvHomeMenuItem.defaults().associateWith { FocusRequester() }
    }
    val menuFocusRequester = menuFocusRequesters.getValue(uiState.selectedMenu)
    val featuredFocusRequester = remember { FocusRequester() }
    val continueFocusRequester = remember { FocusRequester() }
    val movieFocusRequester = remember { FocusRequester() }
    val homeList = rememberLazyListState()
    val settingsFocusRequester = remember { FocusRequester() }
    val dramaFocusRequester = remember { FocusRequester() }
    val updates = remember(uiState.movies, uiState.recentUpdates) { uiState.updatedMovies() }
    val recommendations = remember(uiState.featured, updates) { uiState.recommendations(updates) }
    var history by remember(uiState.baseUrl, uiState.kind, uiState.selectedMenu, uiState.loading) {
        mutableStateOf<List<TvHomeShelfItemUiModel>?>(null)
    }
    // 导航返回会重新进入组合，按当前账号重新读进度，避免阻塞推荐和导航首焦。
    if (!uiState.loading && uiState.selectedMenu == TvHomeMenuItem.Home && uiState.errorMessage == null) {
        LaunchedEffect(uiState.baseUrl) {
            viewModel.resumeMovies()?.let { history = it }
        }
    }
    val watching = history ?: remember(uiState.recentWatching, uiState.continueWatching) {
        uiState.resumeFallback()
    }
    val initialFocusTarget = resolveTvCatalogInitialFocusTarget(
        hasFeaturedContent = recommendations.isNotEmpty(),
        hasContinueWatching = watching.isNotEmpty(),
        movieCount = updates.size,
        avCount = 0,
    )

    BackHandler(enabled = !menuHasFocus) {
        menuFocusRequester.tryRequestFocus()
    }

    fun enterContent(): Boolean {
        if (uiState.loading) return false
        val requester = when (uiState.selectedMenu) {
            TvHomeMenuItem.Search -> searchFocusRequester
            TvHomeMenuItem.Settings -> settingsFocusRequester
            TvHomeMenuItem.Drama, TvHomeMenuItem.Series -> dramaFocusRequester
            else -> when (initialFocusTarget) {
                TvCatalogInitialFocusTarget.FEATURED -> featuredFocusRequester
                TvCatalogInitialFocusTarget.CONTINUE_WATCHING -> continueFocusRequester
                TvCatalogInitialFocusTarget.MOVIE_ITEM -> movieFocusRequester
                TvCatalogInitialFocusTarget.AV_ITEM -> menuFocusRequester
                else -> return false
            }
        }
        return requester.tryRequestFocus()
    }

    LaunchedTvInitialFocus(uiState.loading, isSearching, initialFocusTarget, requestedMenuFocusItem) {
        val requestedFocusRequester = requestedMenuFocusItem?.let(menuFocusRequesters::get)
        if (requestedFocusRequester != null) {
            requestedFocusRequester.tryRequestFocus()
            onRequestedMenuFocusConsumed()
            return@LaunchedTvInitialFocus
        }
        if (uiState.loading || isSearching || menuHasFocus) return@LaunchedTvInitialFocus
        if (uiState.selectedMenu == TvHomeMenuItem.Drama || uiState.selectedMenu == TvHomeMenuItem.Series) return@LaunchedTvInitialFocus
        if (uiState.selectedMenu == TvHomeMenuItem.Settings) {
            menuFocusRequester.tryRequestFocus()
            return@LaunchedTvInitialFocus
        }
        when (initialFocusTarget) {
            TvCatalogInitialFocusTarget.FEATURED -> featuredFocusRequester.tryRequestFocus()
            TvCatalogInitialFocusTarget.CONTINUE_WATCHING -> continueFocusRequester.tryRequestFocus()
            TvCatalogInitialFocusTarget.MOVIE_ITEM -> movieFocusRequester.tryRequestFocus()
            TvCatalogInitialFocusTarget.AV_ITEM -> menuFocusRequester.tryRequestFocus()
            TvCatalogInitialFocusTarget.SEARCH -> searchFocusRequester.tryRequestFocus()
            TvCatalogInitialFocusTarget.MENU -> menuFocusRequester.tryRequestFocus()
        }
    }

    val home = uiState.selectedMenu == TvHomeMenuItem.Home
    val seriesList = if (uiState.selectedMenu == TvHomeMenuItem.Series) {
        key(seriesAccount) { rememberLazyListState() }
    } else null
    val headerList = if (home) homeList else seriesList
    LaunchedEffect(menuHasFocus, headerList) {
        if (menuHasFocus && headerList?.canScrollBackward == true) headerList.scrollToItem(0)
    }
    Box(modifier = Modifier.fillMaxSize().background(AppChrome.Canvas).statusBarsPadding()) {
        TvHomeTopBar(
            modifier = Modifier.zIndex(2f).graphicsLayer {
                translationY = when {
                    headerList == null || menuHasFocus -> 0f
                    headerList.firstVisibleItemIndex > 0 -> -size.height
                    else -> -headerList.firstVisibleItemScrollOffset.toFloat().coerceAtMost(size.height)
                }
            },
            baseUrl = baseUrl,
            onOpenMovie = { onOpenLongForm(it, "movie") },
            selectedMenu = uiState.selectedMenu,
            menuFocusRequesters = menuFocusRequesters,
            onSelect = { item ->
                if (item == TvHomeMenuItem.Movie) {
                    onOpenCatalogWall("movie", "全部电影")
                } else if (item == TvHomeMenuItem.AVCollections) {
                    onOpenCatalogWall(AvDirectoryKind, "18+ 合集")
                } else if (item == TvHomeMenuItem.Adult) {
                    onOpenCatalogWall("av", "18+ 片库")
                } else if (item == uiState.selectedMenu) {
                    if (!uiState.loading && !enterContent()) focusManager.moveFocus(FocusDirection.Down)
                } else {
                    viewModel.selectMenu(item)
                }
            },
            onOpenShorts = onOpenShorts,
            onFocusChanged = { menuHasFocus = it },
            onEnterContent = ::enterContent,
        )
        val immersive = headerList != null || uiState.selectedMenu == TvHomeMenuItem.Drama
        Box(Modifier.fillMaxSize().padding(top = if (immersive) 0.dp else TvHeaderHeight)) {
            if (uiState.loading) {
                TvPageLoadingState(message = "正在加载${uiState.selectedMenu.label}")
                return
            }
            if (seriesList != null) {
                key(seriesAccount) {
                    TvSeriesCatalogScreen(baseUrl, seriesAccount, dramaFocusRequester, menuFocusRequester,
                        onSeries, onResumeSeries, list = seriesList)
                }
                return
            }
            if (uiState.selectedMenu == TvHomeMenuItem.Drama) {
                TvDramaCatalog(baseUrl = baseUrl, contentFocusRequester = dramaFocusRequester,
                    menuFocusRequester = menuFocusRequester, onPlay = onPlayDrama)
                return
            }
            if (uiState.selectedMenu == TvHomeMenuItem.Settings) {
                TvHomeSettingsPanel(
                    tvSeekStepSeconds = uiState.tvSeekStepSeconds,
                    onSelectTvSeekStepSeconds = viewModel::selectTvSeekStepSeconds,
                    smartShortFeed = uiState.smartShortFeed,
                    onSelectSmartShortFeed = viewModel::selectSmartShortFeed,
                    shortFeedSettingError = uiState.shortFeedSettingError,
                    onRepair = onRepair,
                    onLogout = onLogout,
                    onSwitchServer = onSwitchServer,
                    onCheckUpdate = onCheckUpdate,
                    firstActionFocusRequester = settingsFocusRequester,
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(start = 22.dp, end = 22.dp, top = 18.dp),
                )
                return
            }
            if (uiState.selectedMenu == TvHomeMenuItem.Search) {
                var includeAdult by remember { mutableStateOf(false) }
                val results = remember(uiState.searchResults, includeAdult) {
                    uiState.visibleSearchResults(includeAdult)
                }
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(
                        start = 14.dp,
                        end = 14.dp,
                        top = 18.dp,
                        bottom = TvCatalogFocusLayoutSpec.contentBottomPaddingDp.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    item(key = "search") {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                            TvCatalogSearchBar(
                                query = uiState.query,
                                onQueryChanged = viewModel::updateQuery,
                                modifier = Modifier.weight(1f).focusRequester(searchFocusRequester),
                            )
                            TvActionButton("包含 18+", { includeAdult = !includeAdult },
                                tone = if (includeAdult) TvActionButtonTone.Primary else TvActionButtonTone.Secondary,
                                icon = if (includeAdult) Icons.Filled.Check else Icons.Filled.Add)
                        }
                    }
                    item(key = "search-header") {
                        TvSearchResultHeader(resultCount = results.size, searching = uiState.searchLoading)
                    }
                    if (uiState.query.isNotBlank() && uiState.searchLoading) {
                        item(key = "search-loading") {
                            TvInlineLoadingState(
                                message = "正在搜索",
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else if (uiState.query.isNotBlank() && !uiState.errorMessage.isNullOrBlank()) {
                        item(key = "search-error") {
                            TvErrorState(
                                title = "搜索失败",
                                message = uiState.errorMessage.orEmpty(),
                                onAction = viewModel::retry,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else if (uiState.query.isNotBlank() && results.isEmpty()) {
                        item(key = "search-empty") {
                            TvEmptyState(
                                title = "没有找到相关内容",
                                message = "试试输入更完整的关键词",
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else {
                        items(results, key = { item -> item.id }) { item ->
                            TvSearchResultCard(
                                baseUrl = uiState.baseUrl,
                                item = item,
                                onClick = { onOpenLongForm(item.id, item.type) },
                            )
                        }
                    }
                }
                return
            }

            TvCinemaHome(
                baseUrl = uiState.baseUrl,
                recommendations = recommendations,
                watching = watching,
                updates = updates,
                list = homeList,
                seriesAccount = seriesAccount,
                onResumeSeries = onResumeSeries,
                onPlayDrama = onPlayDrama,
                onBrowseDrama = { viewModel.selectMenu(TvHomeMenuItem.Drama) },
                onToggleWatchlist = viewModel::toggleMovieFavorite,
                errorMessage = uiState.errorMessage,
                retry = viewModel::retry,
                enrichMovie = viewModel::enrichMovie,
                menuFocus = menuFocusRequester,
                primaryFocus = featuredFocusRequester,
                continueFocus = continueFocusRequester,
                movieFocus = movieFocusRequester,
                onPlay = onPlayLongForm,
                onQuickPlayMovie = onQuickPlayMovie,
                onDetails = onOpenLongForm,
                onWall = onOpenCatalogWall,
            )
        }
    }
}

@Composable
internal fun TvCinemaHome(
    baseUrl: String,
    recommendations: List<TvHomeShelfItemUiModel>,
    watching: List<TvHomeShelfItemUiModel>,
    updates: List<TvHomeShelfItemUiModel>,
    list: LazyListState,
    seriesAccount: String,
    onResumeSeries: (String, String, Boolean) -> Unit,
    onPlayDrama: (String, String?) -> Unit,
    onBrowseDrama: () -> Unit,
    onToggleWatchlist: suspend (String) -> Result<Boolean>,
    errorMessage: String?,
    retry: () -> Unit,
    enrichMovie: suspend (TvHomeShelfItemUiModel) -> TvHomeShelfItemUiModel,
    menuFocus: FocusRequester,
    primaryFocus: FocusRequester,
    continueFocus: FocusRequester,
    movieFocus: FocusRequester,
    onPlay: (String, String) -> Unit,
    onDetails: (String, String) -> Unit,
    onWall: (String, String) -> Unit,
    onQuickPlayMovie: (String) -> Unit = { onPlay(it, "movie") },
) {
    var currentId by rememberSaveable { mutableStateOf<String?>(null) }
    val index = recommendations.indexOfFirst { it.playbackId == currentId }.coerceAtLeast(0)
    val current = recommendations.getOrNull(index)
    var featured by remember(baseUrl, current) { mutableStateOf(current) }
    LaunchedEffect(baseUrl, current) {
        if (current != null) {
            delay(220)
            featured = enrichMovie(current)
        }
    }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val dramaModel = hiltViewModel<TvDramaCatalogViewModel>()
    val dramas by dramaModel.uiState.collectAsStateWithLifecycle()
    val seriesModel = hiltViewModel<TvSeriesViewModel>()
    var series by remember(seriesAccount) { mutableStateOf(emptyList<TvSeries>()) }
    LaunchedEffect(seriesAccount) {
        if (seriesAccount.isNotBlank()) series = seriesModel.store.catalog(seriesAccount).getOrDefault(emptyList())
    }
    val resumeItems = remember(watching, series) { mergeTvResumeCards(watching, series) }
    var saving by remember { mutableStateOf(false) }
    BoxWithConstraints(Modifier.fillMaxSize().background(AppChrome.Canvas)) {
        val heroHeight = (maxHeight * .61f).coerceAtLeast(303.dp)
        val inset = (maxWidth * .05f).coerceAtLeast(18.dp)
        LazyColumn(
            state = list,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(top = if (current == null) TvHeaderHeight else 0.dp, bottom = TvCatalogFocusLayoutSpec.contentBottomPaddingDp.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            featured?.let { movie ->
                item(key = "featured", contentType = "hero") {
                    val resume = watching.any { it.playbackId == movie.playbackId && !it.nearMovieEnd }
                    TvFeaturedHero(
                        baseUrl = baseUrl, data = movie, height = heroHeight, inset = inset,
                        primaryModifier = Modifier.focusRequester(primaryFocus).focusProperties { up = menuFocus },
                        resume = resume,
                        index = index, count = recommendations.size,
                        onChange = { offset ->
                            val next = (index + offset + recommendations.size) % recommendations.size
                            currentId = recommendations[next].playbackId
                        },
                        onFocus = {
                            if (list.firstVisibleItemScrollOffset > 0) scope.launch { list.scrollToItem(0) }
                        },
                        onPrimaryAction = {
                            if (resume) onPlay(movie.playbackId, movie.type) else onQuickPlayMovie(movie.playbackId)
                        },
                        onSecondaryAction = { onDetails(movie.playbackId, movie.type) },
                        saving = saving,
                        onToggleWatchlist = {
                            if (!saving && movie.inWatchlist != null) {
                                saving = true
                                scope.launch {
                                    try {
                                        onToggleWatchlist(movie.playbackId).onSuccess { enabled ->
                                            if (featured?.playbackId == movie.playbackId) {
                                                featured = movie.copy(inWatchlist = enabled)
                                            }
                                        }.onFailure {
                                            Toast.makeText(context, "片单更新失败，请重试", Toast.LENGTH_SHORT).show()
                                        }
                                    } finally {
                                        saving = false
                                    }
                                }
                            }
                        },
                    )
                }
            }
            errorMessage?.let { message ->
                item(key = "error", contentType = "error") {
                    TvErrorState(message = message, onAction = retry, modifier = Modifier.fillMaxWidth())
                }
            }
            if (resumeItems.isNotEmpty()) {
                item(key = "continue-watching", contentType = "continue") {
                    TvHomeShelf("继续观看", baseUrl, resumeItems, inset, continueFocus, wide = true) {
                        if (it.type == "series") onResumeSeries(it.id, it.playbackId, it.startFromBeginning)
                        else onPlay(it.playbackId, it.type)
                    }
                }
            }
            if (dramas.items.isNotEmpty()) {
                item(key = "dramas", contentType = "shelf") {
                    val cards = remember(dramas.items) {
                        dramas.items.take(12).map { TvHomeShelfItemUiModel(it.id, "drama", it.title, "", it.coverUrl) }
                    }
                    TvHomeShelf("短剧精选", baseUrl, cards, inset, onMore = onBrowseDrama, onClick = { onPlayDrama(it.id, null) })
                }
            }
            if (updates.isNotEmpty()) {
                item(key = "movies-shelf", contentType = "shelf") {
                    TvHomeShelf("最近更新", baseUrl, updates, inset, movieFocus,
                        onMore = { onWall("movie", "全部电影") },
                        onClick = { onDetails(it.playbackId, it.type) })
                }
            }
            if (updates.isEmpty()) {
                item(key = "all-entry", contentType = "all-entry") {
                    Box(Modifier.padding(horizontal = inset, vertical = 16.dp)) {
                        TvHomeAllEntry("全部电影", "查看当前分类的全部内容", "movie", onWall)
                    }
                }
            }
        }
    }
}

@Composable
private fun TvCatalogSearchBar(
    query: String,
    onQueryChanged: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val keyboardController = LocalSoftwareKeyboardController.current
    val focusManager = LocalFocusManager.current
    OutlinedTextField(
        value = query,
        onValueChange = onQueryChanged,
        modifier = modifier.fillMaxWidth(),
        singleLine = true,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = {
            keyboardController?.hide()
            focusManager.moveFocus(FocusDirection.Down)
        }),
        placeholder = {
            Text("搜索片名", color = AppChrome.TextMuted)
        },
        leadingIcon = {
            Icon(Icons.Filled.Search, contentDescription = null, tint = AppChrome.TextMuted)
        },
        trailingIcon = {
            if (query.isNotBlank()) {
                TvIconActionButton(
                    icon = Icons.Filled.Close,
                    contentDescription = "清空搜索",
                    onClick = { onQueryChanged("") },
                    size = 34.dp,
                    iconSize = 18.dp,
                    containerColor = Color.Transparent,
                    contentColor = AppChrome.TextMuted,
                    focusedScale = 1.08f,
                )
            }
        },
        shape = AppChrome.SurfaceShape,
        colors = OutlinedTextFieldDefaults.colors(
            focusedTextColor = AppChrome.TextPrimary,
            unfocusedTextColor = AppChrome.TextPrimary,
            focusedBorderColor = AppChrome.AccentStrong,
            unfocusedBorderColor = AppChrome.Divider,
            cursorColor = AppChrome.AccentStrong,
            focusedContainerColor = AppChrome.Surface.copy(alpha = 0.92f),
            unfocusedContainerColor = AppChrome.Surface.copy(alpha = 0.82f),
        ),
    )
}

@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun TvHomeTopBar(
    baseUrl: String,
    onOpenMovie: (String) -> Unit,
    selectedMenu: TvHomeMenuItem,
    menuFocusRequesters: Map<TvHomeMenuItem, FocusRequester>,
    onSelect: (TvHomeMenuItem) -> Unit,
    onOpenShorts: () -> Unit,
    modifier: Modifier = Modifier,
    onFocusChanged: (Boolean) -> Unit = {},
    onEnterContent: () -> Boolean = { false },
) {
    var watchlist by remember { mutableStateOf(false) }
    val profileFocus = remember { FocusRequester() }
    if (watchlist) TvSavedVideos(baseUrl, "movie",
        onDismiss = { watchlist = false; profileFocus.tryRequestFocus() },
        onSelect = { watchlist = false; onOpenMovie(it.id) })
    BoxWithConstraints(modifier.fillMaxWidth().height(TvHeaderHeight)) {
        val compact = maxWidth < 860.dp
        val inset = maxWidth * .05f
        Row(
            Modifier.fillMaxSize().padding(horizontal = inset)
                .onFocusChanged { onFocusChanged(it.hasFocus) }
                .onPreviewKeyEvent { event ->
                    event.key == Key.DirectionDown && event.type == KeyEventType.KeyDown && onEnterContent()
                }.focusGroup(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            LumaMark()
            if (!compact) Text("Luma", fontSize = 23.sp, fontWeight = FontWeight.Black, color = AppChrome.TextPrimary)
            Spacer(Modifier.width(if (compact) 10.dp else 32.dp))
            TvHomeMenuItem.defaults().forEach { item ->
                if (item == TvHomeMenuItem.Search) Spacer(Modifier.weight(1f))
                if (item == TvHomeMenuItem.Adult) {
                    Spacer(Modifier.padding(horizontal = 5.dp).width(1.dp).height(16.dp).background(AppChrome.Divider))
                }
                TvHomeTopBarButton(
                    item = item,
                    selected = item == selectedMenu,
                    compact = compact,
                    modifier = Modifier.focusRequester(menuFocusRequesters.getValue(item)),
                    onClick = {
                        if (item == TvHomeMenuItem.Shorts) {
                            onSelect(item)
                            onOpenShorts()
                        } else {
                            onSelect(item)
                        }
                    },
                )
            }
            if (!compact) {
                Spacer(Modifier.padding(horizontal = 14.dp).width(1.dp).height(16.dp).background(AppChrome.Divider))
                val clockSize = with(LocalDensity.current) { 15.sp.toPx() }
                AndroidView(factory = { context ->
                    TextClock(context).apply {
                        format12Hour = "HH:mm"
                        format24Hour = "HH:mm"
                        setTextColor(android.graphics.Color.WHITE)
                        setShadowLayer(5f, 0f, 1f, android.graphics.Color.BLACK)
                    }
                }, update = { it.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX, clockSize) })
            }
            var focused by remember { mutableStateOf(false) }
            Box(Modifier.padding(start = if (compact) 5.dp else 14.dp).size(34.dp)
                .focusRequester(profileFocus).onFocusChanged { focused = it.hasFocus }
                .border(if (focused) 2.dp else 1.dp, if (focused) AppChrome.Accent else AppChrome.Divider, AppChrome.PillShape)
                .clickable(onClickLabel = "我的片单") { watchlist = true }.padding(3.dp)) {
                Canvas(Modifier.fillMaxSize()) {
                    val d = size.width
                    drawCircle(Brush.linearGradient(listOf(AppChrome.AccentCyan, Color(0xFF947DFF))))
                    drawCircle(AppChrome.TextPrimary, d * .39f)
                    drawCircle(AppChrome.CanvasRaised, d * .30f, center.copy(y = d * .47f))
                    for (x in listOf(.4f, .6f)) drawCircle(AppChrome.Accent, d * .047f, Offset(x * d, .45f * d))
                }
            }
        }
    }
}

@Composable
private fun LumaMark() {
    Canvas(Modifier.padding(end = 6.dp).size(27.dp)) {
        val a = Offset(size.width * .14f, size.height * .89f)
        val b = Offset(size.width * .43f, size.height * .13f)
        val c = Offset(size.width * .89f, size.height * .46f)
        val stroke = size.width * .21f
        drawLine(Brush.linearGradient(listOf(AppChrome.AccentStrong, AppChrome.AccentCyan), b, a), b, a, stroke, StrokeCap.Round)
        drawLine(Brush.linearGradient(listOf(AppChrome.AccentStrong, Color(0xFF3EB5FF)), b, c), b, c, stroke, StrokeCap.Round)
        drawLine(Brush.linearGradient(listOf(Color(0xFF3EB5FF), Color(0xFF947DFF), AppChrome.AccentCyan), c, a), c, a, stroke, StrokeCap.Round)
    }
}

@Composable
private fun TvHomeTopBarButton(
    item: TvHomeMenuItem,
    selected: Boolean,
    compact: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val contentColor = if (focused || selected) AppChrome.TextPrimary else AppChrome.TextSecondary
    val icon = when (item) {
        TvHomeMenuItem.Search -> Icons.Filled.Search
        TvHomeMenuItem.Settings -> Icons.Filled.Settings
        else -> null
    }
    Surface(
        color = if (focused) AppChrome.SurfaceElevated else Color.Transparent,
        border = if (focused) BorderStroke(1.5.dp, AppChrome.AccentStrong) else null,
        shape = AppChrome.PillShape,
        modifier = modifier.height(40.dp)
            .semantics { this.selected = selected }
            .onFocusChanged { focused = it.hasFocus }
            .clickable(onClick = onClick),
    ) {
        Box(Modifier.padding(horizontal = if (compact) 7.dp else 12.dp), contentAlignment = Alignment.Center) {
            if (icon != null) Icon(icon, item.label, Modifier.size(19.dp), tint = contentColor)
            else Text(text = item.label, color = contentColor, fontSize = if (compact) 13.sp else 14.sp,
                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium, maxLines = 1)
            if (selected) Spacer(Modifier.align(Alignment.BottomCenter).padding(bottom = 4.dp).size(16.dp, 2.dp)
                .background(AppChrome.Accent, AppChrome.PillShape))
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
internal class TvFocusInsetBringIntoViewSpec(
    private val insetPx: Float,
    private val endInsetPx: Float = insetPx,
) : BringIntoViewSpec {
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float): Float =
        calculateTvMinimalBringIntoViewScrollDistance(
            offset = offset - insetPx,
            size = size + insetPx + endInsetPx,
            containerSize = containerSize,
        )
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun WithTvFocusInset(inset: Dp, endInset: Dp = inset, content: @Composable () -> Unit) {
    val density = LocalDensity.current
    val spec = remember(density, inset, endInset) {
        with(density) { TvFocusInsetBringIntoViewSpec(inset.toPx(), endInset.toPx()) }
    }
    CompositionLocalProvider(LocalBringIntoViewSpec provides spec, content = content)
}

@Composable
internal fun TvHomeSettingsPanel(
    tvSeekStepSeconds: Int,
    onSelectTvSeekStepSeconds: (Int) -> Unit,
    smartShortFeed: Boolean,
    onSelectSmartShortFeed: (Boolean) -> Unit,
    shortFeedSettingError: String? = null,
    onRepair: () -> Unit,
    onLogout: () -> Unit,
    onSwitchServer: () -> Unit,
    onCheckUpdate: () -> Unit,
    firstActionFocusRequester: FocusRequester,
    modifier: Modifier = Modifier,
) {
    // 除屏幕安全区外，焦点滚动还须在视口内为放大后的边框留出余量。
    WithTvFocusInset(8.dp) {
        Column(
            modifier = modifier
                // 视口外留白：自动滚入焦点时也不能贴屏幕底边。
                .padding(bottom = 32.dp)
                .verticalScroll(rememberScrollState())
                .padding(bottom = TvLayoutSpec.scrollBottomSafePaddingDp.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Text(
                text = "设置",
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = FontWeight.Bold,
            )
            Text(
                text = "账户与设备",
                color = AppChrome.TextMuted,
                style = MaterialTheme.typography.bodyMedium,
            )
            TvAccountMenuAction.defaults().forEachIndexed { index, action ->
                TvSettingsActionRow(
                    action = action,
                    modifier = if (index == 0) Modifier.focusRequester(firstActionFocusRequester) else Modifier,
                    onClick = {
                        when (action) {
                            TvAccountMenuAction.Repair -> onRepair()
                            TvAccountMenuAction.Logout -> onLogout()
                            TvAccountMenuAction.SwitchServer -> onSwitchServer()
                            TvAccountMenuAction.CheckUpdate -> onCheckUpdate()
                        }
                    },
                )
            }
            Text(
                text = "播放设置",
                color = AppChrome.TextMuted,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.padding(top = 10.dp),
            )
            TvSeekStepSettingRow(
                selectedSeconds = tvSeekStepSeconds,
                onSelectSeconds = onSelectTvSeekStepSeconds,
            )
            // toggleable 已提供焦点，避免额外焦点层在确认切换时抢走遥控输入。
            var modeFocused by remember { mutableStateOf(false) }
            Surface(
                color = AppChrome.SurfaceElevated,
                shape = AppChrome.SurfaceShape,
                border = if (modeFocused) BorderStroke(2.dp, AppChrome.TextPrimary) else null,
                modifier = Modifier.fillMaxWidth()
                    .onFocusChanged { modeFocused = it.isFocused }
                    .toggleable(value = smartShortFeed, role = Role.Switch, onValueChange = onSelectSmartShortFeed),
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 18.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text("短视频智能随机", color = AppChrome.TextPrimary,
                            style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                        Text(
                            if (smartShortFeed) "优先未看、新片和兴趣内容，尽量避开近 7 天看过的视频"
                            else "纯随机播放，不按观看历史排序",
                            color = AppChrome.TextMuted, style = MaterialTheme.typography.bodySmall,
                        )
                    }
                    Switch(checked = smartShortFeed, onCheckedChange = null)
                }
            }
            shortFeedSettingError?.let { Text(it, color = AppChrome.TextPrimary) }
            TvScreensaverSettingsSection()
        }
    }
}

@Composable
private fun TvSeekStepSettingRow(
    selectedSeconds: Int,
    onSelectSeconds: (Int) -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(AppChrome.SurfaceElevated, AppChrome.SurfaceShape)
            .padding(horizontal = 18.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = "快进/快退步长",
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )
            Text(
                text = TvPlaybackSeekStepSetting.labelFor(selectedSeconds),
                color = AppChrome.AccentCyan,
                style = MaterialTheme.typography.titleSmall,
                fontWeight = FontWeight.SemiBold,
            )
        }
        Row(
            modifier = Modifier.selectableGroup(),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TvPlaybackSeekStepSetting.allowedSeconds.forEach { seconds ->
                val selected = TvPlaybackSeekStepSetting.normalize(selectedSeconds) == seconds
                Surface(
                    color = if (selected) AppChrome.Accent.copy(alpha = 0.92f) else AppChrome.Surface.copy(alpha = 0.72f),
                    shape = AppChrome.ChipShape,
                    modifier = Modifier
                        .width(72.dp)
                        .height(44.dp)
                        .tvSettingsFocus(shape = AppChrome.ChipShape)
                        .selectable(selected = selected, role = Role.RadioButton) { onSelectSeconds(seconds) },
                ) {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(
                            text = TvPlaybackSeekStepSetting.labelFor(seconds),
                            color = if (selected) AppChrome.Canvas else AppChrome.TextPrimary,
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.Bold,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TvSettingsActionRow(
    action: TvAccountMenuAction,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
        modifier = modifier
            .fillMaxWidth()
            .height(62.dp)
            .tvSettingsFocus(shape = AppChrome.SurfaceShape, focusedScale = 1.02f)
            .clickable(onClick = onClick),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(
                imageVector = when (action) {
                    TvAccountMenuAction.Repair -> Icons.Filled.Link
                    TvAccountMenuAction.Logout -> Icons.AutoMirrored.Filled.Logout
                    TvAccountMenuAction.SwitchServer -> Icons.Filled.Dns
                    TvAccountMenuAction.CheckUpdate -> Icons.Filled.SystemUpdateAlt
                },
                contentDescription = null,
                tint = AppChrome.AccentCyan,
                modifier = Modifier.size(22.dp),
            )
            Text(
                text = action.label,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )
            if (action == TvAccountMenuAction.CheckUpdate) {
                Spacer(Modifier.weight(1f))
                Text("当前版本 ${BuildConfig.VERSION_NAME}", color = AppChrome.TextMuted,
                    style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
private fun TvHomeAllEntry(
    title: String,
    subtitle: String,
    wallKind: String,
    onOpenCatalogWall: (String, String) -> Unit,
) {
    Surface(
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
        modifier = Modifier
            .fillMaxWidth()
            .height(78.dp)
            .tvFocusableScaleOnly(focusedScale = 1.02f, ownsFocus = false)
            .clickable(onClick = { onOpenCatalogWall(wallKind, title) }),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(
                imageVector = Icons.Filled.GridView,
                contentDescription = null,
                tint = AppChrome.AccentCyan,
                modifier = Modifier.size(28.dp),
            )
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    text = title,
                    color = AppChrome.TextPrimary,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = subtitle,
                    color = AppChrome.TextMuted,
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }
    }
}

@Composable
private fun TvSearchResultHeader(resultCount: Int, searching: Boolean) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = "搜索结果",
            color = AppChrome.TextPrimary,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = when {
                searching -> "正在搜索"
                resultCount > 0 -> "共找到 $resultCount 项内容"
                else -> "没有匹配的内容"
            },
            color = AppChrome.TextMuted,
            style = MaterialTheme.typography.bodySmall,
        )
    }
}

@Composable
private fun TvSearchResultCard(
    baseUrl: String,
    item: TvSearchResultUiModel,
    onClick: () -> Unit,
) {
    Surface(
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
        modifier = Modifier
            .fillMaxWidth()
            .clip(AppChrome.SurfaceShape)
            .tvFocusableScaleOnly(focusedScale = 1.02f, ownsFocus = false)
            .clickable(onClick = onClick),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 12.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            TvPosterArtwork(
                title = item.title,
                baseUrl = baseUrl,
                posterUrl = item.posterUrl,
                posterSeed = item.title.hashCode(),
                width = 84.dp,
                iconSize = 26.dp,
            )
            Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = item.title,
                    color = AppChrome.TextPrimary,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = tvTypeLabel(item.type),
                    color = AppChrome.TextSecondary,
                    style = MaterialTheme.typography.bodySmall,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = item.description,
                    color = AppChrome.TextMuted,
                    style = MaterialTheme.typography.bodySmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun TvFeaturedHero(
    baseUrl: String,
    data: TvHomeShelfItemUiModel,
    height: Dp,
    inset: Dp,
    resume: Boolean,
    index: Int,
    count: Int,
    onChange: (Int) -> Unit,
    onFocus: () -> Unit,
    primaryModifier: Modifier = Modifier,
    onPrimaryAction: () -> Unit,
    onSecondaryAction: () -> Unit,
    saving: Boolean,
    onToggleWatchlist: () -> Unit,
) {
    val backdropUrl = movieBackdrop(baseUrl, data)
    var failed by remember(backdropUrl) { mutableStateOf(false) }

    val reduceMotion = rememberTvReduceMotionEnabled()
    val transition = rememberInfiniteTransition(label = "tvHeroKenBurns")
    // 在图层内读取动效进度，避免背景缓动触发整个推荐区逐帧重组。
    val progressState = transition.animateFloat(
        initialValue = 0f,
        targetValue = if (reduceMotion) 0f else 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(
                durationMillis = TvHeroMotionTokens.RampDurationMs,
                easing = TvMotionTokens.EasingStandard,
            ),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "tvHeroKenBurnsProgress",
    )
    val density = LocalDensity.current
    val panXPx = with(density) { TvHeroMotionTokens.PanOffsetXDp.toPx() }
    val panYPx = with(density) { TvHeroMotionTokens.PanOffsetYDp.toPx() }
    val heroStaticScale = TvHeroMotionTokens.ScaleStaticTarget
    val heroScaleStart = TvHeroMotionTokens.ScaleStart
    val heroScaleEnd = TvHeroMotionTokens.ScaleEnd

    Box(
        Modifier.fillMaxWidth().heightIn(min = height).clipToBounds()
            .background(AppChrome.Canvas)
            .onFocusChanged { if (it.hasFocus) onFocus() }
            .focusGroup(),
    ) {
        Box(Modifier.matchParentSize()) {
            if (!backdropUrl.isNullOrBlank() && !failed) {
                AsyncImage(
                    model = backdropUrl,
                    contentDescription = null,
                    onError = { failed = true },
                    modifier = Modifier.align(Alignment.CenterEnd).fillMaxSize()
                        .graphicsLayer {
                            val progress = progressState.value
                            val scale = if (reduceMotion) heroStaticScale else lerp(heroScaleStart, heroScaleEnd, progress)
                            scaleX = scale
                            scaleY = scale
                            translationX = if (reduceMotion) 0f else lerp(-panXPx, panXPx, progress)
                            translationY = if (reduceMotion) 0f else lerp(-panYPx, panYPx, progress)
                        },
                    contentScale = ContentScale.Crop,
                )
            } else {
                TvFeaturedPoster(data.title, resolveTvArtworkUrl(baseUrl, data.posterUrl))
            }
            Box(Modifier.fillMaxSize().background(HeroScrim).background(HeroFade))
        }
        Column(
            Modifier.align(Alignment.BottomStart).padding(start = inset, top = TvHeaderHeight + 10.dp, bottom = 20.dp)
                .fillMaxWidth(.59f),
            verticalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            val titleSize = when {
                data.title.length > 10 -> 28.sp
                data.title.length > 6 -> 34.sp
                else -> 49.sp
            }
            Text(data.title, color = AppChrome.TextPrimary, fontSize = titleSize, lineHeight = titleSize * 1.15f,
                fontWeight = FontWeight.Black, maxLines = 1, overflow = TextOverflow.Ellipsis)
            data.originalTitle?.let {
                Text(it.uppercase(java.util.Locale.ROOT), fontSize = 11.sp, letterSpacing = 4.sp,
                    color = AppChrome.TextSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                data.rating?.let {
                    Icon(Icons.Filled.Star, null, tint = AppChrome.Accent, modifier = Modifier.size(16.dp))
                    Text(it, color = AppChrome.Accent, fontWeight = FontWeight.Bold, fontSize = 14.sp)
                }
                Text(data.metaLine.ifBlank { "电影" }, color = AppChrome.TextSecondary, fontSize = 13.sp,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Text(data.description, color = AppChrome.TextSecondary, fontSize = 14.sp, lineHeight = 21.sp,
                modifier = Modifier.fillMaxWidth(.8f), maxLines = 2, minLines = 2, overflow = TextOverflow.Ellipsis)
            Row(Modifier.padding(top = 7.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                TvActionButton(
                    text = if (resume) "继续播放" else "立即播放",
                    icon = Icons.Filled.PlayArrow,
                    modifier = primaryModifier,
                    onClick = onPrimaryAction,
                )
                if (data.inWatchlist != null) {
                    TvActionButton(
                        text = if (saving) "保存中" else if (data.inWatchlist) "已在片单" else "加入片单",
                        icon = if (data.inWatchlist) Icons.Filled.Check else Icons.Filled.Add,
                        tone = TvActionButtonTone.Secondary, onClick = onToggleWatchlist,
                    )
                }
                TvIconActionButton(Icons.Filled.Info, "查看详情", onSecondaryAction, size = 44.dp)
            }
        }
        if (count > 1) {
            Row(
                Modifier.align(Alignment.BottomEnd).padding(end = inset, bottom = 29.dp),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp),
            ) {
                TvIconActionButton(Icons.Filled.ChevronLeft, "上一部推荐", { onChange(-1) },
                    size = 36.dp, containerColor = AppChrome.CanvasRaised.copy(alpha = .76f))
                repeat(count) { position ->
                    val selected = index == position
                    Spacer(Modifier.size(if (selected) 18.dp else 6.dp, 6.dp)
                        .background(if (selected) AppChrome.Accent else AppChrome.TextMuted.copy(alpha = .6f), AppChrome.PillShape))
                }
                TvIconActionButton(Icons.Filled.ChevronRight, "下一部推荐", { onChange(1) },
                    size = 36.dp, containerColor = AppChrome.CanvasRaised.copy(alpha = .76f))
            }
        }
    }
}

@Composable
private fun TvFeaturedPoster(title: String, posterUrl: String?) {
    Box(Modifier.fillMaxSize().background(tvPosterBrush(title.hashCode())), contentAlignment = Alignment.CenterEnd) {
        if (!posterUrl.isNullOrBlank()) {
            AsyncImage(model = posterUrl, contentDescription = null, contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxWidth(.54f).fillMaxHeight(.95f))
        } else {
            Icon(Icons.Filled.Movie, null, Modifier.fillMaxWidth(.5f).size(96.dp),
                tint = AppChrome.Accent.copy(alpha = .25f))
        }
    }
}

private fun movieBackdrop(baseUrl: String, movie: TvHomeShelfItemUiModel): String? {
    val raw = movie.backdropUrl?.takeIf { it.isNotBlank() } ?: movie.posterUrl
    // 首页接口的两种图经常是同一张缩略图。由服务端选择已下载的横图，没有则自动回落海报。
    return if (raw == "/api/v1/videos/${movie.playbackId}/thumbnail") {
        UrlBuilder.thumbnail(baseUrl, movie.playbackId, variant = "backdrop")
    } else resolveTvArtworkUrl(baseUrl, raw)
}

@Composable
private fun TvHomeShelf(
    title: String,
    baseUrl: String,
    items: List<TvHomeShelfItemUiModel>,
    inset: Dp,
    firstItemFocusRequester: FocusRequester? = null,
    wide: Boolean = false,
    onMore: (() -> Unit)? = null,
    onClick: (TvHomeShelfItemUiModel) -> Unit,
) {
    var expanded by remember { mutableStateOf(false) }
    val spacing = TvCatalogFocusLayoutSpec.shelfItemSpacingDp.dp
    Column {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = inset),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(title, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, color = AppChrome.TextPrimary,
                modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (onMore != null) {
                TvPosterMoreCard("查看全部", onMore)
            } else if (items.size > 5) {
                TvPosterMoreCard("查看全部") { expanded = true }
            }
        }
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val columns = if (wide) 5 else 6
            val width = (maxWidth - inset * 2 - spacing * (columns - 1)) / columns
            val edge = TvCatalogFocusLayoutSpec.shelfHorizontalPaddingDp.dp
            WithTvFocusInset(edge) {
                LazyRow(
                    modifier = Modifier.padding(horizontal = inset - edge),
                    horizontalArrangement = Arrangement.spacedBy(spacing),
                    contentPadding = PaddingValues(
                        horizontal = edge,
                        vertical = TvCatalogFocusLayoutSpec.shelfVerticalPaddingDp.dp,
                    ),
                ) {
                    itemsIndexed(items, key = { _, item -> item.playbackId }) { index, item ->
                        val focus = if (index == 0 && firstItemFocusRequester != null) Modifier.focusRequester(firstItemFocusRequester) else Modifier
                        TvHomeShelfCard(baseUrl, item, wide, focus.width(width)) { onClick(item) }
                    }
                }
            }
        }
    }
    if (expanded) {
        Dialog(onDismissRequest = { expanded = false }) {
            val focus = remember { FocusRequester() }
            LaunchedTvInitialFocus(Unit) { focus.tryRequestFocus() }
            Column(Modifier.background(AppChrome.CanvasRaised, AppChrome.SurfaceShape).padding(18.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(title, color = AppChrome.TextPrimary, fontSize = 18.sp, modifier = Modifier.weight(1f))
                    TvIconActionButton(Icons.Filled.Close, "关闭", { expanded = false })
                }
                LazyVerticalGrid(
                    columns = GridCells.Fixed(3), contentPadding = PaddingValues(8.dp),
                    verticalArrangement = Arrangement.spacedBy(spacing),
                    horizontalArrangement = Arrangement.spacedBy(spacing),
                ) {
                    itemsIndexed(items, key = { _, item -> item.playbackId }) { index, item ->
                        TvHomeShelfCard(baseUrl, item, true, if (index == 0) Modifier.focusRequester(focus) else Modifier) {
                            onClick(item)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TvPosterMoreCard(label: String, onClick: () -> Unit) {
    Row(
        Modifier.tvFocusableScaleOnly(focusedScale = 1.08f, ownsFocus = false).clickable(onClick = onClick).padding(vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, color = AppChrome.TextSecondary, fontSize = 13.sp)
        Icon(Icons.Filled.ChevronRight, null, Modifier.size(18.dp), tint = AppChrome.TextSecondary)
    }
}

@Composable
private fun TvHomeShelfCard(
    baseUrl: String,
    item: TvHomeShelfItemUiModel,
    wide: Boolean,
    modifier: Modifier,
    onClick: () -> Unit,
) {
    val image = if (wide) movieBackdrop(baseUrl, item) else resolveTvArtworkUrl(baseUrl, item.posterUrl)
    var focused by remember { mutableStateOf(false) }
    Column(modifier.onFocusChanged { focused = it.hasFocus }
        .tvFocusableScaleOnly(focusedScale = TvFocusSafeSpec.posterFocusedScale, ownsFocus = false).clickable(onClick = onClick)) {
        Box(
            Modifier.fillMaxWidth().aspectRatio(if (wide) 16f / 9f else 2f / 3f)
                .then(if (focused) Modifier.border(2.dp, AppChrome.Accent, AppChrome.SurfaceShape) else Modifier)
                .clip(AppChrome.SurfaceShape).background(tvPosterBrush(item.title.hashCode())),
        ) {
            Icon(Icons.Filled.Tv, null, Modifier.align(Alignment.Center).size(28.dp), tint = AppChrome.TextMuted)
            if (!image.isNullOrBlank()) {
                AsyncImage(model = image, contentDescription = null, modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Crop)
            }
            if (item.progressPercent > 0) {
                Box(Modifier.align(Alignment.BottomStart).padding(8.dp).fillMaxWidth().height(3.dp)
                    .background(AppChrome.TextPrimary.copy(alpha = .36f), AppChrome.PillShape)) {
                    Spacer(Modifier.fillMaxHeight().fillMaxWidth(item.progressPercent.coerceIn(0, 100) / 100f)
                        .background(AppChrome.ActionGradient, AppChrome.PillShape))
                }
            }
        }
        Row(Modifier.padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(item.title, color = if (focused) AppChrome.Accent else AppChrome.TextPrimary,
                fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f))
            if (wide) Text(item.episodeLabel ?: item.progressLabel, fontSize = 10.sp,
                color = AppChrome.TextMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun TvPosterArtwork(
    title: String,
    baseUrl: String,
    posterUrl: String?,
    posterSeed: Int,
    width: androidx.compose.ui.unit.Dp,
    iconSize: androidx.compose.ui.unit.Dp,
) {
    val resolvedPosterUrl = resolveTvArtworkUrl(baseUrl, posterUrl)
    if (!resolvedPosterUrl.isNullOrBlank()) {
        AsyncImage(
            model = resolvedPosterUrl,
            contentDescription = title,
            modifier = Modifier
                .width(width)
                .aspectRatio(2f / 3f)
                .clip(AppChrome.SurfaceShape),
            contentScale = ContentScale.Crop,
        )
        return
    }
    Box(
        modifier = Modifier
            .width(width)
            .aspectRatio(2f / 3f)
            .clip(AppChrome.SurfaceShape)
            .background(tvPosterBrush(posterSeed)),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = Icons.Filled.Tv,
            contentDescription = null,
            tint = AppChrome.TextMuted,
            modifier = Modifier.size(iconSize),
        )
    }
}

private fun tvPosterBrush(seed: Int): Brush {
    return when (seed % 5) {
        0 -> Brush.verticalGradient(listOf(Color(0xFF194557), AppChrome.CanvasRaised))
        1 -> Brush.verticalGradient(listOf(Color(0xFF21324C), AppChrome.Canvas))
        2 -> Brush.verticalGradient(listOf(Color(0xFF253953), AppChrome.CanvasRaised))
        3 -> Brush.verticalGradient(listOf(Color(0xFF243E44), AppChrome.Canvas))
        else -> Brush.verticalGradient(listOf(Color(0xFF21314D), AppChrome.CanvasRaised))
    }
}

private fun resolveTvArtworkUrl(baseUrl: String, rawUrl: String?): String? {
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

private fun tvTypeLabel(type: String): String = when (type) {
    "movie" -> "电影"
    "av" -> "18+"
    else -> type.ifBlank { "长视频" }
}

internal enum class TvCatalogInitialFocusTarget {
    FEATURED,
    CONTINUE_WATCHING,
    MOVIE_ITEM,
    AV_ITEM,
    SEARCH,
    MENU,
}

internal fun resolveTvCatalogInitialFocusTarget(
    hasFeaturedContent: Boolean,
    hasContinueWatching: Boolean,
    movieCount: Int,
    avCount: Int,
): TvCatalogInitialFocusTarget {
    if (hasFeaturedContent) {
        return TvCatalogInitialFocusTarget.FEATURED
    }
    if (hasContinueWatching) {
        return TvCatalogInitialFocusTarget.CONTINUE_WATCHING
    }
    if (movieCount > 0) {
        return TvCatalogInitialFocusTarget.MOVIE_ITEM
    }
    if (avCount > 0) {
        return TvCatalogInitialFocusTarget.AV_ITEM
    }
    return TvCatalogInitialFocusTarget.MENU
}
