package com.chee.videos.feature.drama

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.pm.ActivityInfo
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.*
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.AspectRatioFrameLayout
import androidx.media3.ui.PlayerView
import coil.compose.AsyncImage
import com.chee.videos.core.ui.KeepScreenOnEffect
import com.chee.videos.core.util.UrlBuilder
import kotlinx.coroutines.delay

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DramaPlayerScreen(baseUrl: String, accessToken: String, onBack: () -> Unit,
    viewModel: DramaPlayerViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val player = remember { ExoPlayer.Builder(context).build().apply { repeatMode = Player.REPEAT_MODE_OFF } }
    var fullscreen by rememberSaveable { mutableStateOf(false) }
    var panel by remember { mutableStateOf(false) }
    var pausedByUser by rememberSaveable { mutableStateOf(false) }
    var resumed by remember { mutableStateOf(lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) }
    var failed by remember { mutableStateOf(false) }
    var ended by remember { mutableStateOf(false) }
    var isPlayerActuallyPlaying by remember { mutableStateOf(false) }
    var firstFrame by remember { mutableStateOf(false) }
    var landscapeVideo by remember { mutableStateOf(false) }
    var position by remember { mutableLongStateOf(0) }
    var duration by remember { mutableLongStateOf(0) }
    var scrub by remember { mutableStateOf<Float?>(null) }
    val episode = state.episode
    val latestPaused by rememberUpdatedState(pausedByUser)
    val latestResumed by rememberUpdatedState(resumed)
    val latestState by rememberUpdatedState(state)
    val latestBack by rememberUpdatedState(onBack)
    val latestToken by rememberUpdatedState(accessToken)
    val activity = context.dramaActivity()

    fun save() {
        val id = player.currentMediaItem?.mediaId ?: return
        viewModel.record(id, player.currentPosition, player.playbackState == Player.STATE_ENDED)
    }
    fun switch(index: Int) {
        save()
        if (viewModel.select(index)) pausedByUser = false
    }
    fun back() {
        when {
            panel -> panel = false
            fullscreen -> fullscreen = false
            else -> { save(); onBack() }
        }
    }
    BackHandler { back() }
    KeepScreenOnEffect(enabled = isPlayerActuallyPlaying)
    DisposableEffect(activity) {
        val previous = activity?.requestedOrientation
        val window = activity?.window
        if (window != null) {
            WindowCompat.getInsetsController(window, window.decorView).apply {
                systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
                hide(WindowInsetsCompat.Type.systemBars())
            }
        }
        onDispose {
            if (window != null) WindowCompat.getInsetsController(window, window.decorView).show(WindowInsetsCompat.Type.systemBars())
            if (previous != null) activity.requestedOrientation = previous
        }
    }
    LaunchedEffect(fullscreen) {
        activity?.requestedOrientation = if (fullscreen) ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE else ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
    }
    var released by remember { mutableStateOf(false) }
    DisposableEffect(player, lifecycle) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                resumed = true
            } else if (event == Lifecycle.Event.ON_PAUSE || event == Lifecycle.Event.ON_STOP) {
                resumed = false
                player.pause()
                save()
            }
        }
        lifecycle.addObserver(observer)
        onDispose { lifecycle.removeObserver(observer); save(); released = true; player.release() }
    }
    DisposableEffect(player, state.attempt, state.loading) {
        val current = episode
        var active = true
        val attempt = state.attempt
        failed = false
        ended = false
        isPlayerActuallyPlaying = false
        firstFrame = false
        landscapeVideo = false
        scrub = null
        position = state.startMs
        duration = 0
        val listener = object : Player.Listener {
            override fun onIsPlayingChanged(isPlaying: Boolean) {
                if (active && latestState.attempt == attempt) isPlayerActuallyPlaying = isPlaying
            }
            override fun onRenderedFirstFrame() { if (active && latestState.attempt == attempt) firstFrame = true }
            override fun onVideoSizeChanged(videoSize: VideoSize) {
                if (active && latestState.attempt == attempt) landscapeVideo = videoSize.width * videoSize.pixelWidthHeightRatio > videoSize.height
            }
            override fun onPlayerError(error: PlaybackException) {
                if (active && latestState.attempt == attempt) { failed = true; player.pause() }
            }
            override fun onPlaybackStateChanged(playbackState: Int) {
                if (!active || latestState.attempt != attempt || playbackState != Player.STATE_ENDED || current == null) return
                ended = true
                viewModel.record(current.videoId, player.currentPosition, true)
            }
        }
        if (current != null && !state.loading && state.error == null) {
            player.addListener(listener)
            val http = DefaultHttpDataSource.Factory().setAllowCrossProtocolRedirects(true)
                .setDefaultRequestProperties(mapOf("Authorization" to "Bearer $latestToken"))
            val item = MediaItem.Builder().setMediaId(current.videoId)
                .setUri(UrlBuilder.source(baseUrl, current.videoId)).build()
            val source = DefaultMediaSourceFactory(http).createMediaSource(item)
            player.setMediaSource(source, state.startMs)
            player.prepare()
            player.playWhenReady = dramaMayPlay(latestResumed, latestPaused, false, false)
        }
        onDispose {
            active = false
            player.removeListener(listener)
            if (!released && current != null && player.currentMediaItem?.mediaId == current.videoId) {
                viewModel.record(current.videoId, player.currentPosition, player.playbackState == Player.STATE_ENDED)
            }
            if (!released) { player.stop(); player.clearMediaItems() }
        }
    }
    // 单一连播触发点；后台结束先保留完成态，恢复前台才切集。
    LaunchedEffect(resumed, ended) {
        if (resumed && ended) viewModel.select(state.index + 1)
    }
    LaunchedEffect(pausedByUser, resumed, failed, ended, state.loading, state.error) {
        player.playWhenReady = dramaMayPlay(resumed, pausedByUser, ended, failed) && !state.loading && state.error == null
    }
    LaunchedEffect(player, state.attempt) {
        var ticks = 0
        while (true) {
            position = player.currentPosition.coerceAtLeast(0)
            duration = player.duration.coerceAtLeast(0)
            if (++ticks % 20 == 0 && resumed) save()
            delay(250)
        }
    }
    LaunchedEffect(state.removed) {
        if (state.removed) {
            Toast.makeText(context, "短剧内容已删除或暂无可播放集", Toast.LENGTH_LONG).show()
            latestBack()
        }
    }
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        Column(Modifier.fillMaxSize().safeDrawingPadding()) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                TextButton(onClick = { back() }) { Text("返回") }
                Text("${state.detail?.title.orEmpty()}  ${episode?.let { "第 ${it.episodeNo} 集" }.orEmpty()}", color = Color.White,
                    maxLines = 1, modifier = Modifier.weight(1f))
            }
            Box(Modifier.weight(1f).fillMaxWidth()) {
                AndroidView(factory = { PlayerView(it).apply {
                    this.player = player
                    useController = false
                    resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                } }, update = { it.player = player }, modifier = Modifier.fillMaxSize())
                if (!firstFrame) episode?.thumbnailUrl?.takeIf { it.isNotBlank() }?.let { url ->
                    AsyncImage(model = if (url.startsWith("http")) url else UrlBuilder.normalizeBaseUrl(baseUrl) + url,
                        contentDescription = null, modifier = Modifier.fillMaxSize(), contentScale = ContentScale.Fit)
                }
                // 手势仅覆盖画面；动作栏、滑块与面板拥有各自触摸区域。
                Box(Modifier.fillMaxSize()
                    .pointerInput(state.attempt, state.loading) {
                        detectTapGestures { if (!state.loading && !failed && !ended) { pausedByUser = !pausedByUser; save() } }
                    }.pointerInput(state.attempt, state.loading) {
                        var drag = 0f
                        detectVerticalDragGestures(onDragStart = { drag = 0f },
                            onVerticalDrag = { change, amount -> change.consume(); drag += amount },
                            onDragEnd = { if (kotlin.math.abs(drag) > 60.dp.toPx()) switch(state.index + if (drag < 0) 1 else -1) })
                    })
                if (state.loading) CircularProgressIndicator(Modifier.align(Alignment.Center))
                if (failed || state.error != null) Column(Modifier.align(Alignment.Center), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(state.error ?: "播放失败，请重试", color = Color.White)
                    Button(onClick = { viewModel.retry(if (player.currentMediaItem == null) state.startMs else player.currentPosition) }) { Text("重试") }
                }
                if (ended && state.index == state.detail?.episodes?.lastIndex) Text("已看完", color = Color.White, modifier = Modifier.align(Alignment.Center))
                else if (pausedByUser && !failed && !state.loading) Text("已暂停", color = Color.White, modifier = Modifier.align(Alignment.Center))
            }
            Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp)) {
                Slider(value = scrub ?: (if (duration > 0) position.toFloat() / duration else 0f).coerceIn(0f, 1f),
                    enabled = duration > 0 && !failed && !state.loading,
                    onValueChange = { scrub = it }, onValueChangeFinished = {
                        scrub?.let { player.seekTo((it * duration).toLong().coerceIn(0, duration)); ended = player.playbackState == Player.STATE_ENDED; save() }; scrub = null
                    })
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly, verticalAlignment = Alignment.CenterVertically) {
                    TextButton(enabled = duration > 0 && !state.loading && !failed, onClick = { player.seekTo(dramaSeekTarget(player.currentPosition, duration, false)); ended = player.playbackState == Player.STATE_ENDED; save() }) { Text("后退5秒") }
                    TextButton(onClick = { panel = true }, enabled = state.detail != null && !state.loading) { Text("选集") }
                    TextButton(enabled = duration > 0 && !state.loading && !failed, onClick = { player.seekTo(dramaSeekTarget(player.currentPosition, duration, true)); ended = player.playbackState == Player.STATE_ENDED; save() }) { Text("前进5秒") }
                    if (landscapeVideo || fullscreen) TextButton(onClick = { fullscreen = !fullscreen }) { Text(if (fullscreen) "竖屏" else "横屏") }
                }
            }
        }
    }
    if (panel) ModalBottomSheet(onDismissRequest = { panel = false }) {
        Text("选集", Modifier.padding(16.dp), style = MaterialTheme.typography.titleLarge)
        LazyVerticalGrid(columns = GridCells.Adaptive(80.dp), modifier = Modifier.fillMaxWidth().heightIn(max = 320.dp), contentPadding = PaddingValues(12.dp)) {
            itemsIndexed(state.detail?.episodes.orEmpty(), key = { _, item -> item.videoId }) { index, item ->
                TextButton(onClick = { switch(index); panel = false }) { Text("${if (index == state.index) "正在播 · " else ""}${item.episodeNo}") }
            }
        }
    }
}

private tailrec fun Context.dramaActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.dramaActivity()
    else -> null
}
