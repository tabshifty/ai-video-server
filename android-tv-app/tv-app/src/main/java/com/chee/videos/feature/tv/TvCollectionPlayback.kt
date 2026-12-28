package com.chee.videos.feature.tv

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.PlaylistPlay
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.*
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.chee.videos.core.ui.AppChrome
import kotlinx.coroutines.flow.first
import kotlin.random.Random

internal fun nextCollectionIndex(
    current: Int, total: Int, shuffle: Boolean, draw: (Int) -> Int = { Random.nextInt(it) },
): Int? {
    if (current !in 0 until total || total < 2) return null
    if (!shuffle) return (current + 1).takeIf { it < total }
    val index = draw(total - 1)
    return if (index >= current) index + 1 else index
}

// 随机目标可能在尚未加载的页，沿用合集的排序、筛选和去重规则。
internal suspend fun TvAvCatalogViewModel.awaitMember(index: Int): TvAvCard? {
    while (true) {
        val page = state.first { !it.fetching }
        page.items.getOrNull(index)?.let { return it }
        if (!page.hasMore || page.error != null || index >= page.total) return null
        more()
    }
}

internal fun TvMedia3PlaybackSnapshot.drawerProgress(fallback: Int): Int =
    if (durationMs > 0) (positionMs.coerceIn(0L, durationMs) * 100.0 / durationMs).toInt()
    else fallback

@Composable
internal fun TvCollectionDrawer(
    catalog: TvAvCatalogViewModel,
    state: TvAvState,
    current: Int,
    shuffle: Boolean,
    onShuffle: (Boolean) -> Unit,
    onSelect: (Int) -> Unit,
    onClose: () -> Unit,
    baseUrl: String,
    token: String,
    snapshot: TvMedia3PlaybackSnapshot,
) {
    val active = state.items[current]
    TvPlaybackDrawer(
        heading = "合集列表",
        summary = "${catalog.title} · ${state.total} 部",
        title = active.code,
        subtitle = "${catalog.title}　·　${active.actors}",
        hint = "↑↓ 选片　←→ 切换模式　确定播放　返回关闭",
        onClose = onClose,
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween) {
            TvDrawerButton({ onShuffle(!shuffle) }) {
                Icon(if (shuffle) Icons.Default.Shuffle else Icons.AutoMirrored.Filled.PlaylistPlay,
                    null, Modifier.size(18.dp), tint = AppChrome.Accent)
                Text(if (shuffle) "随机播放" else "顺序播放", color = AppChrome.TextPrimary, fontSize = 13.sp)
            }
            Text("正在播放　${current + 1} / ${state.total}", fontSize = 12.sp, color = AppChrome.TextSecondary)
        }
        TvDrawerList(current) { requester ->
            itemsIndexed(state.items, key = { _, card -> card.id }) { index, card ->
                var focused by remember { mutableStateOf(false) }
                val playing = index == current
                TvDrawerRow(
                    title = card.code,
                    supporting = card.actors + if (playing) " · 正在播放" else "",
                    playing = playing,
                    progress = if (playing) snapshot.drawerProgress(card.progress) else card.progress,
                    onClick = { onSelect(index) },
                    modifier = Modifier.then(if (playing) Modifier.focusRequester(requester) else Modifier)
                        .onFocusChanged { focused = it.isFocused }
                        .drawerHorizontalKeys { onShuffle(!shuffle) }
                        .onPreviewKeyEvent {
                            val atEnd = it.key == Key.DirectionDown && index == state.items.lastIndex
                            if (atEnd && state.error != null && it.type == KeyEventType.KeyDown) catalog.retry()
                            atEnd
                        },
                ) { TvAvDrawerArtwork(card, baseUrl, token) }
                if (focused && index >= state.items.size - 5) LaunchedEffect(state.page) { catalog.more() }
            }
        }
        if (state.error != null) Text("加载失败，在末项按 ↓ 重试", color = AppChrome.Accent, fontSize = 13.sp)
    }
}
