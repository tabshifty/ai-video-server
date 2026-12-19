package com.chee.videos.feature.tv

import android.view.ViewConfiguration
import android.widget.Toast
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.*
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.*
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.SubcomposeAsyncImage
import coil.request.ImageRequest
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.tryRequestFocus

private val gold = AppChrome.AccentStrong
private val filters = linkedMapOf("" to "不限", "4K" to "4K", "1080P" to "1080P", "720P" to "720P",
    "no_poster" to "暂无海报", "no_summary" to "暂无简介")
private enum class Panel(val label: String) { Search("搜索影片"), Sort("排序方式"), Filter("筛选影片") }

@Composable
internal fun TvAvCatalog(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    onPlay: (String) -> Unit,
    viewModel: TvAvCatalogViewModel = hiltViewModel(),
) {
    // 不同电视可能以不同的逻辑密度输出相同分辨率，按可用的 16:9 区域统一双列字号和间距。
    BoxWithConstraints(Modifier.fillMaxSize().background(AppChrome.CanvasRaised).systemBarsPadding()) {
        val scale = minOf(constraints.maxWidth / 960f, constraints.maxHeight / 540f)
        CompositionLocalProvider(LocalDensity provides Density(scale, LocalDensity.current.fontScale)) {
            AvLibrary(baseUrl, accessToken, onBack, onPlay, viewModel)
        }
    }
}

@Composable
private fun AvLibrary(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    onPlay: (String) -> Unit,
    viewModel: TvAvCatalogViewModel,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val targets = remember { List(AvPageSize) { FocusRequester() } }
    val retry = remember { FocusRequester() }
    var panel by remember { mutableStateOf<Panel?>(null) }
    var returning by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        if (returning) {
            returning = false
            viewModel.reload()
        }
    }
    LaunchedTvInitialFocus(state.loading, state.page) {
        if (!state.loading) {
            if (state.items.isEmpty()) retry.tryRequestFocus()
            else targets[state.focus].tryRequestFocus()
        }
    }
    val q = state.query
    Column(Modifier.fillMaxSize().background(AppChrome.CanvasRaised).padding(horizontal = 30.dp, vertical = 12.dp)) {
        Row(Modifier.fillMaxWidth().height(54.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            AvControl("返回", Icons.AutoMirrored.Filled.ArrowBack, iconOnly = true, action = onBack)
            Icon(Icons.Default.OndemandVideo, null, Modifier.size(30.dp), tint = gold)
            Text("AV 片库", color = AppChrome.TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
            Spacer(Modifier.width(10.dp))
            listOf("" to "全部影片", "continue" to "继续观看", "favorites" to "我的收藏").forEach { (tab, label) ->
                if (!state.legacy || tab.isEmpty()) {
                    AvControl(label, selected = q.tab == tab, tab = true) { viewModel.change(q.copy(tab = tab)) }
                }
            }
            Spacer(Modifier.weight(1f))
            if (!state.legacy) AvControl("搜索", Icons.Default.Search, selected = q.keyword.isNotEmpty(), iconOnly = true) { panel = Panel.Search }
            AvControl(state.sort.label, Icons.AutoMirrored.Filled.Sort) { panel = Panel.Sort }
            if (!state.legacy) AvControl(filters[q.filter].takeIf { q.filter.isNotEmpty() } ?: "筛选", Icons.Default.Tune,
                selected = q.filter.isNotEmpty()) { panel = Panel.Filter }
        }
        Spacer(Modifier.height(10.dp))
        Box(Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.Center) {
            when {
                state.loading -> TvPageLoadingState(message = "正在加载片库")
                state.items.isEmpty() -> Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(state.error ?: "暂无匹配的影片", color = AppChrome.TextMuted, fontSize = 18.sp)
                    Spacer(Modifier.height(14.dp))
                    AvControl(if (state.error != null) "重试" else "查看全部影片", modifier = Modifier.focusRequester(retry)) {
                        if (state.error != null) viewModel.reload() else viewModel.change(q.copy(tab = "", keyword = "", filter = ""))
                    }
                }
                else -> Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(15.dp)) {
                    repeat(2) { row ->
                        Row(Modifier.fillMaxWidth().weight(1f), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                            repeat(2) { col ->
                                val slot = row * 2 + col
                                val item = state.items.getOrNull(slot)
                                if (item == null) Spacer(Modifier.weight(1f))
                                else key(item.id) {
                                    AvTile(item, baseUrl, accessToken,
                                        modifier = Modifier.weight(1f).fillMaxHeight()
                                            .focusRequester(targets[slot])
                                            .onFocusChanged { if (it.isFocused) viewModel.focus(slot) }
                                            .onPreviewKeyEvent { event ->
                                                if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                                                val direction = when (event.key) {
                                                    Key.DirectionUp -> -1
                                                    Key.DirectionDown -> 1
                                                    else -> return@onPreviewKeyEvent false
                                                }
                                                val index = (state.page - 1) * AvPageSize + slot
                                                val next = tvAvMoveRow(index, direction, state.total)
                                                if (next == index) return@onPreviewKeyEvent false
                                                val page = next / AvPageSize + 1
                                                if (page != state.page) viewModel.go(page, next % AvPageSize)
                                                else targets[next % AvPageSize].tryRequestFocus()
                                                true
                                            },
                                        play = { viewModel.focus(slot); returning = true; onPlay(item.id) },
                                        save = { viewModel.toggle(item.id) { Toast.makeText(context, it, Toast.LENGTH_SHORT).show() } },
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
        Row(Modifier.fillMaxWidth().height(48.dp).padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(if (state.legacy) "确认播放     更新服务端后可使用完整片库功能" else "方向键选片     确认播放     长按确认收藏",
                fontSize = 13.sp, color = AppChrome.TextMuted)
            Text(if (q.keyword.isBlank()) "" else "搜索「${q.keyword}」", Modifier.weight(1f), color = gold,
                maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 13.sp)
            if (!state.loading && state.items.isNotEmpty()) {
                AvControl("上一页", Icons.AutoMirrored.Filled.KeyboardArrowLeft, iconOnly = true,
                    enabled = state.page > 1) { viewModel.go(state.page - 1) }
                Text("${state.page}  /  ${state.pages}", color = AppChrome.TextSecondary, fontSize = 14.sp)
                AvControl("下一页", Icons.AutoMirrored.Filled.KeyboardArrowRight, iconOnly = true,
                    enabled = state.page < state.pages) { viewModel.go(state.page + 1) }
            }
        }
    }
    panel?.let { active ->
        Dialog(onDismissRequest = { panel = null }) {
            Column(Modifier.width(330.dp).background(AppChrome.SurfaceMuted.copy(alpha = 1f), AppChrome.SurfaceShape)
                .verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(active.label, fontSize = 19.sp, color = AppChrome.TextPrimary)
                val initial = remember { FocusRequester() }
                LaunchedTvInitialFocus(active) { initial.tryRequestFocus() }
                if (active == Panel.Search) {
                    var value by remember { mutableStateOf(q.keyword) }
                    fun search() {
                        panel = null
                        viewModel.change(q.copy(keyword = value.trim()))
                    }
                    OutlinedTextField(value, { value = it }, singleLine = true,
                        modifier = Modifier.fillMaxWidth().focusRequester(initial),
                        placeholder = { Text("番号、演员、题材或简介") },
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                        keyboardActions = KeyboardActions(onSearch = { search() }))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        AvControl("搜索", action = ::search)
                        AvControl("清空") { value = ""; search() }
                    }
                } else {
                    val options = if (active == Panel.Sort) AvSort.values().associate { it.name to it.label } else filters
                    val selected = if (active == Panel.Sort) state.sort.name else q.filter
                    options.forEach { (value, label) ->
                        AvControl(label, selected = selected == value,
                            modifier = Modifier.fillMaxWidth().then(if (selected == value) Modifier.focusRequester(initial) else Modifier)) {
                            panel = null
                            if (active == Panel.Sort) viewModel.change(sort = AvSort.valueOf(value))
                            else viewModel.change(q.copy(filter = value))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AvControl(
    label: String, icon: ImageVector? = null, selected: Boolean = false,
    iconOnly: Boolean = false, enabled: Boolean = true, tab: Boolean = false,
    modifier: Modifier = Modifier, action: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val color = when {
        !enabled -> AppChrome.TextSubtle.copy(alpha = .45f)
        focused -> AppChrome.Canvas
        selected -> gold
        else -> AppChrome.TextSecondary
    }
    val background = when {
        focused -> gold
        tab -> Color.Transparent
        selected -> AppChrome.SurfaceStrong
        else -> AppChrome.SurfaceMuted
    }
    Row(modifier.height(36.dp).clip(AppChrome.PillShape).background(background)
        .onFocusChanged { focused = it.isFocused }.clickable(enabled = enabled, onClick = action)
        .padding(horizontal = 10.dp), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterHorizontally)) {
        if (icon != null) Icon(icon, if (iconOnly) label else null, Modifier.size(17.dp), tint = color)
        if (!iconOnly) Box(contentAlignment = Alignment.BottomCenter) {
            Text(label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = color, maxLines = 1)
            if (tab && selected && !focused) Spacer(Modifier.offset(y = 6.dp).size(22.dp, 2.dp).background(gold))
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun AvTile(
    item: TvAvCard, baseUrl: String, token: String, modifier: Modifier,
    play: () -> Unit, save: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val shape = AppChrome.SurfaceShape
    val label = if (item.saved == true) "取消收藏" else "收藏"
    var pressing by remember { mutableStateOf(false) }
    var longPress by remember { mutableStateOf(false) }
    Row(modifier.onFocusChanged {
            focused = it.isFocused
            if (!focused) pressing = false
        }
        .clip(shape).background(if (focused) AppChrome.SurfaceStrong else AppChrome.SurfaceMuted.copy(alpha = 1f))
        .border(2.dp, if (focused) gold else Color.Transparent, shape)
        .onPreviewKeyEvent { event ->
            if (event.key != Key.DirectionCenter && event.key != Key.Enter && event.key != Key.NumPadEnter) {
                return@onPreviewKeyEvent false
            }
            // 部分遥控器只发送重复的按下事件，统一到松开时决定唯一动作。
            val native = event.nativeKeyEvent
            if (event.type == KeyEventType.KeyDown) {
                if (native.repeatCount == 0) {
                    pressing = true
                    longPress = false
                }
                if (native.isLongPress) longPress = true
            } else if (event.type == KeyEventType.KeyUp && pressing) {
                pressing = false
                if (!native.isCanceled) {
                    if (item.saved != null && (longPress || native.eventTime - native.downTime >= ViewConfiguration.getLongPressTimeout())) save()
                    else play()
                }
            }
            true
        }
        .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null,
            onClick = play, onLongClickLabel = label, onLongClick = save.takeIf { item.saved != null })) {
        AvPoster(item, baseUrl, token)
        Column(Modifier.weight(1f).fillMaxHeight().padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.SpaceBetween) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(item.code, Modifier.weight(1f, fill = false), color = AppChrome.TextPrimary,
                        fontSize = 21.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (item.quality.isNotBlank()) Text(item.quality, color = gold, fontSize = 11.sp,
                        modifier = Modifier.border(1.dp, AppChrome.Divider, AppChrome.ChipShape).padding(horizontal = 6.dp))
                }
                if (item.saved != null) Icon(if (item.saved) Icons.Default.Favorite else Icons.Default.FavoriteBorder, label,
                    Modifier.size(28.dp).focusProperties { canFocus = false }.clickable(onClick = save).padding(4.dp),
                    tint = if (item.saved) gold else AppChrome.TextMuted)
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                Icon(Icons.Default.PersonOutline, null, Modifier.size(16.dp), tint = AppChrome.TextMuted)
                Text(item.actors, color = AppChrome.TextSecondary, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Box(Modifier.fillMaxWidth().weight(1f).padding(top = 7.dp)) {
                Text(item.summary, color = AppChrome.TextMuted, fontSize = 14.sp, lineHeight = 21.sp,
                    maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                val ink = if (focused) AppChrome.Canvas else AppChrome.TextPrimary
                Row(Modifier.background(if (focused) gold else AppChrome.TextSubtle.copy(alpha = .18f), AppChrome.PillShape)
                    .padding(horizontal = 13.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.PlayArrow, null, Modifier.size(19.dp), tint = ink)
                    Text(if (item.progress > 0) "继续播放" else "立即播放", color = ink, fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold, maxLines = 1)
                }
                Spacer(Modifier.weight(1f))
                if (item.date.isNotBlank()) {
                    Icon(Icons.Default.DateRange, "发售日期", Modifier.size(14.dp), tint = AppChrome.TextMuted)
                    Text(item.date, color = AppChrome.TextMuted, fontSize = 12.sp, maxLines = 1)
                }
            }
        }
    }
}

@Composable
private fun AvPoster(item: TvAvCard, baseUrl: String, token: String) {
    val context = LocalContext.current
    val request = remember(item.poster, item.id, baseUrl, token) {
        val url = resolveTvResourceUrl(baseUrl, item.poster) ?: return@remember null
        ImageRequest.Builder(context).data(url).apply {
            if (item.poster?.startsWith("/api/v1/videos/${item.id}/av-images/") == true) {
                addHeader("Authorization", "Bearer $token")
            }
        }.build()
    }
    Box(Modifier.fillMaxHeight().fillMaxWidth(.33f).background(AppChrome.TextSubtle.copy(alpha = .16f))) {
        if (request == null) EmptyPoster()
        else SubcomposeAsyncImage(model = request, contentDescription = null, modifier = Modifier.fillMaxSize(),
            contentScale = ContentScale.Crop, error = { EmptyPoster() })
        if (item.duration > 0) Text(formatTvLongFormTime(item.duration * 1000L),
            modifier = Modifier.align(Alignment.BottomEnd).padding(9.dp)
                .background(Color.Black.copy(alpha = .72f), AppChrome.ChipShape).padding(horizontal = 6.dp),
            fontSize = 12.sp, color = Color.White)
        if (item.progress > 0) Box(Modifier.align(Alignment.BottomStart).fillMaxWidth(item.progress / 100f)
            .height(4.dp).background(gold))
    }
}

@Composable
private fun EmptyPoster() {
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(7.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally) {
        Icon(Icons.Default.LiveTv, null, Modifier.size(31.dp), tint = AppChrome.TextSubtle)
        Text("暂无海报", fontSize = 13.sp, color = AppChrome.TextMuted)
    }
}
