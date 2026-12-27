package com.chee.videos.feature.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvDetailGlassPanel
import com.chee.videos.core.ui.TvDetailPanelTokens
import com.chee.videos.core.ui.TvErrorState
import com.chee.videos.core.ui.TvIconActionButton
import com.chee.videos.core.ui.TvInlineLoadingState
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.feature.detail.DetailViewModel

private val TvLongFormBackdropScrimBrush = Brush.verticalGradient(
    colors = listOf(
        AppChrome.Canvas.copy(alpha = 0.40f),
        AppChrome.Canvas.copy(alpha = 0.72f),
        AppChrome.Canvas.copy(alpha = 0.92f),
    ),
)
private val TvLongFormBackdropFallbackBrush = Brush.horizontalGradient(
    colors = listOf(AppChrome.SurfaceStrong, AppChrome.Canvas),
)
private val TvLongFormActorFallbackColor = AppChrome.SurfaceStrong

@Composable
internal fun TvLongFormDetailScreen(
    returnedProgress: TvWatchProgress? = null,
    onRelated: (String) -> Unit = {},
    onBack: () -> Unit,
    onPlay: (String, String, Boolean) -> Unit,
    viewModel: DetailViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val playFocusRequester = remember { FocusRequester() }
    var initialFocusRequested by remember { mutableStateOf(false) }

    when {
        uiState.loading && uiState.detail == null -> {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(AppChrome.PageGradient)
                    .statusBarsPadding(),
            ) {
                TvPageLoadingState(message = "正在加载详情")
            }
        }

        uiState.detail == null -> {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(AppChrome.PageGradient)
                    .statusBarsPadding(),
            ) {
                TvErrorState(
                    message = uiState.errorMessage ?: "详情加载失败",
                    onAction = viewModel::load,
                )
            }
        }

        else -> {
            val detail = uiState.detail!!
            val hero = remember(uiState.baseUrl, uiState.videoType, detail) {
                buildTvLongFormDetailHero(
                    baseUrl = uiState.baseUrl,
                    detail = detail,
                    videoType = uiState.videoType,
                )
            }
            val canPlay = resolveTvLongFormPlayUrl(
                baseUrl = uiState.baseUrl,
                detail = detail,
                preferredPlaybackProfile = uiState.preferredPlaybackProfile,
            ) != null

            LaunchedTvInitialFocus(detail.id, uiState.loading) {
                if (!initialFocusRequested && !uiState.loading) {
                    if (playFocusRequester.tryRequestFocus()) {
                        initialFocusRequested = true
                    }
                }
            }

            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(AppChrome.PageGradient),
            ) {
                val context = androidx.compose.ui.platform.LocalContext.current
                val cover = remember(detail, uiState.baseUrl, uiState.accessToken) {
                    detail.av?.get("cover")?.takeIf { it.startsWith("/api/v1/videos/${detail.id}/av-images/") }?.let {
                        coil.request.ImageRequest.Builder(context).data(resolveTvResourceUrl(uiState.baseUrl, it))
                            .addHeader("Authorization", "Bearer ${uiState.accessToken}").build()
                    }
                }
                val movie = normalizeTvLongFormVideoType(uiState.videoType) == "movie"
                val progress = if (movie) {
                    returnedProgress ?: TvWatchProgress(detail.userState.watchSeconds, detail.duration)
                } else null
                TvLongFormDetailBackground(hero = hero, cover = cover)
                if (movie) {
                    TvDetailBackdropShade()
                } else {
                    Box(Modifier.matchParentSize().background(TvLongFormBackdropScrimBrush))
                }

                TvIconActionButton(
                    icon = Icons.AutoMirrored.Filled.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                    modifier = Modifier
                        .align(Alignment.TopStart)
                        .statusBarsPadding()
                        .padding(start = if (movie) 40.dp else 28.dp, top = 28.dp),
                    size = if (movie) 40.dp else 52.dp,
                    iconSize = 24.dp,
                    containerColor = AppChrome.Surface.copy(alpha = 0.78f),
                    contentColor = AppChrome.TextPrimary,
                    focusedScale = 1.08f,
                )

                val information: @Composable () -> Unit = {
                    Column(
                        modifier = if (movie) {
                            Modifier.fillMaxSize().statusBarsPadding().padding(top = 68.dp)
                                .verticalScroll(rememberScrollState())
                                .padding(start = 40.dp, end = 40.dp, top = 20.dp, bottom = 28.dp)
                        } else {
                            Modifier.fillMaxWidth().padding(
                                horizontal = TvDetailPanelTokens.ContentPaddingHorizontalDp,
                                vertical = TvDetailPanelTokens.ContentPaddingVerticalDp,
                            )
                        },
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Text(
                            text = if (movie && hero.metaLine.isNotBlank()) "${hero.eyebrow}   ·   ${hero.metaLine}" else hero.eyebrow,
                            color = if (movie) AppChrome.Accent else AppChrome.AccentCyan,
                            style = if (movie) MaterialTheme.typography.titleSmall else MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = hero.title,
                            color = AppChrome.TextPrimary,
                            modifier = if (movie) Modifier.fillMaxWidth(.76f) else Modifier,
                            style = if (movie) MaterialTheme.typography.headlineLarge.copy(fontSize = 32.sp, lineHeight = 40.sp)
                                else MaterialTheme.typography.headlineLarge,
                            fontWeight = FontWeight.Bold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (!movie && hero.metaLine.isNotBlank()) {
                            Text(
                                text = hero.metaLine, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                color = AppChrome.TextSecondary,
                                style = MaterialTheme.typography.titleMedium,
                            )
                        }
                        Text(
                            text = hero.summary,
                            modifier = if (movie) Modifier.fillMaxWidth(.72f) else Modifier,
                            color = if (movie) AppChrome.TextSecondary else AppChrome.TextMuted,
                            style = MaterialTheme.typography.bodyLarge,
                            maxLines = 3,
                            overflow = TextOverflow.Ellipsis,
                        )
                        if (!movie && hero.actors.isNotEmpty()) {
                            TvLongFormActorRow(actors = hero.actors)
                        }
                        if (uiState.refreshing) {
                            TvInlineLoadingState(
                                message = "正在更新详情",
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        if (!uiState.errorMessage.isNullOrBlank()) {
                            TvLongFormInlineError(
                                message = uiState.errorMessage.orEmpty(),
                                onAction = viewModel::load,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        if (canPlay && progress != null) TvWatchStatus(progress)
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            if (canPlay && progress != null) {
                                TvWatchActions(progress, playFocusRequester) { restart ->
                                    onPlay(detail.id, uiState.videoType, restart)
                                }
                            } else {
                                val hasResume = canPlay && shouldOfferTvLongFormContinuePlayback(
                                    watchSeconds = detail.userState.watchSeconds,
                                    durationSeconds = detail.duration,
                                )
                                TvActionButton(
                                    text = if (!canPlay) "暂无片源" else if (hasResume) "继续播放" else hero.primaryActionLabel,
                                    icon = Icons.Filled.PlayArrow,
                                    modifier = Modifier.focusRequester(playFocusRequester),
                                    enabled = canPlay,
                                    onClick = { if (canPlay) onPlay(detail.id, uiState.videoType, false) },
                                )
                                if (hasResume) {
                                    TvActionButton(
                                        text = "从头播放",
                                        icon = Icons.Filled.Refresh,
                                        tone = TvActionButtonTone.Secondary,
                                        onClick = { onPlay(detail.id, uiState.videoType, true) },
                                    )
                                }
                            }
                            TvActionButton(
                                text = hero.secondaryActionLabel,
                                icon = Icons.Filled.Star,
                                tone = TvActionButtonTone.Secondary,
                                onClick = { viewModel.toggleFavorite() },
                            )
                            AvExtras(detail, uiState.baseUrl, uiState.accessToken, onRelated)
                        }
                        if (movie && hero.actors.isNotEmpty()) {
                            TvLongFormActorRow(actors = hero.actors)
                        }
                    }
                }
                if (movie) {
                    information()
                } else {
                    TvDetailGlassPanel(modifier = Modifier.align(Alignment.BottomCenter), content = information)
                }
            }
        }
    }
}

@Composable
internal fun TvWatchActions(
    progress: TvWatchProgress,
    primaryFocus: FocusRequester,
    onPlay: (fromBeginning: Boolean) -> Unit,
) {
    TvActionButton(
        text = progress.primaryLabel,
        icon = if (progress.restartByDefault) Icons.Filled.Refresh else Icons.Filled.PlayArrow,
        modifier = Modifier.focusRequester(primaryFocus),
        onClick = { onPlay(progress.restartByDefault) },
    )
    if (progress.offerContinueAtEnd) {
        TvActionButton(
            text = "继续观看",
            icon = Icons.Filled.PlayArrow,
            tone = TvActionButtonTone.Secondary,
            onClick = { onPlay(false) },
        )
    }
}

@Composable
internal fun TvWatchStatus(progress: TvWatchProgress, episode: String? = null) {
    val label = listOfNotNull(episode, progress.statusText).joinToString("   ·   ")
    if (label.isEmpty()) return
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            text = label,
            color = if (progress.restartByDefault) AppChrome.Accent else AppChrome.TextSecondary,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
        )
        if (progress.durationSeconds > 0 && progress.statusText != null) {
            val fraction = (progress.watchSeconds.toFloat() / progress.durationSeconds).coerceIn(0f, 1f)
            Box(Modifier.width(280.dp).height(4.dp).background(AppChrome.Divider, AppChrome.PillShape)) {
                Box(Modifier.fillMaxWidth(fraction).height(4.dp).background(AppChrome.Accent, AppChrome.PillShape))
            }
        }
    }
}

@Composable
private fun TvLongFormInlineError(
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
                    .tvFocusableScaleOnly(focusedScale = 1.04f)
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
private fun TvLongFormDetailBackground(hero: TvLongFormDetailHeroUiModel, cover: coil.request.ImageRequest?) {
    if (cover != null || !hero.backdropUrl.isNullOrBlank()) {
        Box(modifier = Modifier.fillMaxSize()) {
            AsyncImage(
                model = cover ?: hero.backdropUrl,
                contentDescription = hero.title,
                modifier = Modifier
                    .fillMaxSize()
                    .then(if (cover == null && hero.usesPosterAsBackdropFallback) Modifier.blur(22.dp) else Modifier),
                contentScale = ContentScale.Crop,
            )
            if (cover == null && hero.usesPosterAsBackdropFallback) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(AppChrome.Canvas.copy(alpha = 0.66f)),
                )
            }
        }
        return
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(TvLongFormBackdropFallbackBrush),
    )
}

@Composable
private fun TvLongFormActorRow(actors: List<TvLongFormDetailActorUiModel>) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            text = "演员",
            color = AppChrome.TextPrimary,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
        )
        LazyRow(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            // 补 key：演员名在展示层已去重（distinctBy lowercase），带 index 双保险防重复 key 崩溃
            itemsIndexed(actors, key = { index, actor -> "actor-$index-${actor.name}" }) { _, actor ->
                TvLongFormActorAvatar(actor = actor)
            }
        }
    }
}

@Composable
private fun TvLongFormActorAvatar(actor: TvLongFormDetailActorUiModel) {
    Column(
        modifier = Modifier.width(74.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(
            modifier = Modifier
                .size(58.dp)
                .clip(CircleShape)
                .background(TvLongFormActorFallbackColor),
            contentAlignment = Alignment.Center,
        ) {
            if (actor.hasAvatar) {
                AsyncImage(
                    model = actor.avatarUrl,
                    contentDescription = actor.name,
                    modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Crop,
                )
            }
            if (!actor.hasAvatar) {
                Text(
                    text = actor.name.take(1),
                    color = AppChrome.TextPrimary,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
        Text(
            text = actor.name,
            color = AppChrome.TextSecondary,
            style = MaterialTheme.typography.labelSmall,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
