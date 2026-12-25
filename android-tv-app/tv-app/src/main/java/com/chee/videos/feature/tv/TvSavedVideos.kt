package com.chee.videos.feature.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import coil.compose.AsyncImage
import com.chee.videos.core.model.VideoListItemDto
import com.chee.videos.core.repository.VideoRepository
import com.chee.videos.core.ui.*
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.ensureActive

private const val SavedPageSize = 60

// 服务端收藏分页包含多个类型。在交给界面前按当前入口做白名单筛选。
internal fun tvSavedItems(page: List<VideoListItemDto>, kind: String) = page
    .filter { (kind == "movie" || kind == "short") && it.type == kind && it.id.isNotBlank() }
    .distinctBy { it.id }

@HiltViewModel
class TvSavedVideosViewModel @Inject constructor(private val repository: VideoRepository) : ViewModel() {
    suspend fun page(number: Int) = repository.fetchFavoritedVideos(number, SavedPageSize)
}

@Composable
internal fun TvSavedVideos(
    baseUrl: String,
    kind: String,
    onDismiss: () -> Unit,
    onSelect: (VideoListItemDto) -> Unit,
    model: TvSavedVideosViewModel = hiltViewModel(),
) {
    val first = remember { FocusRequester() }
    val close = remember { FocusRequester() }
    var videos by remember { mutableStateOf(emptyList<VideoListItemDto>()) }
    var page by remember { mutableIntStateOf(1) }
    var more by remember { mutableStateOf(true) }
    var loading by remember { mutableStateOf(true) }
    var failed by remember { mutableStateOf(false) }
    LaunchedEffect(loading) {
        if (!loading) return@LaunchedEffect
        failed = false
        // 空页可能只含其他类型的收藏，继续取下一页。
        do {
            val result = model.page(page)
            ensureActive()
            val data = result.getOrNull()
            if (data == null) {
                failed = true
                break
            }
            more = data.size == SavedPageSize
            page++
            val selected = tvSavedItems(data, kind)
            videos = (videos + selected).distinctBy { it.id }
        } while (more && selected.isEmpty())
        loading = false
    }
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(Modifier.fillMaxHeight(.84f).fillMaxWidth(.55f).background(AppChrome.CanvasRaised, AppChrome.SurfaceShape)
            .padding(horizontal = 24.dp, vertical = 18.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(if (kind == "short") "短视频收藏" else "我的片单", color = AppChrome.TextPrimary,
                    fontSize = 22.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                TvIconActionButton(Icons.Filled.Close, "关闭", onDismiss, Modifier.focusRequester(close))
            }
            val empty = videos.isEmpty()
            LaunchedTvInitialFocus(empty) {
                if (empty) close.tryRequestFocus() else first.tryRequestFocus()
            }
            LazyColumn(Modifier.fillMaxWidth().weight(1f), contentPadding = PaddingValues(vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)) {
                itemsIndexed(videos, key = { _, video -> video.id }) { index, video ->
                    var focused by remember { mutableStateOf(false) }
                    Row(Modifier.fillMaxWidth().then(if (index == 0) Modifier.focusRequester(first) else Modifier)
                        .onFocusChanged { focused = it.hasFocus }
                        .background(if (focused) AppChrome.SurfaceStrong else AppChrome.Surface, AppChrome.SurfaceShape)
                        .then(if (focused) Modifier.border(2.dp, AppChrome.Accent, AppChrome.SurfaceShape) else Modifier)
                        .clickable { onSelect(video) }.padding(8.dp), verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                        AsyncImage(resolveTvResourceUrl(baseUrl, video.thumbnailPath), null, Modifier.size(100.dp, 58.dp)
                            .clip(AppChrome.ChipShape).background(AppChrome.SurfaceMuted), contentScale = ContentScale.Crop)
                        Text(video.title, color = AppChrome.TextPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f), fontSize = 16.sp)
                        if (video.duration > 0) Text(formatTvLongFormTime(video.duration * 1000L), color = AppChrome.TextMuted,
                            fontSize = 12.sp)
                    }
                    if (index == videos.lastIndex && more && !failed && !loading) LaunchedEffect(page) { loading = true }
                }
                item {
                    when {
                        failed -> TvActionButton("加载失败，重试", { loading = true })
                        loading -> TvInlineLoadingState("正在加载收藏")
                        empty -> Text(if (kind == "short") "还没有收藏的短视频" else "还没有加入片单的电影",
                            color = AppChrome.TextSecondary, modifier = Modifier.padding(vertical = 18.dp))
                    }
                }
            }
        }
    }
}
