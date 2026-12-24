@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.view.KeyEvent as AndroidKeyEvent
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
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
                        state.retries, error.errorCodeName, error.cause))
                    playerError = "播放失败，按确定键重试；上下键切集"
                    reveal()
                }
            }
            player.addListener(listener)
            val item = MediaItem.Builder().setMediaId(boundToken.orEmpty())
                .setUri(buildTvShortPlaybackSourceUrl(baseUrl, boundVideoId)).build()
            player.setMediaSource(ProgressiveMediaSource.Factory(sourceFactory).createMediaSource(item), state.startMs)
            player.prepare()
            player.playWhenReady = lifecycle.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
            onDispose {
                if (player.currentMediaItem?.mediaId == boundToken) {
                    viewModel.record(boundVideoId, player.currentPosition, player.playbackState == Player.STATE_ENDED)
                }
                player.removeListener(listener)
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
    val currentlyPaused by rememberUpdatedState(paused)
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
                .background(Color.Black.copy(alpha = .65f)).padding(24.dp)) {
                Text("${state.detail?.title.orEmpty()}  第${episode?.episodeNo ?: "—"}集", color = Color.White,
                    style = MaterialTheme.typography.headlineSmall)
                Text(if (ended) "已看完" else hint, color = Color.White)
                Text("↑ 上一集  ↓ 下一集  ←/→ 快退/快进 5 秒  确定 暂停/继续  菜单 选集  返回 列表", color = Color.LightGray)
                Text("${positionMs / 1_000} / ${durationMs / 1_000} 秒", color = Color.LightGray)
            }
        }
        if (panel && state.detail != null) {
            DramaEpisodePanel(state.detail!!, state.index, onDismiss = { panel = false }, onSelect = {
                saveSnapshot()
                viewModel.select(it)
                panel = false
            })
        }
    }
}

@Composable
private fun DramaEpisodePanel(detail: TvDramaDetail, selected: Int, onDismiss: () -> Unit, onSelect: (Int) -> Unit) {
    val focus = remember { FocusRequester() }
    val grid = rememberLazyGridState(initialFirstVisibleItemIndex = (selected / 6) * 6)
    Dialog(onDismissRequest = onDismiss, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(Modifier.width(700.dp).heightIn(max = 450.dp), color = Color(0xFF202026)) {
            Column(Modifier.padding(24.dp)) {
                Text("选集 · ${detail.title}", color = Color.White, style = MaterialTheme.typography.titleLarge)
                Spacer(Modifier.height(16.dp))
                LazyVerticalGrid(columns = GridCells.Fixed(6), state = grid,
                    horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    itemsIndexed(detail.episodes, key = { _, episode -> episode.videoId }) { index, episode ->
                        Button(onClick = { onSelect(index) },
                            modifier = if (index == selected) Modifier.focusRequester(focus) else Modifier,
                            colors = ButtonDefaults.buttonColors(containerColor = if (index == selected) Color(0xFF9C6B20) else Color(0xFF44444C))) {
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
