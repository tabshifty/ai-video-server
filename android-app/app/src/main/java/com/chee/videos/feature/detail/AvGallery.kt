package com.chee.videos.feature.detail

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.chee.videos.core.model.VideoDetailDto

import androidx.compose.foundation.clickable
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
internal fun AvGallery(detail: VideoDetailDto, baseUrl: String, token: String) {
    val paths = (listOfNotNull(detail.av?.get("cover")) + detail.avImages.orEmpty())
        .filter { it.startsWith("/api/v1/videos/${detail.id}/av-images/") }
    if (paths.isEmpty()) return
    val context = LocalContext.current
    val pictures = remember(paths, baseUrl, token) {
        paths.map { ImageRequest.Builder(context).data(resolveResourceUrl(baseUrl, it))
            .addHeader("Authorization", "Bearer $token").build() }
    }
    var selected by rememberSaveable(detail.id) { mutableStateOf(-1) }
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        itemsIndexed(pictures) { index, model ->
            AsyncImage(model, "影片图片 ${index+1}", contentScale = ContentScale.Crop,
                modifier = Modifier.size(144.dp, 96.dp).clickable { selected = index })
        }
    }
    if (selected in pictures.indices) {
        Dialog(onDismissRequest = { selected = -1 }) {
            val pager = rememberPagerState(initialPage = selected) { pictures.size }
            HorizontalPager(state = pager) { page ->
                AsyncImage(pictures[page], "大图 ${page+1}", modifier = Modifier.fillMaxWidth().heightIn(max = 560.dp))
            }
        }
    }
}
