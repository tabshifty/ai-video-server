package com.chee.videos.feature.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.ui.*
import com.chee.videos.feature.detail.DetailViewModel
import kotlinx.coroutines.ensureActive

internal data class SeriesPlayback(
    val episode: TvSeriesEpisode,
    val show: TvSeries,
    val history: TvSeriesSession,
    val restart: Boolean,
    val quickPlay: Boolean,
    val drawer: Boolean,
    val autoplay: Boolean,
    val skipSettings: TvSkipSettings,
    val continuous: Boolean,
    val advance: (TvMedia3PlaybackSnapshot) -> Unit,
    val openDrawer: () -> Unit,
    val switch: (TvSeriesEpisode, Boolean) -> Unit,
) {
    val next = show.next(episode)
    val title = "${show.title} · ${episode.label}  ${episode.title}".trim()
}

@Composable
internal fun TvSeriesPlayerScreen(
    account: String,
    seriesId: String,
    baseUrl: String,
    quickPlay: Boolean,
    onExit: (showDetail: Boolean) -> Unit,
    model: TvSeriesViewModel = hiltViewModel(),
    detail: DetailViewModel = hiltViewModel(),
) = key(account, seriesId) {
    val preferences = LocalContext.current.getSharedPreferences("tv_series", android.content.Context.MODE_PRIVATE)
    var autoplay by remember { mutableStateOf(preferences.getBoolean("autoplay", true)) }
    val prefix = "skip|$account"
    var skipSettings by remember {
        fun mode(kind: String): TvSkipMode {
            val stored = preferences.getString(prefix + kind, null)
            return TvSkipMode.entries.firstOrNull { it.name == stored } ?: TvSkipMode.Auto
        }
        mutableStateOf(TvSkipSettings(mode("intro"), mode("recap"), mode("credits"),
            preferences.getBoolean(prefix + "keepFirst", true)))
    }
    var video by rememberSaveable { mutableStateOf(detail.videoId) }
    var restart by rememberSaveable { mutableStateOf(detail.startFromBeginning) }
    var quick by rememberSaveable { mutableStateOf(quickPlay) }
    var generation by remember { mutableIntStateOf(0) }
    var series by remember { mutableStateOf<TvSeries?>(null) }
    var drawer by remember { mutableStateOf(false) }
    var failure by remember { mutableStateOf(false) }
    var session by remember { mutableStateOf<TvSeriesSession?>(null) }
    var previous by remember { mutableStateOf<TvSeriesEpisode?>(null) }

    fun switch(target: TvSeriesEpisode, fromStart: Boolean, finished: TvMedia3PlaybackSnapshot? = null) {
        if (!target.playable || target.videoId.isNullOrBlank()) return
        // 只有自然播完和片尾倒计时到期走此路径。选集、手动下一集、重播都清除连播来源。
        previous = if (session?.beforeSwitch(finished) == true) series?.episodes?.find { it.videoId == video } else null
        drawer = false
        session = null
        failure = false
        generation++
        video = target.videoId
        restart = fromStart
        quick = !fromStart
    }
    LaunchedEffect(generation) {
        val expected = series?.episodes?.find { it.videoId == video }
        val loaded = model.store.detail(account, seriesId).getOrNull()
        ensureActive()
        val ep = loaded?.playbackEpisode(video, expected)
        if (loaded != null && loaded.episodes.any { it.playable }) series = loaded
        else if (loaded != null) series = null
        val opened = ep?.let {
            detail.playCollectionVideo(video)
            model.store.open(account, seriesId, it).getOrNull()
        }
        ensureActive()
        session = opened
        failure = opened == null
        if (failure || expected?.revision != ep?.revision) previous = null
    }
    val show = series
    val opened = session
    val current = show?.episodes?.find { it.videoId == video }
    val onBack = {
        val progress = current?.let { opened?.current(it)?.watchProgress }
        opened?.beforeSwitch()
        onExit(progress?.finished == true || (quick && progress?.offerContinueAtEnd == true))
    }
    BackHandler(onBack = onBack)
    when {
        failure -> TvErrorState(
            message = "这一集暂时无法播放，请重试或选择其他集", focusActions = true,
            onAction = { failure = false; generation++ },
            secondaryActionLabel = "返回", onSecondaryAction = onBack,
            tertiaryActionLabel = if (show != null) "选集" else null, onTertiaryAction = { drawer = true },
        )
        show == null || opened == null || current == null -> TvLongFormStartupLoadingCanvas()
        else -> key(generation) {
            val owner = generation
            TvLongFormPlayerScreen(
                onBack = onBack,
                viewModel = detail,
                series = SeriesPlayback(
                    episode = current,
                    show = show,
                    history = opened,
                    restart = restart,
                    quickPlay = quick,
                    drawer = drawer,
                    autoplay = autoplay,
                    skipSettings = skipSettings,
                    continuous = show.continuesFrom(previous, current),
                    advance = { snapshot ->
                        if (owner == generation && autoplay && !drawer) {
                            show.next(current)?.let { switch(it, true, snapshot) }
                        }
                    },
                    openDrawer = { drawer = true },
                    switch = { target, fromStart -> if (owner == generation) switch(target, fromStart) },
                ),
            )
        }
    }
    if (drawer && show != null) {
        var settingsOpen by remember { mutableStateOf(false) }
        val seasons = remember(show, current, opened, baseUrl) {
            show.episodeOptions(if (current != null && opened != null) opened.current(current) else current, baseUrl)
        }
        var selected by remember {
            mutableIntStateOf(current?.season ?: seasons.first { s -> s.episodes.any { it.playable } }.number)
        }
        val count = seasons.firstOrNull { it.number == selected }?.episodes?.size ?: 0
        TvPlaybackDrawer(
            heading = if (settingsOpen) "跳过设置" else "选集",
            summary = if (settingsOpen) "" else "共 $count 集",
            title = if (failure || current == null) "" else show.title,
            subtitle = current?.let { "${it.label}　${it.title}".trim() }.orEmpty(),
            hint = when {
                settingsOpen -> ""
                seasons.size > 1 -> "↑↓ 选集　←→ 换季　确定播放　返回关闭"
                else -> "↑↓ 选集　确定播放　返回关闭"
            },
            onClose = { if (settingsOpen) settingsOpen = false else drawer = false },
        ) {
            if (settingsOpen) {
                SkipSettingsPanel(skipSettings) { next ->
                    skipSettings = next
                    preferences.edit().putString(prefix + "intro", next.intro.name)
                        .putString(prefix + "recap", next.recap.name)
                        .putString(prefix + "credits", next.credits.name)
                        .putBoolean(prefix + "keepFirst", next.keepFirst).apply()
                }
            } else {
                TvLongFormEpisodePanel(seasons, selected, current?.id, { selected = it },
                    onSelectEpisode = { option ->
                        drawer = false
                        if (!option.current || failure) switch(show.episodes.first { it.id == option.id }, false)
                    },
                ) {
                    TvDrawerButton({
                        autoplay = !autoplay
                        preferences.edit().putBoolean("autoplay", autoplay).apply()
                    }, Modifier.semantics { stateDescription = if (autoplay) "已开启" else "已关闭" }) {
                        Text("自动连播", color = Color.White, fontSize = 12.sp)
                        Box(Modifier.size(23.dp, 14.dp).background(if (autoplay) AppChrome.Accent else AppChrome.TextSubtle,
                            AppChrome.PillShape).padding(2.dp),
                            contentAlignment = if (autoplay) Alignment.CenterEnd else Alignment.CenterStart) {
                            Box(Modifier.size(10.dp).background(if (autoplay) AppChrome.Canvas else Color.White, AppChrome.PillShape))
                        }
                    }
                    TvDrawerButton({ settingsOpen = true }) {
                        Icon(Icons.Default.Tune, null, Modifier.size(15.dp), tint = Color.White)
                        Text("跳过设置", color = Color.White, fontSize = 12.sp)
                    }
                }
            }
        }
    }
}

@Composable
private fun SkipSettingsPanel(settings: TvSkipSettings, update: (TvSkipSettings) -> Unit) {
    val first = remember { FocusRequester() }
    LaunchedTvInitialFocus(first) { first.tryRequestFocus() }
    Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("确定键切换选项，返回键回到选集", color = AppChrome.TextSecondary)
        val button = Modifier.fillMaxWidth()
        val tone = TvActionButtonTone.Secondary
        TvActionButton("片头 · ${settings.intro.label}", { update(settings.copy(intro = settings.intro.next())) },
            button.focusRequester(first), tone)
        TvActionButton("上集回放 · ${settings.recap.label}", { update(settings.copy(recap = settings.recap.next())) },
            button, tone)
        TvActionButton("片尾 · ${settings.credits.label}", { update(settings.copy(credits = settings.credits.next())) },
            button, tone)
        TvActionButton("保留每季首集片头 · ${if (settings.keepFirst) "开" else "关"}",
            { update(settings.copy(keepFirst = !settings.keepFirst)) }, button, tone)
        Text("自动跳过仅适用于已确认的片段。上集回放只在连续追剧时自动跳过，其余情况可手动跳过。",
            color = AppChrome.TextSecondary, style = MaterialTheme.typography.bodyMedium)
    }
}

internal fun TvSeries.episodeOptions(current: TvSeriesEpisode?, baseUrl: String = "") =
    episodes.groupBy { it.season }.map { (season, items) ->
        TvLongFormSeasonOption(season, "第 $season 季", items.map { row ->
            val ep = if (current?.id == row.id) current else row
            TvLongFormEpisodeOption(ep.id, ep.season, ep.number, ep.title, ep.watchProgress.percent,
                ep.playable, ep.id == current?.id, ep.watchLabel,
                resolveTvResourceUrl(baseUrl, ep.still.ifBlank { backdrop.ifBlank { poster } }))
        })
    }

@Composable
internal fun BoxScope.TvSeriesCountdown(seconds: Int, target: TvSeriesEpisode, onCancel: () -> Unit) {
    BackHandler(onBack = onCancel)
    Text("$seconds 秒后播放 ${target.label}    ·    返回取消本次连播", color = Color.White,
        modifier = Modifier.align(Alignment.TopEnd).padding(32.dp)
            .background(AppChrome.Canvas.copy(.92f), AppChrome.ChipShape).padding(horizontal = 18.dp, vertical = 12.dp))
}
