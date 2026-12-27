package com.chee.videos.feature.tv

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.VideoLibrary
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.TvFocusMotionTokens
import com.chee.videos.core.ui.TvFocusSafeSpec
import com.chee.videos.core.ui.TvLayoutSpec
import com.chee.videos.core.ui.TvEmptyState
import com.chee.videos.core.ui.TvErrorState
import com.chee.videos.core.ui.TvIconActionButton
import com.chee.videos.core.ui.TvInlineLoadingState
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.ui.tvStaggerEntry
import com.chee.videos.core.util.MovieDirectoryKind
import kotlinx.coroutines.flow.distinctUntilChanged

private val tvPosterWallFocusSafeSpace = TvFocusSafeSpec.posterFocusSafeSpaceDp.dp
private val TvPosterWallCardShape = AppChrome.SurfaceShape
private val TvPosterWallPlaceholderBrush = Brush.verticalGradient(
    colors = listOf(AppChrome.SurfaceStrong, AppChrome.Canvas),
)
// D-轻：标题融进海报底部渐变遮罩。遮罩盖卡片底部约 45%，自上而下由透明渐到接近不透明，
// 保证两行标题（尤其上行）都有足够深的底色，再叠加文字阴影兜底，替代旧的独立深色标题色块。
private val TvPosterWallTitleScrimBrush = Brush.verticalGradient(
    colors = listOf(
        Color.Transparent,
        AppChrome.Canvas.copy(alpha = 0.55f),
        AppChrome.Canvas.copy(alpha = 0.88f),
    ),
)

internal object TvPosterWallFocusLayoutSpec {
    const val gridColumnCount: Int = 6
    const val gridHorizontalPaddingDp: Float = 24f
    const val gridTopPaddingDp: Float = 26f
    const val gridBottomPaddingDp: Float = TvLayoutSpec.scrollBottomSafePaddingDp
    // 卡片本身已带 8dp 焦点安全外容器，网格 gutter 维持 8dp 即可把可见卡缝收紧到约 24dp。
    const val gridItemSpacingDp: Float = 8f
    // 海报墙想要比首页/目录页更醒目的聚焦放大，但 TvFocusSafeSpec.posterFocusedScale 是首页/目录页共用的
    // 共享 token（恒 1.04f），改它会连带改其它页面。海报墙专属的 1.08f 收口在这里，显式传给卡片。
    const val posterWallFocusedScale: Float = 1.08f
    // 海报墙是 [[TV 焦点反馈只缩放]] 全仓口径的允许例外：聚焦时叠加一道中性（黑色）落影抬升，
    // 让卡片从网格里「浮」起来。仅海报墙本地内联，不抽共享修饰器、不动 tvFocusableScaleOnly。
    const val posterWallFocusedShadowElevationDp: Float = 10f
    const val posterCardsUseFocusSafeContainer: Boolean = true
}

@Composable
fun TvPosterWallScreen(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    onNavigate: (String) -> Unit,
    viewModel: TvPosterWallViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val gridState = rememberLazyGridState()
    val firstItemFocusRequester = remember { FocusRequester() }
    val refreshFocusRequester = remember { FocusRequester() }
    val collectionsFocusRequester = remember { FocusRequester() }
    var returnToCollections by rememberSaveable { mutableStateOf(false) }
    var lastFocusedItemId by rememberSaveable { mutableStateOf<String?>(null) }
    var initialFocusRequested by remember { mutableStateOf(false) }
    val wallSpec = resolveTvCatalogWallSpec(uiState.kind, uiState.title)
    val focusTargetIndex = remember(uiState.items, lastFocusedItemId) {
        resolveTvPosterWallRestoreIndex(uiState.items.map { it.id }, lastFocusedItemId)
    }
    val focusTargetId = uiState.items.getOrNull(focusTargetIndex)?.id

    LaunchedTvInitialFocus(uiState.items.firstOrNull()?.id, uiState.page, uiState.loading, uiState.refreshing) {
        if (!initialFocusRequested && !uiState.loading) {
            if (returnToCollections || (wallSpec.showMovieCollections && uiState.items.isEmpty())) {
                initialFocusRequested = collectionsFocusRequester.tryRequestFocus()
                returnToCollections = false
            } else if (uiState.items.isEmpty()) {
                initialFocusRequested = refreshFocusRequester.tryRequestFocus()
            }
        }
        if (!initialFocusRequested && uiState.items.isNotEmpty() && !uiState.loading && !uiState.refreshing) {
            // 返回时目标可能尚未进入可见组合，先定位网格再等待一帧请求焦点。
            val headerCount = if (!uiState.errorMessage.isNullOrBlank()) 1 else 0
            gridState.scrollToItem(focusTargetIndex + headerCount)
            androidx.compose.runtime.withFrameNanos { }
            if (firstItemFocusRequester.tryRequestFocus()) {
                initialFocusRequested = true
            }
        }
    }

    LaunchedEffect(gridState, uiState.items.size, uiState.loading, uiState.loadingMore, uiState.refreshing) {
        snapshotFlow { gridState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: -1 }
            .distinctUntilChanged()
            .collect { viewModel.loadMoreIfNeeded(it) }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(AppChrome.PageGradient)
            .statusBarsPadding(),
    ) {
        TvPosterWallTopBar(
            spec = wallSpec,
            totalCount = uiState.totalCount,
            collectionsFocusRequester = collectionsFocusRequester,
            onCollections = {
                returnToCollections = true
                onNavigate(buildTvCatalogWallRoute(MovieDirectoryKind))
            },
            sortBy = uiState.sortBy,
            sortOrder = uiState.sortOrder,
            onBack = onBack,
            onRefresh = viewModel::refresh,
            onChangeSort = viewModel::changeSort,
            refreshFocusRequester = refreshFocusRequester,
        )

        when {
            uiState.loading && uiState.items.isEmpty() -> {
                TvPageLoadingState(message = "正在加载${wallSpec.title}")
            }

            !uiState.errorMessage.isNullOrBlank() && uiState.items.isEmpty() -> {
                TvErrorState(
                    message = uiState.errorMessage.orEmpty(),
                    onAction = viewModel::refresh,
                )
            }

            uiState.items.isEmpty() -> {
                TvEmptyState(
                    title = wallSpec.title,
                    message = when {
                        wallSpec.movieDirectory -> "暂无可播放的电影合集"
                        wallSpec.movieMembers -> "此合集暂无可播放的电影"
                        else -> "暂无可用内容"
                    },
                    actionLabel = "刷新",
                    onAction = viewModel::refresh,
                )
            }

            // 网格内边距提供可滚动空间，焦点滚动也要为放大的海报、标题和阴影留出这段空间。
            else -> WithTvFocusInset(
                inset = TvPosterWallFocusLayoutSpec.gridTopPaddingDp.dp,
                endInset = TvPosterWallFocusLayoutSpec.gridBottomPaddingDp.dp,
            ) {
                LazyVerticalGrid(
                    state = gridState,
                    columns = GridCells.Fixed(TvPosterWallFocusLayoutSpec.gridColumnCount),
                    contentPadding = PaddingValues(
                        start = TvPosterWallFocusLayoutSpec.gridHorizontalPaddingDp.dp,
                        end = TvPosterWallFocusLayoutSpec.gridHorizontalPaddingDp.dp,
                        top = TvPosterWallFocusLayoutSpec.gridTopPaddingDp.dp,
                        bottom = TvPosterWallFocusLayoutSpec.gridBottomPaddingDp.dp,
                    ),
                    horizontalArrangement = Arrangement.spacedBy(TvPosterWallFocusLayoutSpec.gridItemSpacingDp.dp),
                    verticalArrangement = Arrangement.spacedBy(TvPosterWallFocusLayoutSpec.gridItemSpacingDp.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    if (uiState.refreshing) {
                        item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
                            TvInlineLoadingState(
                                message = "正在更新${wallSpec.title}",
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 8.dp),
                            )
                        }
                    }
                    if (!uiState.errorMessage.isNullOrBlank()) {
                        item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
                            TvPosterWallInlineError(
                                message = uiState.errorMessage.orEmpty(),
                                onAction = viewModel::refresh,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 8.dp),
                            )
                        }
                    }
                    itemsIndexed(
                        uiState.items,
                        key = { _, item -> item.id },
                        // N 张海报卡显式同型，避免与 refreshing/error/loadingMore 头尾项混用组合槽
                        contentType = { _, _ -> "poster" },
                    ) { index, item ->
                        val focusModifier = if (focusTargetId == item.id) {
                            Modifier.focusRequester(firstItemFocusRequester)
                        } else {
                            Modifier
                        }
                        TvPosterWallCard(
                            baseUrl = baseUrl,
                            accessToken = accessToken,
                            item = item,
                            modifier = focusModifier
                                .onFocusChanged { if (it.hasFocus) lastFocusedItemId = item.id }
                                .tvStaggerEntry(index = index),
                            onClick = { onNavigate(item.posterWallRoute()) },
                        )
                    }
                    if (uiState.loadingMore) {
                        item(span = { androidx.compose.foundation.lazy.grid.GridItemSpan(maxLineSpan) }) {
                            TvInlineLoadingState(
                                message = "正在加载更多",
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 8.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun TvPosterWallInlineError(
    message: String,
    onAction: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
        modifier = modifier,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = Icons.Filled.Warning,
                contentDescription = null,
                tint = AppChrome.Error,
                modifier = Modifier.size(20.dp),
            )
            Text(
                text = message,
                color = AppChrome.TextSecondary,
                style = MaterialTheme.typography.bodyMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            Surface(
                color = AppChrome.SurfaceStrong,
                shape = AppChrome.PillShape,
                modifier = Modifier
                    .tvFocusableScaleOnly(focusedScale = 1.04f, ownsFocus = false)
                    .clickable(onClick = onAction),
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Filled.Refresh,
                        contentDescription = null,
                        tint = AppChrome.TextPrimary,
                        modifier = Modifier.size(16.dp),
                    )
                    Text(
                        text = "刷新",
                        color = AppChrome.TextPrimary,
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
    }
}

@Composable
private fun TvPosterWallTopBar(
    spec: TvCatalogWallSpec,
    totalCount: Int,
    collectionsFocusRequester: FocusRequester,
    onCollections: () -> Unit,
    sortBy: String,
    sortOrder: String,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onChangeSort: (String, String) -> Unit,
    refreshFocusRequester: FocusRequester,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        TvIconActionButton(
            icon = Icons.AutoMirrored.Filled.ArrowBack,
            contentDescription = "返回",
            onClick = onBack,
            shape = AppChrome.SurfaceShape,
            containerColor = AppChrome.SurfaceElevated,
            contentColor = AppChrome.TextPrimary,
        )
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = spec.title,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = when {
                    spec.movieDirectory && totalCount > 0 -> "共 $totalCount 个合集"
                    spec.movieMembers -> "电影合集 · $totalCount 部电影"
                    spec.showMovieCollections && totalCount > 0 -> "共 $totalCount 部电影"
                    else -> spec.subtitle
                },
                color = AppChrome.TextMuted,
                style = MaterialTheme.typography.bodySmall,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (spec.showMovieCollections) {
            TvActionButton(
                text = "电影合集",
                icon = Icons.Filled.VideoLibrary,
                modifier = Modifier.focusRequester(collectionsFocusRequester),
                onClick = onCollections,
            )
        }
        if (!spec.movieDirectory) {
            TvActionButton(
                text = tvPosterWallSortByLabel(sortBy),
                tone = TvActionButtonTone.Secondary,
                onClick = { onChangeSort(if (sortBy == "added") "release" else "added", sortOrder) },
            )
            TvActionButton(
                text = tvPosterWallSortOrderLabel(sortOrder),
                tone = TvActionButtonTone.Secondary,
                onClick = { onChangeSort(sortBy, if (sortOrder == "desc") "asc" else "desc") },
            )
        }
        Surface(
            color = AppChrome.SurfaceElevated,
            shape = AppChrome.PillShape,
            modifier = Modifier
                .focusRequester(refreshFocusRequester)
                .tvFocusableScaleOnly(focusedScale = 1.04f, ownsFocus = false)
                .clickable(onClick = onRefresh),
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Filled.Refresh, contentDescription = null, tint = AppChrome.TextPrimary, modifier = Modifier.size(18.dp))
                Text(
                    text = "刷新",
                    color = AppChrome.TextPrimary,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                )
            }
        }
    }
}


internal fun tvPosterWallSortByLabel(sortBy: String): String {
    return when (sortBy) {
        "release" -> "发售时间"
        else -> "添加时间"
    }
}

internal fun tvPosterWallSortOrderLabel(sortOrder: String): String {
    return when (sortOrder) {
        "asc" -> "正序"
        else -> "倒序"
    }
}

@Composable
private fun TvPosterWallCard(
    baseUrl: String,
    accessToken: String,
    item: TvCatalogWallItemUiModel,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val cardContent = buildTvPosterWallCardContent(baseUrl, item)
    // 海报墙例外：聚焦时叠加中性（黑色）落影抬升。elevation 跟随焦点动画，非聚焦时归零。
    var isCardFocused by remember { mutableStateOf(false) }
    val shadowElevation by animateDpAsState(
        targetValue = if (isCardFocused) TvPosterWallFocusLayoutSpec.posterWallFocusedShadowElevationDp.dp else 0.dp,
        animationSpec = spring(
            dampingRatio = TvFocusMotionTokens.ScaleDampingRatio,
            stiffness = TvFocusMotionTokens.ScaleStiffness,
        ),
        label = "tvPosterWallCardShadow",
    )
    Surface(
        color = Color.Transparent,
        shape = TvPosterWallCardShape,
        border = if (isCardFocused) androidx.compose.foundation.BorderStroke(2.dp, AppChrome.Accent) else null,
        modifier = modifier
            .padding(tvPosterWallFocusSafeSpace)
            .onFocusChanged { state -> isCardFocused = state.isFocused || state.hasFocus }
            .tvFocusableScaleOnly(focusedScale = TvPosterWallFocusLayoutSpec.posterWallFocusedScale, ownsFocus = false)
            .shadow(
                elevation = shadowElevation,
                shape = TvPosterWallCardShape,
                clip = false,
                ambientColor = Color.Black,
                spotColor = Color.Black,
            )
            .clickable(onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(9f / 16f)
                .clip(TvPosterWallCardShape)
                .background(TvPosterWallPlaceholderBrush),
            contentAlignment = Alignment.Center,
        ) {
            if (!cardContent.showPosterPlaceholder) {
                val context = LocalContext.current
                val poster = remember(context, item, baseUrl, accessToken) {
                    if (item.usesPrivateMovieCover()) {
                        ImageRequest.Builder(context).data(cardContent.posterUrl)
                            .addHeader("Authorization", "Bearer $accessToken").build()
                    } else cardContent.posterUrl
                }
                AsyncImage(
                    model = poster,
                    contentDescription = "${cardContent.title} 海报",
                    modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Crop,
                )
            } else {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    Icon(
                        imageVector = Icons.Filled.Tv,
                        contentDescription = null,
                        tint = AppChrome.TextMuted,
                        modifier = Modifier.size(30.dp),
                    )
                    Text(
                        text = "暂无海报",
                        color = AppChrome.TextMuted,
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
            if (item.type == "movie_collection") {
                Text(
                    text = "${item.videoCount} 部",
                    color = AppChrome.TextPrimary,
                    style = MaterialTheme.typography.labelMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.align(Alignment.TopEnd).padding(8.dp)
                        .background(AppChrome.Canvas.copy(alpha = .85f), AppChrome.PillShape)
                        .padding(horizontal = 8.dp, vertical = 4.dp),
                )
            }
            // 底部渐变遮罩 + 标题压在遮罩之上，消除独立标题色块的「胶布感」。
            // 占位卡（无海报）的「暂无海报」图标+标签由外层 Box 的 contentAlignment=Center 居中，
            // 标题压在底部遮罩上，两者空间分离、不堆叠；占位卡同样保留标题，避免无海报时无法识别条目。
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight(0.55f)
                    .align(Alignment.BottomCenter)
                    .background(TvPosterWallTitleScrimBrush),
            )
            Text(
                text = cardContent.title,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleSmall.copy(
                    shadow = Shadow(
                        color = AppChrome.Canvas.copy(alpha = 0.9f),
                        offset = Offset(0f, 1f),
                        blurRadius = 4f,
                    ),
                ),
                fontWeight = FontWeight.Bold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .fillMaxWidth()
                    .padding(horizontal = 8.dp, vertical = 8.dp),
            )
        }
    }
}

internal fun TvCatalogWallItemUiModel.usesPrivateMovieCover(): Boolean =
    type == "movie_collection" && posterUrl?.substringBefore('?') == "/api/v1/movie-collections/$id/cover"

internal data class TvPosterWallCardContent(
    val posterUrl: String?,
    val title: String,
    val showDescription: Boolean,
    val showPosterPlaceholder: Boolean,
)

internal fun buildTvPosterWallCardContent(
    baseUrl: String,
    item: TvCatalogWallItemUiModel,
): TvPosterWallCardContent {
    val posterUrl = resolveTvResourceUrl(baseUrl, item.posterUrl)
    return TvPosterWallCardContent(
        posterUrl = posterUrl,
        title = item.title,
        showDescription = false,
        showPosterPlaceholder = posterUrl.isNullOrBlank(),
    )
}
