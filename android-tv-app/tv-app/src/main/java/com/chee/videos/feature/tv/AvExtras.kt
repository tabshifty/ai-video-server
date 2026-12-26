package com.chee.videos.feature.tv

import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.ui.focus.onFocusChanged
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.tryRequestFocus
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.chee.videos.core.model.VideoDetailDto

import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.window.DialogProperties
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.Info
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed

@Composable
internal fun AvExtras(detail: VideoDetailDto, baseUrl: String, token: String, onRelated: (String) -> Unit) {
    val paths = (listOfNotNull(detail.av?.get("cover")) + detail.avImages.orEmpty())
        .filter { it.startsWith("/api/v1/videos/${detail.id}/av-images/") }
    val works = detail.avRelated.orEmpty()
    val facts = buildList {
        if (detail.av != null) {
            avProfileFacts(detail.av).forEach { (label, value) -> add(label to value) }
            val tags = avProfileTags(detail.av["tags"], detail.tags)
            if (tags.isNotEmpty()) add("标签" to tags.joinToString("、"))
        }
    }
    if (paths.isEmpty() && works.isEmpty() && facts.isEmpty()) return
    val context = LocalContext.current
    val trigger = remember { FocusRequester() }
    val first = remember { FocusRequester() }
    var opened by rememberSaveable(detail.id) { mutableStateOf(false) }
    var selected by rememberSaveable(detail.id) { mutableStateOf(0) }
    TvActionButton(
        text = if (facts.isNotEmpty()) "作品详情" else "图集与作品",
        icon = if (facts.isNotEmpty()) Icons.Filled.Info else Icons.Filled.PhotoLibrary,
        modifier = Modifier.focusRequester(trigger), tone = TvActionButtonTone.Secondary,
        onClick = { opened = true },
    )
    if (!opened) return
    Dialog(onDismissRequest = { opened = false; trigger.tryRequestFocus() },
        properties = DialogProperties(usePlatformDefaultWidth = false)) {
        LaunchedEffect(Unit) { first.tryRequestFocus() }
        Surface(modifier = Modifier.fillMaxSize(), color = androidx.compose.ui.graphics.Color(0xff101419)) {
            LazyColumn(modifier = Modifier.padding(32.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                itemsIndexed(facts) { index, (label, value) ->
                    var focused by remember { mutableStateOf(false) }
                    Row(
                        modifier = Modifier.fillMaxWidth()
                            .then(if (index == 0) Modifier.focusRequester(first) else Modifier)
                            .onFocusChanged { focused = it.isFocused }
                            .focusable()
                            .background(if (focused) AppChrome.SurfaceStrong else AppChrome.Surface, AppChrome.SurfaceShape)
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(20.dp),
                    ) {
                        Text(label, Modifier.width(105.dp), color = AppChrome.TextMuted)
                        Text(value, Modifier.weight(1f), color = AppChrome.TextPrimary)
                    }
                }
                if (paths.isNotEmpty()) {
                    item {
                        val page = selected.coerceIn(paths.indices)
                        val picture = remember(paths[page], baseUrl, token) {
                            ImageRequest.Builder(context).data(resolveTvResourceUrl(baseUrl, paths[page]))
                                .addHeader("Authorization", "Bearer $token").build()
                        }
                        AsyncImage(picture, "影片图片", modifier = Modifier.fillMaxWidth().height(280.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            TvActionButton(
                                text = "上一张",
                                modifier = if (facts.isEmpty()) Modifier.focusRequester(first) else Modifier,
                                onClick = { selected = (page + paths.size - 1) % paths.size },
                            )
                            TvActionButton(
                                text = "下一张  ${page + 1} / ${paths.size}",
                                onClick = { selected = (page + 1) % paths.size },
                            )
                        }
                    }
                }
                itemsIndexed(works) { index, work ->
                    TvActionButton(
                        text = work["actor"].orEmpty() + " · " + work["title"].orEmpty(),
                        modifier = if (facts.isEmpty() && paths.isEmpty() && index == 0) Modifier.focusRequester(first) else Modifier,
                        onClick = { work["id"]?.let(onRelated) },
                    )
                }
            }
        }
    }
}
