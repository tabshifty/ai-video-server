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
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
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
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil.compose.SubcomposeAsyncImage
import coil.request.ImageRequest
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvPageLoadingState
import com.chee.videos.core.ui.tryRequestFocus

private val accent = AppChrome.AccentStrong
private val filters = linkedMapOf("" to "不限", "4K" to "4K", "1080P" to "1080P", "720P" to "720P",
    "no_poster" to "暂无海报", "no_summary" to "暂无简介")
private enum class Panel(val label: String) { Search("搜索影片"), Sort("排序方式"), Filter("筛选影片") }

@Composable
internal fun TvAvCatalog(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    onPlay: (String) -> Unit,
    onCollection: (String, String) -> Unit,
    viewModel: TvAvCatalogViewModel = hiltViewModel(),
) {
    AvLibrary(baseUrl, accessToken, onBack, onPlay, onCollection, viewModel)
}

@Composable
private fun AvLibrary(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    onPlay: (String) -> Unit,
    onCollection: (String, String) -> Unit,
    viewModel: TvAvCatalogViewModel,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val prefs = remember { context.getSharedPreferences("tv_av", android.content.Context.MODE_PRIVATE) }
    val directory = viewModel.directory
    val member = viewModel.collectionId != null
    var compact by remember { mutableStateOf(directory || member || prefs.getBoolean("compact", false)) }
    val columns = if (directory) 3 else if (compact) 4 else 2
    val grid = rememberLazyGridState()
    val target = remember { FocusRequester() }
    var pending by remember { mutableStateOf<Int?>(null) }
    val targetIndex = pending ?: state.focus
    LaunchedEffect(pending) {
        val index = pending ?: return@LaunchedEffect
        val row = index / columns
        val top = grid.firstVisibleItemIndex / columns
        if (row !in top..top + 1) {
            grid.scrollToItem((if (row < top) row else row - 1) * columns)
        }
        withFrameNanos { }
        target.tryRequestFocus()
        pending = null
    }
    val retry = remember { FocusRequester() }
    var panel by remember { mutableStateOf<Panel?>(null) }
    var returning by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        if (returning) {
            returning = false
            viewModel.refresh()
        }
    }
    LaunchedTvInitialFocus(state.loading, compact, state.items.isEmpty(), state.focusRevision) {
        if (state.loading) return@LaunchedTvInitialFocus
        if (state.items.isEmpty()) {
            retry.tryRequestFocus()
        } else {
            if (grid.layoutInfo.visibleItemsInfo.none { it.index == state.focus }) {
                grid.scrollToItem(state.focus)
                withFrameNanos { }
            }
            target.tryRequestFocus()
        }
    }
    val nearEnd by remember {
        derivedStateOf { (grid.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: -1) >= state.items.size - 8 }
    }
    LaunchedEffect(nearEnd, state.page, state.fetching) {
        if (nearEnd) viewModel.more()
    }
    val q = state.query
    Column(Modifier.fillMaxSize().background(AppChrome.Canvas).padding(horizontal = 38.dp, vertical = 4.dp)) {
        Row(Modifier.fillMaxWidth().height(54.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            AvControl("返回", Icons.AutoMirrored.Filled.ArrowBack, iconOnly = true, action = onBack)
            Text(viewModel.title, Modifier.weight(1f), color = AppChrome.TextPrimary, fontSize = 21.sp,
                fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (!directory) {
                if (!member) {
                    listOf("" to "全部影片", "continue" to "继续观看", "favorites" to "我的收藏").forEach { (tab, label) ->
                        if (!state.legacy || tab.isEmpty()) {
                            AvControl(label, selected = q.tab == tab, tab = true) { viewModel.change(q.copy(tab = tab)) }
                        }
                    }
                    AvControl(if (compact) "详细模式" else "海报模式") {
                        compact = !compact
                        prefs.edit().putBoolean("compact", compact).apply()
                    }
                }
                if (!state.legacy) AvControl("搜索", Icons.Default.Search, selected = q.keyword.isNotEmpty(), iconOnly = true) { panel = Panel.Search }
                AvControl(state.sort.label, Icons.AutoMirrored.Filled.Sort) { panel = Panel.Sort }
                if (!state.legacy) AvControl(filters[q.filter].takeIf { q.filter.isNotEmpty() } ?: "筛选", Icons.Default.Tune,
                    selected = q.filter.isNotEmpty()) { panel = Panel.Filter }
            }
            Text(if (directory) "${state.total} 个合集" else "${state.total} 部", color = accent, fontSize = 14.sp)
        }
        Box(Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.Center) {
            when {
                state.loading -> TvPageLoadingState(message = if (directory) "正在加载合集" else "正在加载片库")
                state.items.isEmpty() -> Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    val filtered = q.keyword.isNotEmpty() || q.filter.isNotEmpty() || q.tab.isNotEmpty()
                    val empty = when {
                        directory -> "暂无可观看的合集"
                        member && !filtered -> "该合集已下线或暂无可播放影片"
                        else -> "暂无匹配的影片"
                    }
                    Text(state.error ?: empty, color = AppChrome.TextMuted, fontSize = 18.sp)
                    Spacer(Modifier.height(14.dp))
                    AvControl(if (state.error != null || !filtered) "重试" else "清除筛选", modifier = Modifier.focusRequester(retry)) {
                        if (state.error != null || !filtered) viewModel.retry()
                        else viewModel.change(q.copy(tab = "", keyword = "", filter = ""))
                    }
                }
                else -> BoxWithConstraints(Modifier.fillMaxSize()) {
                    val height = (maxHeight - 36.dp) / 2
                    LazyVerticalGrid(
                        columns = GridCells.Fixed(columns), state = grid,
                        contentPadding = PaddingValues(10.dp),
                        horizontalArrangement = Arrangement.spacedBy(16.dp),
                        verticalArrangement = Arrangement.spacedBy(16.dp),
                    ) {
                        itemsIndexed(state.items, key = { _, card -> card.id }) { index, card ->
                            AvTile(card, baseUrl, accessToken,
                                modifier = Modifier.fillMaxWidth().height(height)
                                    .then(if (index == targetIndex) Modifier.focusRequester(target) else Modifier)
                                    .onFocusChanged { if (it.isFocused) viewModel.focus(index) }
                                    .onPreviewKeyEvent { event ->
                                        if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                                        val direction = when (event.key) {
                                            Key.DirectionDown -> 1
                                            Key.DirectionUp -> -1
                                            else -> return@onPreviewKeyEvent false
                                        }
                                        // 网格默认跨屏寻焦可能跳回第一列，按完整索引保留列号。
                                        val from = pending ?: index
                                        val next = tvAvMoveRow(from, direction, state.items.size, columns)
                                        if (next == from) return@onPreviewKeyEvent direction > 0 && state.fetching
                                        pending = next
                                        true
                                    },
                                compact = compact, directory = directory,
                                play = {
                                    viewModel.focus(index)
                                    returning = true
                                    if (directory) onCollection(card.id, card.code) else onPlay(card.id)
                                },
                                save = { viewModel.toggle(card.id) { Toast.makeText(context, it, Toast.LENGTH_SHORT).show() } },
                            )
                        }
                    }
                }
            }
        }
        Row(Modifier.fillMaxWidth().height(34.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            val hint = when {
                directory -> "方向键选择合集     确认查看影片"
                state.legacy -> "确认播放     长按确认查看简介     更新服务端后可使用完整片库功能"
                member -> "确认播放     长按确认查看简介与收藏     播放时按 ↑ 查看合集"
                else -> "确认播放     长按确认查看简介与收藏"
            }
            Text(hint, fontSize = 13.sp, color = AppChrome.TextMuted)
            if (q.keyword.isNotBlank()) Text("搜索「${q.keyword}」", Modifier.widthIn(max = 160.dp), color = accent,
                maxLines = 1, overflow = TextOverflow.Ellipsis, fontSize = 13.sp)
            Text(if (compact && !directory) state.items.getOrNull(state.focus)?.summary.orEmpty() else "",
                Modifier.weight(1f), color = AppChrome.TextSecondary, fontSize = 13.sp,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (state.items.isNotEmpty()) {
                if (state.error != null) AvControl("加载失败，重试", action = viewModel::retry)
                else if (state.fetching) CircularProgressIndicator(Modifier.size(18.dp), color = accent)
                Text("${state.focus + 1} / ${state.total}", color = AppChrome.TextSecondary, fontSize = 13.sp)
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
        selected -> accent
        else -> AppChrome.TextSecondary
    }
    val background = when {
        focused -> accent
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
            if (tab && selected && !focused) Spacer(Modifier.offset(y = 6.dp).size(22.dp, 2.dp).background(accent))
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun AvTile(
    item: TvAvCard, baseUrl: String, token: String, modifier: Modifier,
    compact: Boolean, directory: Boolean,
    play: () -> Unit, save: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val shape = AppChrome.SurfaceShape
    var showInfo by remember(item.id) { mutableStateOf(false) }
    // 仅有完整封面时先预留横图空间，再按实际加载的图片（包括备用图）调整。
    var wide by remember(item.id, item.poster, item.backdrop, baseUrl) {
        mutableStateOf(item.backdrop != null && item.coverFor(compact = false) == item.backdrop)
    }
    val trigger = remember(item.id) { FocusRequester() }
    var pressing by remember { mutableStateOf(false) }
    var longPress by remember { mutableStateOf(false) }
    val wash = remember(item.id) {
        val tones = listOf(0xFF283846, 0xFF2C3846, 0xFF362A36, 0xFF243831, 0xFF30314B)
        Brush.horizontalGradient(listOf(Color(tones[Math.floorMod(item.id.hashCode(), tones.size)]), AppChrome.SurfaceMuted.copy(1f)))
    }
    if (directory) {
        Column(modifier.focusRequester(trigger).onFocusChanged { focused = it.hasFocus }
            .scale(if (focused) 1.035f else 1f).clickable(onClick = play)) {
            Box(Modifier.fillMaxWidth().weight(1f), contentAlignment = Alignment.TopCenter) {
                Spacer(Modifier.fillMaxWidth(.84f).height(28.dp).background(AppChrome.Divider, shape))
                Spacer(Modifier.padding(top = 4.dp).fillMaxWidth(.92f).height(28.dp).background(AppChrome.SurfaceStrong, shape))
                Box(Modifier.padding(top = 9.dp).fillMaxSize().clip(shape).background(wash)
                    .then(if (focused) Modifier.border(2.dp, accent, shape) else Modifier)) {
                    AvPoster(item, baseUrl, token, compact = true)
                    Box(Modifier.matchParentSize().background(Brush.verticalGradient(.25f to Color.Transparent, 1f to AppChrome.Canvas.copy(.93f))))
                    Text("${item.count} 部", Modifier.align(Alignment.TopEnd).padding(10.dp)
                        .background(AppChrome.SurfaceElevated, AppChrome.PillShape).padding(horizontal = 9.dp, vertical = 4.dp),
                        color = AppChrome.TextPrimary, fontSize = 12.sp)
                    Text(item.code, Modifier.align(Alignment.BottomStart).padding(14.dp),
                        color = AppChrome.TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold,
                        maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            Row(Modifier.fillMaxWidth().padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(if (item.progress > 0) "已看 ${item.progress}%" else "查看合集", color = if (focused) accent else AppChrome.TextMuted,
                    fontSize = 13.sp, modifier = Modifier.weight(1f))
                Icon(Icons.Default.ChevronRight, null, Modifier.size(18.dp), tint = AppChrome.TextSecondary)
            }
        }
        return
    }
    Row(modifier.focusRequester(trigger).onFocusChanged {
            focused = it.isFocused
            if (!focused) pressing = false
        }
        .scale(if (compact && focused) 1.04f else 1f)
        .clip(shape).background(wash)
        .border(if (focused) 2.dp else 1.dp, if (focused) accent else AppChrome.TextPrimary.copy(.07f), shape)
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
                    val held = longPress || native.eventTime - native.downTime >= ViewConfiguration.getLongPressTimeout()
                    if (held) showInfo = true else play()
                }
            }
            true
        }
        .combinedClickable(interactionSource = remember { MutableInteractionSource() }, indication = null,
            onClick = play, onLongClickLabel = "查看作品信息",
            onLongClick = { showInfo = true })) {
        if (compact) {
            Column(Modifier.fillMaxSize()) {
                Box(Modifier.fillMaxWidth().weight(1f)) {
                    AvPoster(item, baseUrl, token, compact = true)
                    val badge = item.quality
                    if (badge.isNotBlank()) Text(badge,
                        Modifier.align(Alignment.TopEnd).padding(7.dp)
                            .background(Color.Black.copy(alpha = .8f), AppChrome.ChipShape).padding(horizontal = 6.dp, vertical = 2.dp),
                        fontSize = 12.sp, color = Color.White)
                    if (item.saved == true) Icon(Icons.Default.Favorite, "已收藏",
                        Modifier.align(Alignment.TopStart).padding(8.dp).size(18.dp), tint = accent)
                }
                Column(Modifier.fillMaxWidth().padding(horizontal = 9.dp, vertical = 6.dp)) {
                    Text(item.code, color = AppChrome.TextPrimary, fontSize = 15.sp,
                        fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(item.actors, color = AppChrome.TextSecondary, fontSize = 12.sp,
                        maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            return@Row
        }
        AvPoster(item, baseUrl, token, modifier = Modifier.fillMaxWidth(if (wide) .5f else .3f),
            showFooter = wide, onAspect = { wide = it })
        Column(Modifier.weight(1f).fillMaxHeight().padding(horizontal = 12.dp, vertical = 11.dp),
            verticalArrangement = Arrangement.SpaceBetween) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                Row(Modifier.weight(1f), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(item.code, Modifier.weight(1f, fill = false), color = AppChrome.TextPrimary,
                        fontSize = 19.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (item.quality.isNotBlank()) Text(item.quality, color = accent, fontSize = 11.sp,
                        modifier = Modifier.border(1.dp, AppChrome.Divider, AppChrome.ChipShape).padding(horizontal = 6.dp))
                }
                if (item.saved == true) Icon(Icons.Default.Favorite, "已收藏", Modifier.size(20.dp), tint = accent)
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
                Row(Modifier.background(if (focused) accent else AppChrome.TextSubtle.copy(alpha = .18f), AppChrome.PillShape)
                    .padding(horizontal = 13.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.PlayArrow, null, Modifier.size(19.dp), tint = ink)
                    Text(if (item.progress > 0) "继续播放" else "立即播放", color = ink, fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold, maxLines = 1)
                }
                Spacer(Modifier.weight(1f))
                if (!wide) AvReleaseDate(item.date)
            }
        }
    }
    // 浮层跟随网格的影片键，取消收藏导致卡片移除时，由片库恢复相邻项焦点。
    if (showInfo) {
        AvInfoDialog(item, baseUrl, token, wide, onAspect = { wide = it }, play = {
            showInfo = false
            play()
        }, save = save, dismiss = {
            showInfo = false
            trigger.tryRequestFocus()
        })
    }
}

@Composable
private fun AvReleaseDate(date: String) {
    if (date.isBlank()) return
    Icon(Icons.Default.DateRange, "发售日期", Modifier.size(14.dp), tint = AppChrome.TextMuted)
    Text(date, color = AppChrome.TextMuted, fontSize = 12.sp, maxLines = 1)
}

@Composable
private fun AvInfoDialog(
    item: TvAvCard, baseUrl: String, token: String, wide: Boolean, onAspect: (Boolean) -> Unit,
    play: () -> Unit, save: () -> Unit, dismiss: () -> Unit,
) {
    val density = LocalDensity.current
    Dialog(onDismissRequest = dismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        // 独立窗口沿用片库按 960 × 540 计算的密度。
        CompositionLocalProvider(LocalDensity provides density) {
            val scroll = rememberScrollState()
            val canScroll = scroll.maxValue in 1 until Int.MAX_VALUE
            val lineHeight = 24.sp
            val linePx = with(density) { lineHeight.toPx() }
            // 大字号下正文可能只露出一两行，每次滚动不超过可见区域。
            val step = minOf(2 * linePx, scroll.viewportSize * .8f)
            val playFocus = remember { FocusRequester() }
            val saveFocus = remember { FocusRequester() }
            LaunchedTvInitialFocus(item.id) { playFocus.tryRequestFocus() }

            Column(Modifier.width(if (wide) 800.dp else 710.dp).onPreviewKeyEvent { event ->
                // 阅读时保留当前操作焦点。到达首尾也消费方向键，避免切换到其他控件。
                when (event.key) {
                    Key.DirectionUp -> if (event.type == KeyEventType.KeyDown) scroll.dispatchRawDelta(-step)
                    Key.DirectionDown -> if (event.type == KeyEventType.KeyDown) scroll.dispatchRawDelta(step)
                    Key.DirectionLeft -> if (event.type == KeyEventType.KeyDown) playFocus.tryRequestFocus()
                    Key.DirectionRight -> if (event.type == KeyEventType.KeyDown && item.saved != null) saveFocus.tryRequestFocus()
                    else -> return@onPreviewKeyEvent false
                }
                true
            }, horizontalAlignment = Alignment.CenterHorizontally) {
                Row(Modifier.fillMaxWidth().height(364.dp)
                    .background(AppChrome.SurfaceMuted.copy(alpha = 1f), AppChrome.SurfaceShape)
                    .border(1.dp, AppChrome.Divider, AppChrome.SurfaceShape).padding(24.dp),
                    horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                    AvPoster(item, baseUrl, token, onAspect = onAspect,
                        modifier = Modifier.fillMaxWidth(if (wide) .43f else .35f).clip(AppChrome.ChipShape))
                    Column(Modifier.weight(1f).fillMaxHeight()) {
                        AvInfoHeader(item, dismiss)
                        Box(Modifier.fillMaxWidth().weight(1f).verticalScroll(scroll)) {
                            Text(item.summary, color = AppChrome.TextSecondary, fontSize = 15.sp, lineHeight = lineHeight)
                        }
                        Row(Modifier.fillMaxWidth().padding(top = 14.dp), verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            val pill = Modifier.background(Color.White.copy(alpha = .18f), AppChrome.PillShape)
                            AvControl(if (item.progress > 0) "继续播放" else "立即播放", Icons.Default.PlayArrow,
                                modifier = pill.focusRequester(playFocus), action = play)
                            if (item.saved != null) {
                                AvControl(if (item.saved) "取消收藏" else "收藏",
                                    if (item.saved) Icons.Default.Favorite else Icons.Default.FavoriteBorder,
                                    selected = item.saved, modifier = pill.focusRequester(saveFocus), action = save)
                            }
                            if (canScroll) {
                                Spacer(Modifier.weight(1f))
                                Text("${scroll.value * 100L / scroll.maxValue}%", color = AppChrome.TextMuted, fontSize = 12.sp)
                                AvInfoIcon(Icons.Default.KeyboardArrowUp, "向上滚动", scroll.canScrollBackward) {
                                    scroll.dispatchRawDelta(-step)
                                }
                                AvInfoIcon(Icons.Default.KeyboardArrowDown, "向下滚动", scroll.canScrollForward) {
                                    scroll.dispatchRawDelta(step)
                                }
                            }
                        }
                    }
                }
                val hints = buildList {
                    if (canScroll) add("↑ ↓ 滚动阅读")
                    if (item.saved != null) add("← → 选择操作")
                    add("返回关闭")
                }
                Text(hints.joinToString("     ·     "), Modifier.padding(top = 12.dp)
                    .background(AppChrome.Canvas.copy(alpha = .85f), AppChrome.PillShape)
                    .padding(horizontal = 16.dp, vertical = 6.dp), fontSize = 13.sp, color = AppChrome.TextSecondary)
            }
        }
    }
}

@Composable
private fun AvInfoHeader(item: TvAvCard, dismiss: () -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text("作品信息", Modifier.weight(1f), color = accent, fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold, letterSpacing = 1.sp)
        AvInfoIcon(Icons.Default.Close, "关闭简介", action = dismiss)
    }
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(item.code, Modifier.weight(1f, fill = false), color = AppChrome.TextPrimary,
            fontSize = 25.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
        if (item.quality.isNotBlank()) Text(item.quality, color = accent, fontSize = 11.sp,
            modifier = Modifier.border(1.dp, AppChrome.Divider, AppChrome.ChipShape).padding(horizontal = 6.dp))
    }
    Text(listOf(item.actors, item.date).filter { it.isNotBlank() }.joinToString("    ·    "),
        Modifier.padding(top = 5.dp), color = AppChrome.TextMuted, fontSize = 13.sp,
        maxLines = 1, overflow = TextOverflow.Ellipsis)
    HorizontalDivider(Modifier.padding(vertical = 12.dp), color = AppChrome.Divider)
}

@Composable
private fun AvInfoIcon(icon: ImageVector, label: String, enabled: Boolean = true, action: () -> Unit) {
    Icon(icon, label, Modifier.size(28.dp).clip(AppChrome.PillShape).background(Color.White.copy(alpha = .07f))
        .focusProperties { canFocus = false }.clickable(enabled = enabled, onClick = action).padding(5.dp),
        tint = if (enabled) AppChrome.TextPrimary else AppChrome.TextMuted.copy(alpha = .35f))
}

@Composable
internal fun TvAvDrawerArtwork(item: TvAvCard, baseUrl: String, token: String) {
    AvPoster(item, baseUrl, token, compact = true, artworkOnly = true)
}

@Composable
private fun AvPoster(
    item: TvAvCard, baseUrl: String, token: String, compact: Boolean = false,
    modifier: Modifier = Modifier.fillMaxWidth(),
    showFooter: Boolean = false, artworkOnly: Boolean = false, onAspect: (Boolean) -> Unit = {},
) {
    val context = LocalContext.current
    val preferred = item.coverFor(compact)
    val alternate = item.coverFor(!compact)?.takeUnless { it == preferred }
    var retry by remember(preferred, alternate, baseUrl, token) { mutableStateOf(false) }
    val path = (if (retry) alternate else preferred).orEmpty()
    val request = remember(path, item.id, item.count, baseUrl, token) {
        val url = resolveTvResourceUrl(baseUrl, path) ?: return@remember null
        ImageRequest.Builder(context).data(url).apply {
            if (path.startsWith("/api/v1/videos/${item.id}/av-images/") ||
                (item.count > 0 && (path.startsWith("/api/v1/videos/") ||
                    path.startsWith("/api/v1/av-collections/${item.id}/cover")))) {
                addHeader("Authorization", "Bearer $token")
            }
        }.build()
    }
    Box(modifier.fillMaxHeight().background(AppChrome.TextSubtle.copy(alpha = .16f))) {
        val footer = showFooter && (item.date.isNotBlank() || item.duration > 0)
        Column(Modifier.fillMaxSize()) {
            Box(Modifier.fillMaxWidth().weight(1f)) {
                if (request == null) EmptyPoster(artworkOnly)
                else SubcomposeAsyncImage(model = request, contentDescription = null, modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Crop,
                    onSuccess = {
                        val image = it.result.drawable
                        if (image.intrinsicWidth > 0 && image.intrinsicHeight > 0) {
                            onAspect(image.intrinsicWidth > image.intrinsicHeight)
                        }
                    },
                    onError = { if (!retry && alternate != null) retry = true },
                    error = { EmptyPoster(artworkOnly) })
            }
            if (footer) Row(Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 9.dp),
                horizontalArrangement = Arrangement.spacedBy(5.dp), verticalAlignment = Alignment.CenterVertically) {
                AvReleaseDate(item.date)
                Spacer(Modifier.weight(1f))
                if (item.duration > 0) Text(formatTvLongFormTime(item.duration * 1000L),
                    fontSize = 12.sp, color = AppChrome.TextSecondary, maxLines = 1)
            }
        }
        if (!artworkOnly && !footer && item.duration > 0) Text(formatTvLongFormTime(item.duration * 1000L),
            modifier = Modifier.align(Alignment.BottomEnd).padding(9.dp)
                .background(Color.Black.copy(alpha = .72f), AppChrome.ChipShape).padding(horizontal = 6.dp),
            fontSize = 12.sp, color = Color.White)
        if (!artworkOnly && item.progress > 0) Box(Modifier.align(Alignment.BottomStart).fillMaxWidth(item.progress / 100f)
            .height(4.dp).background(accent))
    }
}

@Composable
private fun EmptyPoster(artworkOnly: Boolean = false) {
    if (artworkOnly) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Icon(Icons.Default.LiveTv, null, Modifier.size(22.dp), tint = AppChrome.TextMuted)
        }
        return
    }
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(7.dp, Alignment.CenterVertically),
        horizontalAlignment = Alignment.CenterHorizontally) {
        Icon(Icons.Default.LiveTv, null, Modifier.size(31.dp), tint = AppChrome.TextSubtle)
        Text("暂无海报", fontSize = 13.sp, color = AppChrome.TextMuted)
    }
}
