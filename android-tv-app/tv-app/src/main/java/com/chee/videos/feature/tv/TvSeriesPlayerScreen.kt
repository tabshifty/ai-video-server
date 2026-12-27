package com.chee.videos.feature.tv

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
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
    quickPlay: Boolean,
    onExit: (showDetail: Boolean) -> Unit,
    model: TvSeriesViewModel = hiltViewModel(),
    detail: DetailViewModel = hiltViewModel(),
) = key(account, seriesId) {
    val preferences = LocalContext.current.getSharedPreferences("tv_series", android.content.Context.MODE_PRIVATE)
    var autoplay by remember { mutableStateOf(preferences.getBoolean("autoplay", true)) }
    var video by rememberSaveable { mutableStateOf(detail.videoId) }
    var restart by rememberSaveable { mutableStateOf(detail.startFromBeginning) }
    var quick by rememberSaveable { mutableStateOf(quickPlay) }
    var generation by remember { mutableIntStateOf(0) }
    var series by remember { mutableStateOf<TvSeries?>(null) }
    var drawer by remember { mutableStateOf(false) }
    var failure by remember { mutableStateOf(false) }
    var session by remember { mutableStateOf<TvSeriesSession?>(null) }

    fun switch(target: TvSeriesEpisode, fromStart: Boolean) {
        if (!target.playable || target.videoId == null) return
        session?.beforeSwitch()
        drawer = false
        session = null
        failure = false
        generation++
        video = target.videoId
        restart = fromStart
        quick = !fromStart
        detail.playCollectionVideo(video)
    }
    LaunchedEffect(generation) {
        val loaded = model.store.detail(account, seriesId).getOrNull()
        ensureActive()
        val ep = loaded?.episodes?.find { it.playable && it.videoId == video }
        if (loaded != null && loaded.episodes.any { it.playable }) series = loaded
        else if (loaded != null) series = null
        val opened = ep?.let { model.store.open(account, seriesId, it).getOrNull() }
        ensureActive()
        session = opened
        failure = opened == null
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
            onAction = { failure = false; generation++; detail.load() },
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
                    openDrawer = { drawer = true },
                    switch = { target, fromStart -> if (owner == generation) switch(target, fromStart) },
                ),
            )
        }
    }
    if (drawer && show != null) {
        Dialog(onDismissRequest = { drawer = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.CenterEnd) {
                Column(Modifier.fillMaxHeight().width(420.dp).background(AppChrome.Canvas.copy(.98f)).padding(24.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    val seasons = remember(show, current, opened) {
                        show.episodeOptions(if (current != null && opened != null) opened.current(current) else current)
                    }
                    var selected by remember {
                        mutableIntStateOf(current?.season ?: seasons.first { s -> s.episodes.any { it.playable } }.number)
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        TvActionButton(if (autoplay) "自动连播 · 开" else "自动连播 · 关", {
                            autoplay = !autoplay
                            preferences.edit().putBoolean("autoplay", autoplay).apply()
                        }, tone = TvActionButtonTone.Secondary)
                        Text("返回键关闭", color = AppChrome.TextSecondary)
                    }
                    TvLongFormEpisodePanel(seasons, selected, current?.id, { selected = it }) { option ->
                        drawer = false
                        if (!option.current) switch(show.episodes.first { it.id == option.id }, false)
                    }
                }
            }
        }
    }
}

internal fun TvSeries.episodeOptions(current: TvSeriesEpisode?) =
    episodes.groupBy { it.season }.map { (season, items) ->
        TvLongFormSeasonOption(season, "第 $season 季", items.map { row ->
            val ep = if (current?.id == row.id) current else row
            TvLongFormEpisodeOption(ep.id, ep.season, ep.number, ep.title, ep.watchProgress.percent,
                ep.playable, ep.id == current?.id, ep.watchLabel)
        })
    }

@Composable
internal fun BoxScope.TvSeriesCountdown(seconds: Int, target: TvSeriesEpisode, onCancel: () -> Unit) {
    BackHandler(onBack = onCancel)
    Text("$seconds 秒后播放 ${target.label}    ·    返回取消本次连播", color = Color.White,
        modifier = Modifier.align(Alignment.TopEnd).padding(32.dp)
            .background(AppChrome.Canvas.copy(.92f), AppChrome.ChipShape).padding(horizontal = 18.dp, vertical = 12.dp))
}
