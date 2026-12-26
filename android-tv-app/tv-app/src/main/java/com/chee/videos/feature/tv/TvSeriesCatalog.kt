package com.chee.videos.feature.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.*
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import coil.compose.AsyncImage
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.ui.*
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch

private val Ink = AppChrome.Canvas
private val PosterShape = AppChrome.SurfaceShape

private data class Shelf(val title: String, val shows: List<TvSeries>, val wall: Boolean = false)

private fun shelves(shows: List<TvSeries>, query: String, columns: Int) = buildList {
    if (query.isBlank()) {
        add(Shelf("继续追剧", shows.filter { it.resumeVideo != null }.sortedByDescending { it.watchedOrder }))
        add(Shelf("最近更新", shows.take(18)))
        add(Shelf("最近入库", shows.sortedByDescending { it.created }.take(18)))
        add(Shelf("我的收藏", shows.filter { it.favorite }))
    }
    shows.filter { it.title.contains(query.trim(), ignoreCase = true) }.chunked(columns).forEachIndexed { i, row ->
        add(Shelf(if (i != 0) "" else if (query.isBlank()) "全部电视剧" else "搜索结果", row, true))
    }
}.filter { it.shows.isNotEmpty() }

private fun TvSeries.byline() = listOfNotNull(
    year.takeIf { it > 0 }?.toString(),
    rating.takeIf { it > 0 }?.let { "%.1f 分".format(it) },
    genres.takeIf { it.isNotEmpty() }?.take(3)?.joinToString(" / "),
    if (completed) "已完结" else "连载中",
).joinToString("   ·   ")

@Composable
private fun Banner(base: String, show: TvSeries, content: @Composable BoxScope.() -> Unit) {
    Box(Modifier.fillMaxSize().background(Ink)) {
        AsyncImage(dramaImageUrl(base, show.backdrop.ifBlank { show.poster }), null,
            Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
        TvDetailBackdropShade()
        content()
    }
}

private val detailHorizontalShade = Brush.horizontalGradient(listOf(Ink, Ink.copy(.7f), Ink.copy(.1f)))
private val detailVerticalShade = Brush.verticalGradient(listOf(Color.Transparent, Ink.copy(.12f), Ink))

@Composable
internal fun BoxScope.TvDetailBackdropShade() {
    Box(Modifier.matchParentSize().background(detailHorizontalShade).background(detailVerticalShade))
}

@Composable
private fun Art(base: String, path: String, label: String, modifier: Modifier, progress: Int = 0) {
    Box(modifier.clip(PosterShape).background(AppChrome.SurfaceElevated), contentAlignment = Alignment.Center) {
        Text(label, color = AppChrome.TextMuted, maxLines = 2, modifier = Modifier.padding(12.dp))
        AsyncImage(dramaImageUrl(base, path), null, Modifier.fillMaxSize(), contentScale = ContentScale.Crop)
        if (progress > 0) {
            Box(Modifier.align(Alignment.BottomStart).fillMaxWidth(progress / 100f).height(4.dp).background(AppChrome.Accent))
        }
    }
}

@Composable
private fun Poster(
    base: String, show: TvSeries, resume: Boolean, modifier: Modifier, onFocused: () -> Unit, onClick: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    Column(modifier.onFocusChanged { focused = it.hasFocus; if (focused) onFocused() }
        .clickable(onClick = onClick)) {
        Art(base, if (resume) show.backdrop.ifBlank { show.poster } else show.poster, show.title,
            Modifier.fillMaxWidth().aspectRatio(if (resume) 1.78f else .69f)
                .then(if (focused) Modifier.border(2.dp, AppChrome.Accent, PosterShape) else Modifier))
        Spacer(Modifier.height(6.dp))
        Text(show.title, color = if (focused) AppChrome.Accent else Color.White, maxLines = 1,
            fontWeight = FontWeight.SemiBold, overflow = TextOverflow.Ellipsis, fontSize = 14.sp)
        val hint = if (resume) {
            "第 ${show.resumeSeason} 季 · 第 ${show.resumeNumber} 集" +
                if (show.resumeSeconds > 0) "  ${formatTvLongFormTime(show.resumeSeconds * 1000L)}" else "  下一集"
        } else show.year.takeIf { it > 0 }?.toString().orEmpty()
        Text(hint, color = AppChrome.TextMuted, maxLines = 1, fontSize = 12.sp)
    }
}

@Composable
internal fun TvSeriesCatalogScreen(
    base: String,
    account: String,
    content: FocusRequester,
    menu: FocusRequester,
    onDetail: (String) -> Unit,
    onResume: (String, String, Boolean) -> Unit,
    model: TvSeriesViewModel = hiltViewModel(),
) {
    var shows by remember { mutableStateOf<List<TvSeries>?>(null) }
    var error by remember { mutableStateOf(false) }
    var refresh by remember { mutableIntStateOf(0) }
    var query by rememberSaveable { mutableStateOf("") }
    var searching by rememberSaveable { mutableStateOf(false) }
    var savedShelf by rememberSaveable { mutableStateOf("") }
    var savedId by rememberSaveable { mutableStateOf("") }
    val list = rememberLazyListState()
    val searchFocus = remember { FocusRequester() }
    var restore by remember { mutableStateOf(true) }
    LaunchedEffect(refresh) {
        error = false
        val result = model.store.catalog(account)
        ensureActive()
        shows = result.getOrDefault(emptyList())
        error = result.isFailure
        restore = true
    }
    val items = shows
    if (items == null) {
        TvPageLoadingState("正在加载电视剧")
        return
    }
    if (items.isEmpty()) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(18.dp)) {
                Text(if (error) "电视剧加载失败" else "暂无可播放的电视剧", color = AppChrome.TextSecondary)
                TvActionButton("刷新", { refresh++ }, Modifier.focusRequester(content).focusProperties { up = menu })
            }
        }
        LaunchedTvInitialFocus(refresh) { content.tryRequestFocus() }
        return
    }
    BackHandler(searching) {
        query = ""
        searching = false
        savedShelf = ""
        restore = true
    }
    BoxWithConstraints(Modifier.fillMaxSize().background(Ink)) {
        val columns = ((maxWidth.value - 32) / 138).toInt().coerceAtLeast(3)
        val rows = remember(items, query, columns) { shelves(items, query, columns) }
        val featured = items.maxBy { it.rating }
        val targetRow = rows.indexOfFirst { shelf ->
            savedShelf == (if (shelf.wall) "全部" else shelf.title) && shelf.shows.any { it.id == savedId }
        }
        val hero = targetRow < 0
        LaunchedTvInitialFocus(rows, restore) {
            if (!restore) return@LaunchedTvInitialFocus
            val row = targetRow + 1
            if (list.layoutInfo.visibleItemsInfo.none { it.index == row }) list.scrollToItem(row)
            repeat(6) {
                withFrameNanos { }
                if (content.tryRequestFocus()) {
                    restore = false
                    return@LaunchedTvInitialFocus
                }
            }
            restore = false
        }
        LazyColumn(state = list, contentPadding = PaddingValues(bottom = 36.dp)) {
            item {
                Box(Modifier.fillMaxWidth().height(292.dp)) {
                    Banner(base, featured) {
                        Column(Modifier.align(Alignment.BottomStart).padding(start = 44.dp, bottom = 24.dp)
                            .fillMaxWidth(.88f), verticalArrangement = Arrangement.spacedBy(9.dp)) {
                            Text("电视剧    /    为你推荐", color = AppChrome.Accent, fontSize = 14.sp, fontWeight = FontWeight.Bold)
                            Text(featured.title, color = Color.White, fontWeight = FontWeight.Bold, fontSize = 32.sp,
                                maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(featured.byline(), color = AppChrome.TextSecondary, maxLines = 1, fontSize = 13.sp)
                            if (!searching) Text(featured.description, Modifier.fillMaxWidth(.72f), color = AppChrome.TextSecondary,
                                maxLines = 2, overflow = TextOverflow.Ellipsis, fontSize = 13.sp)
                            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                TvActionButton("查看详情", { onDetail(featured.id) },
                                    Modifier.then(if (hero) Modifier.focusRequester(content) else Modifier)
                                        .focusProperties { up = menu }.onFocusChanged { if (it.hasFocus) savedShelf = "" })
                                TvActionButton(if (searching) "结束搜索" else "搜索剧名", {
                                    searching = !searching
                                    query = ""
                                }, tone = TvActionButtonTone.Secondary)
                                TvActionButton("刷新", { refresh++ }, tone = TvActionButtonTone.Secondary)
                            }
                            if (searching) {
                                LaunchedEffect(Unit) {
                                    if (!restore) searchFocus.tryRequestFocus()
                                }
                                OutlinedTextField(query, { query = it }, singleLine = true,
                                    placeholder = { Text("输入剧名") }, modifier = Modifier.focusRequester(searchFocus))
                            }
                        }
                    }
                }
            }
            if (rows.isEmpty()) item { Text("未找到匹配的电视剧", Modifier.padding(24.dp), color = AppChrome.TextSecondary) }
            itemsIndexed(rows) { i, shelf ->
                val resume = shelf.title == "继续追剧"
                if (shelf.title.isNotBlank()) {
                    Text(shelf.title, Modifier.padding(start = 44.dp, top = 12.dp), color = Color.White,
                        fontSize = 18.sp, fontWeight = FontWeight.Bold)
                }
                val horizontal = rememberLazyListState()
                val target = shelf.shows.indexOfFirst { it.id == savedId }
                LaunchedEffect(restore, target) {
                    if (restore && i == targetRow && target >= 0 && horizontal.layoutInfo.visibleItemsInfo.none { it.index == target }) {
                        horizontal.scrollToItem(target)
                    }
                }
                LazyRow(state = horizontal, contentPadding = PaddingValues(horizontal = 44.dp, vertical = 12.dp),
                    horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                    itemsIndexed(shelf.shows, key = { _, show -> show.id }) { index, show ->
                        val width = if (resume) 210.dp else (this@BoxWithConstraints.maxWidth - 88.dp - 14.dp * (columns - 1)) / columns
                        Poster(base, show, resume,
                            Modifier.width(width).then(if (i == targetRow && index == target) Modifier.focusRequester(content) else Modifier),
                            onFocused = { savedShelf = if (shelf.wall) "全部" else shelf.title; savedId = show.id },
                            onClick = {
                                if (resume && show.resumeVideo != null) onResume(show.id, show.resumeVideo, show.resumeSeconds == 0)
                                else onDetail(show.id)
                            })
                    }
                }
            }
        }
    }
}

@Composable
internal fun TvSeriesDetailScreen(
    base: String,
    account: String,
    id: String,
    onPlay: (String, String, Boolean) -> Unit,
    onBack: () -> Unit,
    model: TvSeriesViewModel = hiltViewModel(),
) {
    BackHandler(onBack = onBack)
    var show by remember { mutableStateOf<TvSeries?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    var error by remember { mutableStateOf(false) }
    var selected by rememberSaveable { mutableStateOf("") }
    var season by rememberSaveable { mutableStateOf<Int?>(null) }
    var selectedOrder by rememberSaveable { mutableLongStateOf(0L) }
    var restoreEpisodes by rememberSaveable { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val actionFocus = remember { FocusRequester() }
    val epFocus = remember { FocusRequester() }
    LaunchedEffect(refresh) {
        error = false
        val result = model.store.detail(account, id)
        ensureActive()
        val series = result.getOrNull()
        if (series != null && series.watchedOrder > selectedOrder) {
            selected = ""
            season = null
            selectedOrder = series.watchedOrder
        }
        show = series
        error = series?.preferred() == null
    }
    val series = show
    if (error) {
        TvErrorState(message = "剧集暂不可用，请刷新后重试", onAction = { refresh++ }, focusActions = true,
            secondaryActionLabel = "返回", onSecondaryAction = onBack)
        return
    }
    if (series == null) {
        TvPageLoadingState("正在加载剧集")
        return
    }
    val target = series.preferred(selected, season) ?: return
    val list = series.episodes.filter { it.season == target.season }
    val seasons = series.episodes.map { it.season }.distinct()
    val index = list.indexOf(target)
    val rowState = rememberLazyListState(index)
    val seasonState = rememberLazyListState(seasons.indexOf(target.season))
    LaunchedTvInitialFocus(series.id, target.season) {
        if (seasonState.layoutInfo.visibleItemsInfo.none { it.index == seasons.indexOf(target.season) }) {
            seasonState.scrollToItem(seasons.indexOf(target.season))
        }
        rowState.scrollToItem(index)
        withFrameNanos { }
        if (!restoreEpisodes || !epFocus.tryRequestFocus()) actionFocus.tryRequestFocus()
    }
    fun play(ep: TvSeriesEpisode, restart: Boolean, fromEpisode: Boolean = false) {
        selected = ep.id
        season = ep.season
        restoreEpisodes = fromEpisode
        onPlay(series.id, requireNotNull(ep.videoId), restart)
    }
    Banner(base, series) {
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 40.dp, vertical = 28.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(series.byline(), color = AppChrome.Accent, fontSize = 15.sp)
            Text(series.title, color = Color.White, fontSize = 32.sp, fontWeight = FontWeight.Bold, maxLines = 2)
            if (series.description.isNotBlank()) Text(series.description, color = AppChrome.TextSecondary,
                maxLines = 3, overflow = TextOverflow.Ellipsis, modifier = Modifier.fillMaxWidth(.72f))
            if (series.actors.isNotEmpty()) Text("主演   " + series.actors.take(8).joinToString("  /  "),
                color = Color.White, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                val seconds = target.resumeSeconds
                val start = if (seconds > 0) "继续第 ${target.number} 集 · ${formatTvLongFormTime(seconds * 1000L)}" else "开始播放"
                TvActionButton(start, { play(target, false) }, Modifier.focusRequester(actionFocus))
                TvActionButton("从头播放", { play(target, true) }, tone = TvActionButtonTone.Secondary)
                TvActionButton(if (series.favorite) "取消收藏" else "收藏整剧", {
                    if (!saving) scope.launch {
                        saving = true
                        val result = model.store.favorite(account, id, !series.favorite)
                        ensureActive()
                        if (result.isSuccess) show = series.copy(favorite = !series.favorite)
                        else android.widget.Toast.makeText(context, "收藏更新失败，请重试", android.widget.Toast.LENGTH_SHORT).show()
                        saving = false
                    }
                }, tone = TvActionButtonTone.Secondary)
                TvActionButton("刷新", { refresh++ }, tone = TvActionButtonTone.Secondary)
            }
            LazyRow(state = seasonState, horizontalArrangement = Arrangement.spacedBy(10.dp),
                contentPadding = PaddingValues(6.dp)) {
                items(seasons) { n ->
                    TvActionButton("第 $n 季", {
                        season = n
                        restoreEpisodes = true
                        if (target.season == n) epFocus.tryRequestFocus()
                    }, tone = if (target.season == n) TvActionButtonTone.Primary else TvActionButtonTone.Secondary,
                        enabled = series.episodes.any { it.season == n && it.playable }, focusableWhenDisabled = false)
                }
            }
            LazyRow(state = rowState, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                items(list, key = { it.id }) { ep ->
                    var focused by remember { mutableStateOf(false) }
                    Column(Modifier.width(198.dp).then(if (ep.id == target.id) Modifier.focusRequester(epFocus) else Modifier)
                        .onFocusChanged { focused = it.hasFocus; if (focused) selected = ep.id }
                        .clickable(enabled = ep.playable) { play(ep, false, true) }) {
                        Art(base, ep.still.ifBlank { series.backdrop.ifBlank { series.poster } }, "第 ${ep.number} 集",
                            Modifier.fillMaxWidth().aspectRatio(1.78f)
                                .then(if (focused) Modifier.border(2.dp, AppChrome.Accent, PosterShape) else Modifier), ep.progress)
                        Text("第 ${ep.number} 集  ${ep.title}", maxLines = 1, overflow = TextOverflow.Ellipsis,
                            color = if (ep.id == target.id) AppChrome.Accent else if (ep.playable) Color.White else AppChrome.TextMuted)
                        Text(when {
                            !ep.playable -> "缺集"
                            ep.completed -> "已看完"
                            ep.resumeSeconds > 0 -> "已看 ${formatTvLongFormTime(ep.resumeSeconds * 1000L)}"
                            else -> "未观看"
                        }, color = AppChrome.TextSecondary, fontSize = 13.sp)
                    }
                }
            }
            if (target.description.isNotBlank()) Text(target.description, color = AppChrome.TextSecondary, maxLines = 3)
        }
    }
}
