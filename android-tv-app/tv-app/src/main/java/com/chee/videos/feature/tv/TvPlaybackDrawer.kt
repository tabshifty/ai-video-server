package com.chee.videos.feature.tv

import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.view.Gravity
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Equalizer
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.*
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.tryRequestFocus

private val Glass = Brush.linearGradient(listOf(Color(0xD3364E65), Color(0xCB1F3045), Color(0xDC132338)))
private val DrawerRadius = 20.dp
private val DrawerShape = RoundedCornerShape(DrawerRadius)
private val DrawerWidth = 348.dp
private val DrawerInset = 25.dp

@Composable
internal fun TvPlaybackDrawer(
    heading: String,
    summary: String,
    title: String,
    subtitle: String,
    hint: String,
    onClose: () -> Unit,
    content: @Composable ColumnScope.() -> Unit,
) = BoxWithConstraints(Modifier.fillMaxSize()) {
    // 仅缩放浮层，保持 960 × 540 设计比例，播放器与字幕仍使用设备的原始密度。
    val scale = minOf(constraints.maxWidth / 960f, constraints.maxHeight / 540f)
    if (scale <= 0f) return@BoxWithConstraints
    val density = Density(scale, LocalDensity.current.fontScale)
    if (title.isNotBlank()) {
        CompositionLocalProvider(LocalDensity provides density) {
            Column(Modifier.align(Alignment.BottomStart).fillMaxWidth().background(Brush.verticalGradient(
                listOf(Color.Transparent, Color(0xA0091425))
            )).padding(start = 42.dp, end = DrawerWidth + DrawerInset + 24.dp, top = 52.dp, bottom = 36.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.Equalizer, null, Modifier.size(17.dp), tint = AppChrome.Accent)
                    Text(" 正在播放", color = AppChrome.Accent, fontSize = 13.sp)
                }
                Text(title, color = Color.White, fontSize = 26.sp, fontWeight = FontWeight.SemiBold,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(vertical = 4.dp))
                Text(subtitle, color = AppChrome.TextPrimary, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
    // 对话框只占侧栏本身。系统模糊作用于窗口后方，不给播放画面整体加暗幕或模糊文字。
    Dialog(onDismissRequest = onClose, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        val window = (LocalView.current.parent as DialogWindowProvider).window
        // 首次布局前同步定位，避免协程启动时窗口已经按默认居中位置绘制了一帧。
        DisposableEffect(window, density) {
            window.attributes = window.attributes.apply {
                gravity = Gravity.END or Gravity.CENTER_VERTICAL
                x = with(density) { DrawerInset.roundToPx() }
                dimAmount = 0f
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                window.setBackgroundDrawable(GradientDrawable().apply {
                    cornerRadius = with(density) { DrawerRadius.toPx() }
                    setColor(android.graphics.Color.TRANSPARENT)
                })
                window.setBackgroundBlurRadius(with(density) { 26.dp.roundToPx() })
            }
            onDispose { /* 窗口随 Dialog 一起销毁。 */ }
        }
        CompositionLocalProvider(LocalDensity provides density) {
            Column(Modifier.width(DrawerWidth).fillMaxHeight(.914f).clip(DrawerShape).background(Glass)
                .border(1.dp, Color.White.copy(.2f), DrawerShape).padding(horizontal = 17.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(9.dp)) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text(heading, color = Color.White, fontSize = 21.sp, fontWeight = FontWeight.SemiBold)
                    Text(summary, Modifier.weight(1f).padding(horizontal = 10.dp), color = AppChrome.TextSecondary,
                        fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    TvDrawerButton(onClose, Modifier.size(30.dp).clip(CircleShape)) {
                        Icon(Icons.Default.Close, "关闭", Modifier.size(17.dp), tint = Color.White)
                    }
                }
                content()
                if (hint.isNotBlank()) {
                    Box(Modifier.fillMaxWidth().height(1.dp).background(AppChrome.Divider))
                    Text(hint, color = AppChrome.TextSecondary, fontSize = 12.sp, maxLines = 1,
                        modifier = Modifier.align(Alignment.CenterHorizontally))
                }
            }
        }
    }
}

@Composable
internal fun TvDrawerButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable RowScope.() -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    Row(modifier.height(32.dp).clip(AppChrome.ChipShape)
        .background(Color.White.copy(if (focused) .23f else .09f))
        .border(1.5.dp, if (focused) Color.White else Color.Transparent, AppChrome.ChipShape)
        .onFocusChanged { focused = it.isFocused }.clickable(onClick = onClick).padding(horizontal = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally), content = content)
}

internal fun Modifier.drawerHorizontalKeys(onStep: (Int) -> Unit) = onPreviewKeyEvent { event ->
    val step = when (event.key) {
        Key.DirectionLeft -> -1
        Key.DirectionRight -> 1
        else -> return@onPreviewKeyEvent false
    }
    if (event.type == KeyEventType.KeyDown && event.nativeKeyEvent.repeatCount == 0) onStep(step)
    true
}

@Composable
internal fun ColumnScope.TvDrawerList(initialIndex: Int, content: LazyListScope.(FocusRequester) -> Unit) {
    val list = rememberLazyListState(initialIndex.coerceAtLeast(0))
    val requester = remember { FocusRequester() }
    // 等首帧量出行高再居中。分页追加或进度更新不能把浏览焦点拉回正在播放项。
    LaunchedTvInitialFocus(initialIndex) {
        if (initialIndex < 0) return@LaunchedTvInitialFocus
        val row = list.layoutInfo.visibleItemsInfo.firstOrNull { it.index == initialIndex }
        val offset = ((list.layoutInfo.viewportSize.height - (row?.size ?: 0)) / 2).coerceAtLeast(0)
        list.scrollToItem(initialIndex, -offset)
        withFrameNanos { }
        requester.tryRequestFocus()
    }
    LazyColumn(Modifier.fillMaxWidth().weight(1f), state = list, verticalArrangement = Arrangement.spacedBy(5.dp)) {
        content(requester)
    }
}

@Composable
internal fun TvDrawerRow(
    title: String,
    supporting: String,
    playing: Boolean,
    progress: Int,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    artwork: @Composable () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val highlight = if (playing) AppChrome.Accent else Color.White
    Row(modifier.fillMaxWidth().height(64.dp).clip(AppChrome.SurfaceShape)
        .background(if (focused) highlight.copy(.15f) else Color.Transparent)
        .border(2.dp, if (focused) highlight else Color.Transparent, AppChrome.SurfaceShape)
        .onFocusChanged { focused = it.isFocused }.clickable(enabled = enabled, onClick = onClick)
        .padding(horizontal = 9.dp), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Box(Modifier.size(84.dp, 47.dp).clip(AppChrome.ChipShape).background(AppChrome.SurfaceElevated)) {
            artwork()
            if (!enabled) Box(Modifier.matchParentSize().background(Color.Black.copy(.5f)))
            if (progress in 1..99 && enabled) {
                Box(Modifier.align(Alignment.BottomStart).fillMaxWidth().height(3.dp).background(Color.White.copy(.4f))) {
                    Box(Modifier.fillMaxHeight().fillMaxWidth(progress / 100f).background(AppChrome.Accent))
                }
            }
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(title, color = if (enabled) Color.White else AppChrome.TextMuted, fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(supporting, color = if (playing) AppChrome.Accent else AppChrome.TextSecondary,
                fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (playing) Icon(Icons.Default.Equalizer, "正在播放", Modifier.size(21.dp), tint = AppChrome.Accent)
    }
}
