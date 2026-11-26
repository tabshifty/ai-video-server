package com.chee.videos.feature.drama

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material.ExperimentalMaterialApi
import androidx.compose.material.pullrefresh.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.AsyncImage
import com.chee.videos.core.util.UrlBuilder

@OptIn(ExperimentalMaterialApi::class)
@Composable
fun DramaCatalogScreen(baseUrl: String, onOpen: (String) -> Unit,
    viewModel: DramaCatalogViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val grid = rememberLazyGridState()
    val refresh = rememberPullRefreshState(state.loading, viewModel::refresh)
    val nearEnd by remember { derivedStateOf {
        (grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: -1) >= state.items.size - 5
    } }
    LaunchedEffect(nearEnd, state.items.size) {
        if (nearEnd && state.items.isNotEmpty() && state.error == null) viewModel.loadMore()
    }
    Box(Modifier.fillMaxSize().pullRefresh(refresh)) {
        LazyVerticalGrid(columns = GridCells.Fixed(2), state = grid,
            contentPadding = PaddingValues(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp)) {
            items(state.items, key = { it.id }) { card ->
                Column(Modifier.clickable { onOpen(card.id) }) {
                    AsyncImage(model = card.coverUrl.takeIf { it.isNotBlank() }?.let {
                        if (it.startsWith("http")) it else UrlBuilder.normalizeBaseUrl(baseUrl) + it
                    }, contentDescription = card.title, contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxWidth().aspectRatio(2f / 3f))
                    Text(card.title, modifier = Modifier.padding(top = 8.dp), maxLines = 2)
                }
            }
            item(span = { GridItemSpan(2) }) {
                Column {
                    if (state.loading) LinearProgressIndicator(Modifier.fillMaxWidth())
                    if (state.items.isEmpty() && !state.loading && state.error == null) Text("暂无短剧")
                    state.error?.let { Text(it) }
                    if (!state.loading && (state.error != null || state.items.isEmpty())) {
                        TextButton(onClick = { if (state.items.isEmpty()) viewModel.refresh() else viewModel.loadMore() }) { Text("重新加载") }
                    }
                }
            }
        }
        PullRefreshIndicator(state.loading, refresh, Modifier.align(androidx.compose.ui.Alignment.TopCenter))
    }
}
