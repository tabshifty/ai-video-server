package com.chee.videos.feature.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import coil.compose.SubcomposeAsyncImage
import com.chee.videos.core.model.TvDramaDetail
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.TvIconActionButton
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.util.UrlBuilder
import kotlinx.coroutines.delay

@Composable
fun TvDramaCatalog(
    baseUrl: String,
    contentFocusRequester: FocusRequester,
    menuFocusRequester: FocusRequester,
    onPlay: (String, String?) -> Unit,
    viewModel: TvDramaCatalogViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val grid = rememberLazyGridState()
    var selectedId by rememberSaveable { mutableStateOf("") }
    var restored by remember { mutableStateOf(false) }
    val targetId = selectedId.takeIf { id -> state.items.any { it.id == id } } ?: state.items.firstOrNull()?.id
    LaunchedTvInitialFocus(targetId, state.items.size, restored) {
        if (!restored) {
            val index = state.items.indexOfFirst { it.id == targetId }
            if (index >= 0) {
                if (grid.layoutInfo.visibleItemsInfo.none { it.key == targetId }) grid.scrollToItem(index)
                repeat(3) {
                    withFrameNanos { }
                    if (contentFocusRequester.tryRequestFocus()) {
                        restored = true
                        return@LaunchedTvInitialFocus
                    }
                }
            }
        }
    }
    LaunchedEffect(state.items) {
        if (selectedId.isNotBlank() && state.items.none { it.id == selectedId }) {
            selectedId = ""
            restored = false
            grid.scrollToItem(0)
        }
    }
    val current = state.items.firstOrNull { it.id == targetId }
    var detail by remember(current?.id) { mutableStateOf<TvDramaDetail?>(null) }
    var choosing by remember(current?.id) { mutableStateOf(false) }
    val playFocus = remember { FocusRequester() }
    val episodeFocus = remember { FocusRequester() }
    LaunchedEffect(current?.id, baseUrl) {
        if (current != null) {
            delay(230)
            detail = viewModel.preview(current.id)
        }
    }
    BoxWithConstraints(Modifier.fillMaxSize().background(AppChrome.Canvas)) {
        val inset = maxWidth * .05f
        val heroHeight = (maxHeight * .5f).coerceAtLeast(232.dp)
        if (current == null) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                when {
                    state.loading -> CircularProgressIndicator()
                    state.error != null -> TvActionButton("加载失败，重试", viewModel::loadMore, Modifier.focusRequester(contentFocusRequester))
                    else -> TvActionButton("暂无可播放的短剧，刷新", viewModel::refresh, Modifier.focusRequester(contentFocusRequester))
                }
            }
        } else {
            val info = detail
            val resume = info?.episodes?.firstOrNull { it.videoId == info.resumeVideoId }
            val previewImage = resume?.thumbnailUrl?.ifBlank { null } ?: current.coverUrl
            Box(Modifier.fillMaxWidth().height(heroHeight + 32.dp)) {
                AsyncImage(dramaImageUrl(baseUrl, previewImage), null,
                    Modifier.align(Alignment.CenterEnd).fillMaxHeight().fillMaxWidth(.65f), contentScale = ContentScale.Crop)
                Box(Modifier.matchParentSize()
                    .background(Brush.horizontalGradient(.35f to AppChrome.Canvas, .53f to AppChrome.Canvas.copy(.68f), .9f to Color.Transparent))
                    .background(Brush.verticalGradient(0f to AppChrome.Canvas.copy(.72f), .38f to Color.Transparent,
                        .64f to Color.Transparent, 1f to AppChrome.Canvas)))
            }
            Column(Modifier.fillMaxSize()) {
                Column(Modifier.fillMaxWidth().height(heroHeight).padding(start = inset, top = TvHeaderHeight),
                    verticalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterVertically)) {
                    Text("短剧精选", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = AppChrome.Accent)
                    Text(current.title, color = AppChrome.TextPrimary, fontSize = 35.sp, fontWeight = FontWeight.Bold,
                        maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.fillMaxWidth(.63f))
                    val episodes = info?.episodes.orEmpty()
                    val episodeInfo = buildList {
                        if (episodes.isNotEmpty()) add("共 ${episodes.size} 集")
                        resume?.title?.takeIf { it.isNotBlank() }?.let(::add)
                        if (info != null && info.resumeSeconds > 0) add("已看 ${formatTvLongFormTime(info.resumeSeconds * 1000L)}")
                    }
                    Text(episodeInfo.joinToString("   ·   "), Modifier.fillMaxWidth(.57f), fontSize = 14.sp,
                        color = AppChrome.TextSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Row(Modifier.padding(top = 5.dp).focusProperties { up = menuFocusRequester; down = contentFocusRequester },
                        horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        TvActionButton(if (resume == null) "立即播放" else "继续第 ${resume.episodeNo} 集",
                            { onPlay(current.id, null) }, Modifier.focusRequester(playFocus), icon = Icons.Filled.PlayArrow)
                        if (episodes.isNotEmpty()) TvActionButton("选集", { choosing = true },
                            Modifier.focusRequester(episodeFocus), TvActionButtonTone.Secondary, Icons.Filled.GridView)
                        TvIconActionButton(Icons.Filled.Refresh, "刷新", viewModel::refresh)
                    }
                }
                Text("短剧剧场", fontSize = 18.sp, color = AppChrome.TextPrimary, fontWeight = FontWeight.Bold,
                    modifier = Modifier.padding(start = inset, bottom = 4.dp))
                LazyVerticalGrid(columns = GridCells.Fixed(6), state = grid,
                    modifier = Modifier.weight(1f), contentPadding = PaddingValues(horizontal = inset, vertical = 8.dp),
                    horizontalArrangement = Arrangement.spacedBy(14.dp), verticalArrangement = Arrangement.spacedBy(18.dp)) {
                    itemsIndexed(state.items, key = { _, it -> it.id }) { index, drama ->
                        val target = drama.id == targetId
                        var focused by remember { mutableStateOf(false) }
                        Column(Modifier.then(if (target) Modifier.focusRequester(contentFocusRequester) else Modifier)
                            .focusProperties { if (index < 6) up = playFocus }
                            .onFocusChanged {
                                focused = it.hasFocus
                                if (focused) selectedId = drama.id
                            }
                            .tvFocusableScaleOnly(ownsFocus = false).clickable { selectedId = drama.id; onPlay(drama.id, null) }) {
                            Box(Modifier.fillMaxWidth().aspectRatio(.8f).clip(AppChrome.SurfaceShape)
                                .then(if (focused || target) Modifier.border(2.dp, AppChrome.Accent, AppChrome.SurfaceShape) else Modifier)) {
                                SubcomposeAsyncImage(model = dramaImageUrl(baseUrl, drama.coverUrl), contentDescription = drama.title,
                                    contentScale = ContentScale.Crop,
                                    loading = { DramaCoverPlaceholder("加载封面…") }, error = { DramaCoverPlaceholder("暂无封面") },
                                    modifier = Modifier.fillMaxSize())
                                if (target && resume != null) Text("第 ${resume.episodeNo} 集",
                                    Modifier.padding(8.dp).background(AppChrome.SurfaceElevated, AppChrome.ChipShape)
                                        .padding(vertical = 3.dp, horizontal = 6.dp), color = AppChrome.TextPrimary, fontSize = 12.sp)
                            }
                            Spacer(Modifier.height(6.dp))
                            Text(drama.title, color = if (focused) AppChrome.Accent else AppChrome.TextPrimary,
                                fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                    item(span = { GridItemSpan(maxLineSpan) }) {
                        when {
                            state.loading -> CircularProgressIndicator(Modifier.padding(12.dp).size(24.dp))
                            state.error != null -> Button(onClick = viewModel::loadMore) { Text("加载失败，重试") }
                            state.hasMore -> Button(onClick = viewModel::loadMore) { Text("加载更多") }
                        }
                    }
                }
            }
            if (choosing && info != null) {
                DramaEpisodePanel(info, info.episodes.indexOfFirst { it.videoId == info.resumeVideoId }.coerceAtLeast(0),
                    onDismiss = { choosing = false; episodeFocus.tryRequestFocus() },
                    onSelect = { index ->
                        choosing = false
                        onPlay(current.id, info.episodes[index].videoId)
                    })
            }
            val nearEnd by remember { derivedStateOf { (grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: -1) >= state.items.size - 6 } }
            LaunchedEffect(nearEnd, state.items.size) {
                if (nearEnd && state.hasMore && state.error == null) viewModel.loadMore()
            }
        }
    }
}

@Composable
private fun DramaCoverPlaceholder(label: String) {
    Box(Modifier.fillMaxSize().background(AppChrome.SurfaceElevated), contentAlignment = Alignment.Center) {
        Text(label, color = AppChrome.TextSecondary)
    }
}

internal fun dramaImageUrl(baseUrl: String, path: String): String? = when {
    path.isBlank() -> null
    path.startsWith("http://") || path.startsWith("https://") -> path
    else -> UrlBuilder.normalizeBaseUrl(baseUrl) + "/" + path.trimStart('/')
}
