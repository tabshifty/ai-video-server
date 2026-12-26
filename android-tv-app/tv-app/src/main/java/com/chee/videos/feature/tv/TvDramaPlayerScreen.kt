@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.view.KeyEvent as AndroidKeyEvent
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.ProgressiveMediaSource
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import coil.compose.AsyncImage
import com.chee.videos.core.model.TvDramaDetail
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.KeepScreenOnEffect
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.tryRequestFocus
import kotlinx.coroutines.delay

@Composable
fun TvDramaPlayerScreen(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    viewModel: TvDramaPlayerViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current
    val sourceFactory = rememberTvPlaybackDataSource(accessToken)
    val player = remember { ExoPlayer.Builder(context).build().apply { repeatMode = Player.REPEAT_MODE_OFF } }
    val focus = remember { FocusRequester() }
    var panel by remember { mutableStateOf(false) }
    var speed by remember { mutableStateOf(1f) }
    LaunchedEffect(speed) { player.setPlaybackSpeed(speed) }
    var paused by remember { mutableStateOf(false) }
    var ended by remember { mutableStateOf(false) }
    var rendered by remember { mutableStateOf(false) }
    var buffering by remember { mutableStateOf(true) }
    var playerError by remember { mutableStateOf<String?>(null) }
    var hint by remember { mutableStateOf("") }
    var chromeTick by remember { mutableLongStateOf(0) }
    var showChrome by remember { mutableStateOf(true) }
    var positionMs by remember { mutableLongStateOf(0) }
    var durationMs by remember { mutableLongStateOf(0) }
    val offset = remember { Animatable(0f) }
    val viewportHeightPx = with(LocalDensity.current) { LocalConfiguration.current.screenHeightDp.dp.toPx() }
    val episode = state.episode
    val token = episode?.let { "${it.videoId}:${state.attempt}" }
    val reportFailure by rememberUpdatedState(LocalPlaybackErrors.current)
    val activeToken by rememberUpdatedState(token)
    val latestOnBack by rememberUpdatedState(onBack)
    val latestIndex by rememberUpdatedState(state.index)
    val latestCount by rememberUpdatedState(state.detail?.episodes?.size ?: 0)

    fun reveal(message: String = "") {
        hint = message
        showChrome = true
        chromeTick++
    }
    fun saveSnapshot(completed: Boolean = ended) {
        if (episode != null && player.currentMediaItem?.mediaId == token) {
            viewModel.record(episode.videoId, player.currentPosition, completed || player.playbackState == Player.STATE_ENDED)
        }
    }
    fun back() {
        if (panel) panel = false else { saveSnapshot(); latestOnBack() }
    }
    BackHandler { back() }

    LaunchedTvInitialFocus(panel, state.loading) {
        if (!panel && !state.loading) focus.tryRequestFocus()
    }
    LaunchedEffect(state.removed) {
        if (state.removed) {
            Toast.makeText(context, "短剧或当前集已不可用", Toast.LENGTH_SHORT).show()
            latestOnBack()
        }
    }
    LaunchedEffect(chromeTick) {
        showChrome = true
        delay(3_000)
        showChrome = false
    }
    LaunchedEffect(state.attempt) {
        if (episode != null) {
            offset.snapTo(if (state.attempt > 1) state.direction * viewportHeightPx else 0f)
            offset.animateTo(0f, tween(200))
            reveal()
        }
    }

    // 每个播放尝试单独绑定监听器；旧请求与旧事件均不能推进新集。
    if (episode != null && !state.loading && state.error == null) {
        DisposableEffect(token, player) {
            val boundToken = token
            val boundVideoId = episode.videoId
            val codecs = TvCodecState()
            ended = false
            paused = false
            rendered = false
            buffering = true
            playerError = null
            positionMs = state.startMs
            val listener = object : Player.Listener {
                private fun current() = activeToken == boundToken && player.currentMediaItem?.mediaId == boundToken
                override fun onRenderedFirstFrame() { if (current()) rendered = true }
                override fun onPlaybackStateChanged(playbackState: Int) {
                    if (!current()) return
                    buffering = playbackState == Player.STATE_BUFFERING
                    if (playbackState == Player.STATE_ENDED) {
                        ended = true
                        viewModel.record(boundVideoId, player.currentPosition, true)
                        if (latestIndex + 1 < latestCount) viewModel.select(latestIndex + 1)
                        else reveal("已看完")
                    }
                }
                override fun onPlayerError(error: PlaybackException) {
                    if (!current()) return
                    buffering = false
                    reportFailure(tvFailure(boundVideoId, "drama", player.currentPosition,
                        state.retries, error.errorCodeName, error.cause, codecs.snapshot(error)))
                    playerError = "播放失败，按确定键重试；上下键切集"
                    reveal()
                }
            }
            player.addListener(listener)
            player.addAnalyticsListener(TvCodecEvents)
            val item = MediaItem.Builder().setMediaId(boundToken.orEmpty()).setTag(codecs)
                .setUri(buildTvShortPlaybackSourceUrl(baseUrl, boundVideoId)).build()
            player.setMediaSource(ProgressiveMediaSource.Factory(sourceFactory).createMediaSource(item), state.startMs)
            player.prepare()
            player.playWhenReady = lifecycle.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
            onDispose {
                if (player.currentMediaItem?.mediaId == boundToken) {
                    viewModel.record(boundVideoId, player.currentPosition, player.playbackState == Player.STATE_ENDED)
                }
                player.removeListener(listener)
                player.removeAnalyticsListener(TvCodecEvents)
                player.stop()
                player.clearMediaItems()
            }
        }
    }
    LaunchedEffect(token, state.loading) {
        var ticks = 0
        while (true) {
            delay(500)
            if (player.currentMediaItem?.mediaId == token && episode != null) {
                positionMs = player.currentPosition.coerceAtLeast(0)
                durationMs = player.duration.coerceAtLeast(0)
                ticks++
                if (ticks % 10 == 0 && player.isPlaying) saveSnapshot()
            }
        }
    }
    val currentSave by rememberUpdatedState({ saveSnapshot() })
    LaunchedEffect(panel) {
        if (panel) player.pause()
        else if (!paused && !ended && playerError == null && episode != null &&
            lifecycle.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) player.play()
    }
    val currentlyPaused by rememberUpdatedState(paused || panel)
    DisposableEffect(player, lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_PAUSE -> { currentSave(); player.pause() }
                Lifecycle.Event.ON_RESUME -> if (!currentlyPaused && player.playbackState != Player.STATE_ENDED && player.playerError == null) player.play()
                else -> Unit
            }
        }
        lifecycle.lifecycle.addObserver(observer)
        onDispose { lifecycle.lifecycle.removeObserver(observer) }
    }
    DisposableEffect(player) { onDispose { currentSave(); player.release() } }
    KeepScreenOnEffect(enabled = !paused && !ended && playerError == null && episode != null)
    TvScreensaverPlaybackEffect(busy = state.loading || (!paused && !ended && playerError == null && episode != null))

    Box(Modifier.fillMaxSize().background(Color.Black)
        .focusRequester(focus)
        .onPreviewKeyEvent { event ->
            val key = event.nativeKeyEvent
            if (key.action != AndroidKeyEvent.ACTION_DOWN) return@onPreviewKeyEvent false
            when (key.keyCode) {
                AndroidKeyEvent.KEYCODE_BACK, AndroidKeyEvent.KEYCODE_ESCAPE -> { if (key.repeatCount == 0) back(); true }
                AndroidKeyEvent.KEYCODE_MENU -> { if (key.repeatCount == 0 && state.detail != null) panel = !panel; true }
                AndroidKeyEvent.KEYCODE_DPAD_UP, AndroidKeyEvent.KEYCODE_DPAD_DOWN -> {
                    if (key.repeatCount == 0) {
                        val next = state.index + if (key.keyCode == AndroidKeyEvent.KEYCODE_DPAD_DOWN) 1 else -1
                        saveSnapshot()
                        if (!viewModel.select(next)) reveal(if (next < 0) "已经是第一集" else "已经是最后一集")
                    }
                    true
                }
                AndroidKeyEvent.KEYCODE_DPAD_LEFT, AndroidKeyEvent.KEYCODE_DPAD_RIGHT -> {
                    if (player.currentMediaItem?.mediaId == token && playerError == null && player.duration > 0) {
                        val target = dramaSeekTarget(player.currentPosition, player.duration, key.keyCode == AndroidKeyEvent.KEYCODE_DPAD_RIGHT)
                        player.seekTo(target)
                        positionMs = target
                        ended = false
                        reveal("${target / 1_000} / ${player.duration / 1_000} 秒")
                    }
                    true
                }
                AndroidKeyEvent.KEYCODE_DPAD_CENTER, AndroidKeyEvent.KEYCODE_ENTER, AndroidKeyEvent.KEYCODE_NUMPAD_ENTER -> {
                    if (key.repeatCount == 0 && !state.loading) {
                        if (playerError != null || state.error != null) {
                            val retryAt = positionMs
                            saveSnapshot()
                            viewModel.retry(retryAt)
                        } else if (ended) {
                            viewModel.select(state.index)
                        } else {
                            paused = !paused
                            player.playWhenReady = !paused && lifecycle.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
                            saveSnapshot()
                            reveal(if (paused) "已暂停" else "继续播放")
                        }
                    }
                    true
                }
                else -> false
            }
        }.focusable()) {
        Box(Modifier.fillMaxSize().graphicsLayer { translationY = offset.value }) {
            AndroidView(factory = { ctx -> PlayerView(ctx).apply {
                useController = false
                resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                setShutterBackgroundColor(android.graphics.Color.BLACK)
                this.player = player
                isFocusable = false
                descendantFocusability = android.view.ViewGroup.FOCUS_BLOCK_DESCENDANTS
            } }, update = { it.player = player }, modifier = Modifier.fillMaxSize())
            if (!rendered && episode != null) {
                AsyncImage(model = dramaImageUrl(baseUrl, episode.thumbnailUrl), contentDescription = null,
                    contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize().background(Color.Black))
            }
        }
        if (state.loading || (buffering && playerError == null && state.error == null)) {
            CircularProgressIndicator(Modifier.align(Alignment.Center))
        }
        val problem = state.error ?: playerError
        if (problem != null) Text(problem, color = Color.White,
            modifier = Modifier.align(Alignment.Center).background(Color.Black.copy(alpha = .8f)).padding(24.dp))
        if (showChrome || paused || ended || panel) {
            Column(Modifier.align(Alignment.BottomStart).fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, AppChrome.Canvas.copy(.96f))))
                .padding(horizontal = 44.dp, vertical = 28.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("短剧   /   第 ${episode?.episodeNo ?: "—"} 集   ·   共 ${state.detail?.episodes?.size ?: 0} 集",
                    color = AppChrome.Accent, style = MaterialTheme.typography.titleSmall)
                Text(state.detail?.title.orEmpty(), color = AppChrome.TextPrimary, maxLines = 1,
                    style = MaterialTheme.typography.headlineMedium)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(if (ended) "已看完" else hint, color = AppChrome.TextPrimary)
                    Spacer(Modifier.weight(1f))
                    Text("${formatTvLongFormTime(positionMs)}  /  ${formatTvLongFormTime(durationMs)}", color = AppChrome.TextPrimary)
                }
                Box(Modifier.fillMaxWidth().height(4.dp).background(AppChrome.Divider, AppChrome.PillShape)) {
                    Spacer(Modifier.fillMaxWidth((positionMs.toFloat() / durationMs.coerceAtLeast(1)).coerceIn(0f, 1f))
                        .fillMaxHeight().background(AppChrome.ActionGradient, AppChrome.PillShape))
                }
                Text("↑ ↓ 切换集数      ← → 快退或快进 5 秒      确定 暂停或继续      菜单 选集和倍速", color = AppChrome.TextSecondary)
            }
        }
        if (panel && state.detail != null) {
            DramaEpisodePanel(state.detail!!, state.index, speed = speed, onSpeed = { speed = it }, onDismiss = { panel = false }, onSelect = {
                saveSnapshot()
                viewModel.select(it)
                panel = false
            })
        }
    }
}

@Composable
internal fun DramaEpisodePanel(
    detail: TvDramaDetail,
    selected: Int,
    speed: Float? = null,
    onSpeed: (Float) -> Unit = {},
    onDismiss: () -> Unit,
    onSelect: (Int) -> Unit,
) {
    val focus = remember { FocusRequester() }
    val grid = rememberLazyGridState(initialFirstVisibleItemIndex = (selected / 6) * 6)
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(Modifier.width(700.dp).heightIn(max = 450.dp), shape = AppChrome.SurfaceShape, color = AppChrome.CanvasRaised) {
            Column(Modifier.padding(24.dp)) {
                Text("选集 · ${detail.title}", color = Color.White, style = MaterialTheme.typography.titleLarge)
                if (speed != null) {
                    Row(Modifier.padding(top = 10.dp), horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalAlignment = Alignment.CenterVertically) {
                        Text("倍速", color = AppChrome.TextSecondary, fontSize = 14.sp)
                        tvPlaybackSpeeds.forEach { rate ->
                            var focused by remember { mutableStateOf(false) }
                            Button({ onSpeed(rate) }, Modifier.onFocusChanged { focused = it.hasFocus },
                                elevation = null,
                                contentPadding = PaddingValues(horizontal = 8.dp),
                                border = if (focused) BorderStroke(2.dp, AppChrome.TextPrimary) else null,
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = if (speed == rate) AppChrome.Accent else AppChrome.SurfaceStrong,
                                    contentColor = if (speed == rate) AppChrome.Canvas else AppChrome.TextPrimary)) {
                                Text(speedLabel(rate), fontSize = 13.sp)
                            }
                        }
                    }
                }
                Spacer(Modifier.height(16.dp))
                LazyVerticalGrid(columns = GridCells.Fixed(6), state = grid,
                    horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    itemsIndexed(detail.episodes, key = { _, episode -> episode.videoId }) { index, episode ->
                        var focused by remember { mutableStateOf(false) }
                        Button(onClick = { onSelect(index) },
                            modifier = Modifier.then(if (index == selected) Modifier.focusRequester(focus) else Modifier)
                                .onFocusChanged { focused = it.hasFocus },
                            elevation = null,
                            contentPadding = PaddingValues(horizontal = 4.dp),
                            border = if (focused) BorderStroke(2.dp, AppChrome.TextPrimary) else null,
                            colors = ButtonDefaults.buttonColors(containerColor = if (index == selected) AppChrome.Accent else AppChrome.SurfaceStrong,
                                contentColor = if (index == selected) AppChrome.Canvas else AppChrome.TextPrimary)) {
                            Text("第${episode.episodeNo}集")
                        }
                    }
                }
            }
        }
        LaunchedTvInitialFocus(Unit) {
            repeat(3) {
                withFrameNanos { }
                if (focus.tryRequestFocus()) return@LaunchedTvInitialFocus
            }
        }
    }
}
