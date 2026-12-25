package com.chee.videos.feature.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.*
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.tryRequestFocus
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

@Composable
internal fun TvCollectionDrawer(
    catalog: TvAvCatalogViewModel,
    state: TvAvState,
    current: Int,
    shuffle: Boolean,
    onShuffle: (Boolean) -> Unit,
    onSelect: (Int) -> Unit,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
) {
    BackHandler(onBack = onClose)
    val list = rememberLazyListState(initialFirstVisibleItemIndex = current)
    val requester = remember { FocusRequester() }
    LaunchedTvInitialFocus(current) { requester.tryRequestFocus() }
    val accent = AppChrome.AccentStrong
    Column(
        modifier.fillMaxHeight().fillMaxWidth(.36f).background(AppChrome.Canvas.copy(alpha = .94f))
            .padding(horizontal = 22.dp, vertical = 28.dp).onPreviewKeyEvent { event ->
                when (event.key) {
                    Key.DirectionLeft, Key.DirectionRight -> {
                        if (event.type == KeyEventType.KeyDown && event.nativeKeyEvent.repeatCount == 0) {
                            onShuffle(!shuffle)
                        }
                        true
                    }
                    else -> false
                }
            },
    ) {
        Text("正在播放  ·  18+ 合集", color = accent, fontSize = 13.sp, modifier = Modifier.padding(bottom = 8.dp))
        Text(catalog.title, color = AppChrome.TextPrimary, fontSize = 19.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text("←  ${if (shuffle) "随机播放" else "顺序播放"}  →     ${current + 1} / ${state.total}",
            color = accent, fontSize = 15.sp, modifier = Modifier.padding(vertical = 10.dp))
        LazyColumn(Modifier.weight(1f), state = list) {
            itemsIndexed(state.items, key = { _, card -> card.id }) { index, card ->
                var focused by remember { mutableStateOf(false) }
                val playing = current == index
                Column(
                    Modifier.fillMaxWidth()
                        .then(if (playing) Modifier.focusRequester(requester) else Modifier)
                        .onFocusChanged { focused = it.isFocused }
                        .onPreviewKeyEvent {
                            val atEnd = it.key == Key.DirectionDown && index == state.items.lastIndex
                            if (atEnd && state.error != null && it.type == KeyEventType.KeyDown) catalog.retry()
                            atEnd || (it.key == Key.DirectionUp && index == 0)
                        }
                        .background(if (focused) accent else Color.Transparent, androidx.compose.foundation.shape.RoundedCornerShape(8.dp))
                        .clickable { onSelect(index) }.padding(10.dp),
                ) {
                    Text("${if (playing) "▶" else index + 1}  ${card.code}", maxLines = 1,
                        overflow = TextOverflow.Ellipsis, color = if (focused) Color.Black else if (playing) accent else Color.White)
                    Text(card.actors, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                        color = if (focused) Color.DarkGray else Color.LightGray)
                }
                if (focused && index >= state.items.size - 5) LaunchedEffect(state.page) { catalog.more() }
            }
        }
        if (state.error != null) Text("加载失败，在末项按 ↓ 重试", color = accent, fontSize = 13.sp)
        Text("上下选片   左右切换模式   返回关闭", fontSize = 13.sp, color = Color.White,
            modifier = Modifier.padding(top = 10.dp))
    }
}
