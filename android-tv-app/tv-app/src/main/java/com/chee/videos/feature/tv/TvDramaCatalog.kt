package com.chee.videos.feature.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.SubcomposeAsyncImage
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.util.UrlBuilder

@Composable
fun TvDramaCatalog(
    baseUrl: String,
    contentFocusRequester: FocusRequester,
    menuFocusRequester: FocusRequester,
    onPlay: (String) -> Unit,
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
    Column(Modifier.fillMaxSize().padding(22.dp)) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            Text("短剧", style = MaterialTheme.typography.headlineMedium, color = AppChrome.TextPrimary)
            TextButton(onClick = viewModel::refresh, enabled = !state.loading) { Text("刷新") }
        }
        Spacer(Modifier.height(18.dp))
        if (state.items.isEmpty()) {
            Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                when {
                    state.loading -> CircularProgressIndicator()
                    state.error != null -> Button(onClick = viewModel::loadMore,
                        modifier = Modifier.focusRequester(contentFocusRequester)) { Text("加载失败，重试") }
                    else -> Text("暂无可播放的短剧", color = AppChrome.TextSecondary,
                        modifier = Modifier.focusRequester(contentFocusRequester).clickable { menuFocusRequester.tryRequestFocus() })
                }
            }
        } else {
            LazyVerticalGrid(columns = GridCells.Adaptive(140.dp), state = grid,
                modifier = Modifier.weight(1f), contentPadding = PaddingValues(8.dp),
                horizontalArrangement = Arrangement.spacedBy(18.dp), verticalArrangement = Arrangement.spacedBy(20.dp)) {
                items(state.items, key = { it.id }) { drama ->
                    val target = drama.id == targetId
                    val focus = remember(drama.id) { FocusRequester() }
                    Column(Modifier
                        .then(if (target) Modifier.focusRequester(contentFocusRequester) else Modifier)
                        .focusRequester(focus)
                        .focusProperties {
                            if (grid.layoutInfo.visibleItemsInfo.firstOrNull { it.key == drama.id }?.column == 0) left = menuFocusRequester
                        }
                        .onFocusChanged { if (it.isFocused) selectedId = drama.id }
                        .tvFocusableScaleOnly()
                        .clickable { selectedId = drama.id; onPlay(drama.id) }) {
                        SubcomposeAsyncImage(model = dramaImageUrl(baseUrl, drama.coverUrl), contentDescription = drama.title,
                            contentScale = ContentScale.Crop,
                            loading = { DramaCoverPlaceholder("加载封面…") }, error = { DramaCoverPlaceholder("暂无封面") },
                            modifier = Modifier.fillMaxWidth().aspectRatio(2f / 3f))
                        Spacer(Modifier.height(8.dp))
                        Text(drama.title, color = AppChrome.TextPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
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
