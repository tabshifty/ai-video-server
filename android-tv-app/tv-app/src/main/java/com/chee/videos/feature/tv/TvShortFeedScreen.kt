package com.chee.videos.feature.tv

import android.app.Activity
import android.graphics.Color as AndroidColor
import android.os.SystemClock
import android.view.KeyEvent as AndroidKeyEvent
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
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
import coil.imageLoader
import coil.memory.MemoryCache
import coil.request.ImageRequest
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.KeepScreenOnEffect
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvMotionTokens
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import com.chee.videos.core.util.UrlBuilder
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

@Composable
fun TvShortFeedScreen(
    baseUrl: String,
    accessToken: String,
    onBack: () -> Unit,
    viewModel: TvShortFeedViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val activity = context as? Activity
    val lifecycleOwner = LocalLifecycleOwner.current
    val rootFocusRequester = remember { FocusRequester() }
    val coroutineScope = rememberCoroutineScope()
    val dataSourceFactory = rememberTvPlaybackDataSource(accessToken)
    val sharedPlayer = remember(context) {
        ExoPlayer.Builder(context).build().apply {
            repeatMode = Player.REPEAT_MODE_OFF
        }
    }
    val reportFailure by rememberUpdatedState(LocalPlaybackErrors.current)
    val diagnostics = remember { TvShortPlaybackDiagnostics().apply { report = { reportFailure(it) } } }
    val imageLoader = remember { context.imageLoader }
    // 预加载并发上限：配合 execute（挂起）把封面预抓取并发钉在 2，外盘休眠时单条缩略图阻塞数秒也不并发打爆磁盘。
    val thumbnailPrefetchSemaphore = remember { Semaphore(permits = 2) }

    var renderedVideoId by remember { mutableStateOf<String?>(null) }
    var lastHistoryVideoId by remember { mutableStateOf("") }
    var isPlayerActuallyPlaying by remember { mutableStateOf(false) }
    var hasEndedAtCurrentVideo by remember { mutableStateOf(false) }
    var playerPlaybackState by remember { mutableIntStateOf(Player.STATE_IDLE) }
    var playbackErrorMessage by remember { mutableStateOf<String?>(null) }
    var showCenterIndicator by remember { mutableStateOf(false) }
    var centerIndicatorIsPause by remember { mutableStateOf(false) }
    var centerIndicatorHideJob by remember { mutableStateOf<Job?>(null) }
    var showSeekOverlay by remember { mutableStateOf(false) }
    var seekOverlayPositionMs by remember { mutableLongStateOf(0L) }
    var seekOverlayDurationMs by remember { mutableLongStateOf(0L) }
    var seekOverlayHideJob by remember { mutableStateOf<Job?>(null) }
    // 标题浮层 chrome：与远程投放页同款 3 秒自动隐藏手感（CONTEXT.md「TV 本地短视频页标题浮层对齐投放页」）。
    // 中心指示器与 seek 进度条保留各自独立计时，触发时顺带唤起 chrome，对齐投放页真实结构。
    var showChrome by rememberSaveable { mutableStateOf(true) }
    var chromeHideJob by remember { mutableStateOf<Job?>(null) }
    var playbackRetryNonce by remember { mutableIntStateOf(0) }
    var playbackAttemptSequence by remember { mutableLongStateOf(0L) }
    // 双按返回确认：与长视频播放器同款状态机（复用 resolveTvPlayerBackAction）。
    var backPromptAtMillis by remember { mutableStateOf<Long?>(null) }
    var showBackConfirmPrompt by remember { mutableStateOf(false) }

    val currentItem = uiState.items.getOrNull(uiState.currentIndex)
    val currentVideoId = currentItem?.id.orEmpty()
    var savedOpen by remember { mutableStateOf(false) }
    var actionIndex by remember { mutableIntStateOf(-1) }
    var pressedVideo by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(playbackErrorMessage) {
        if (playbackErrorMessage != null) {
            pressedVideo = null
            actionIndex = -1
        }
    }
    var autoNext by rememberSaveable { mutableStateOf(true) }
    var liked by remember(currentVideoId) { mutableStateOf(false) }
    var saved by remember(currentVideoId) { mutableStateOf(false) }
    var submitting by remember(currentVideoId) { mutableStateOf(false) }
    var revision by remember(currentVideoId) { mutableIntStateOf(0) }
    LaunchedEffect(autoNext) {
        sharedPlayer.repeatMode = if (autoNext) Player.REPEAT_MODE_OFF else Player.REPEAT_MODE_ONE
    }
    LaunchedEffect(currentVideoId) {
        if (currentVideoId.isEmpty()) return@LaunchedEffect
        delay(350)
        val state = viewModel.reactions(currentVideoId) ?: return@LaunchedEffect
        if (revision == 0) {
            liked = state.isLiked
            saved = state.isFavorited
        }
    }
    val currentPausedByUser = currentVideoId.isNotBlank() && currentVideoId in uiState.pausedByUserVideoIds
    val latestCurrentVideoId by rememberUpdatedState(currentVideoId)
    TvScreensaverPlaybackEffect(
        busy = uiState.loading || (currentVideoId.isNotBlank() && !currentPausedByUser &&
            !hasEndedAtCurrentVideo && playbackErrorMessage == null),
    )
    val latestCurrentIndex by rememberUpdatedState(uiState.currentIndex)
    val latestLastIndex by rememberUpdatedState(uiState.items.lastIndex)

    fun showChromeTemporarily() {
        showChrome = true
        chromeHideJob?.cancel()
        chromeHideJob = coroutineScope.launch {
            delay(TvShortChromeAutoHideDurationMillis)
            showChrome = false
        }
    }

    LaunchedEffect(Unit) {
        viewModel.load()
    }

    fun chooseAction(index: Int) {
        showChromeTemporarily()
        when (index) {
            0, 1 -> if (!submitting) {
                submitting = true
                revision++
                coroutineScope.launch {
                    viewModel.react(currentVideoId, favorite = index == 1)
                        .onSuccess { if (index == 0) liked = it else saved = it }
                        .onFailure { Toast.makeText(context, "操作失败，请重试", Toast.LENGTH_SHORT).show() }
                    submitting = false
                }
            }
            2 -> autoNext = !autoNext
            3 -> viewModel.movePrevious()
            4 -> viewModel.moveNext()
            5 -> savedOpen = true
        }
    }

    fun handlePlaybackBack() {
        if (actionIndex >= 0) {
            actionIndex = -1
            showChromeTemporarily()
            return
        }
        val now = SystemClock.uptimeMillis()
        when (resolveTvPlayerBackAction(backPromptAtMillis, now)) {
            TvPlayerBackAction.ShowPrompt -> {
                backPromptAtMillis = now
                showBackConfirmPrompt = true
            }

            TvPlayerBackAction.Exit -> {
                backPromptAtMillis = null
                showBackConfirmPrompt = false
                onBack()
            }
        }
    }

    BackHandler(onBack = ::handlePlaybackBack)

    // 提示自动消失：超窗口后清显示，仅当时间戳未变时执行，防止旧协程误清新一次提示。
    LaunchedEffect(showBackConfirmPrompt, backPromptAtMillis) {
        val promptAt = backPromptAtMillis
        if (showBackConfirmPrompt && promptAt != null) {
            delay(TvPlayerBackConfirmWindowMillis)
            if (backPromptAtMillis == promptAt) {
                showBackConfirmPrompt = false
            }
        }
    }

    DisposableEffect(activity) {
        if (activity == null) {
            onDispose { }
        } else {
            val window = activity.window
            val controller = WindowCompat.getInsetsController(window, window.decorView)
            controller.hide(WindowInsetsCompat.Type.systemBars())
            controller.systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            onDispose {
                controller.show(WindowInsetsCompat.Type.systemBars())
            }
        }
    }

    KeepScreenOnEffect(enabled = isPlayerActuallyPlaying)

    DisposableEffect(sharedPlayer) {
        diagnostics.attach(sharedPlayer)
        val listener = object : Player.Listener {
            override fun onRenderedFirstFrame() {
                // 只有真实首帧可撤除封面；STATE_READY 只代表播放器就绪，画面仍可能是黑色 shutter。
                // 仅当首帧属于当前条目时才写，避免切条后旧条目的迟到事件摘掉新条目封面。
                val renderedFor = sharedPlayer.currentMediaItem?.mediaId
                if (renderedFor != null && renderedFor == latestCurrentVideoId &&
                    renderedVideoId != latestCurrentVideoId
                ) {
                    renderedVideoId = renderedFor
                }
            }

            override fun onIsPlayingChanged(isPlaying: Boolean) {
                isPlayerActuallyPlaying = isPlaying
            }

            override fun onPlaybackStateChanged(playbackState: Int) {
                playerPlaybackState = playbackState
                if (playbackState == Player.STATE_ENDED) {
                    if (latestCurrentVideoId.isBlank()) {
                        return
                    }
                    if (latestCurrentIndex < latestLastIndex && viewModel.moveNext()) {
                        hasEndedAtCurrentVideo = false
                    } else {
                        hasEndedAtCurrentVideo = true
                    }
                }
            }

            override fun onPlayerError(error: PlaybackException) {
                if (latestCurrentVideoId.isNotBlank()) {
                    playbackErrorMessage = error.message?.trim().takeUnless { it.isNullOrBlank() }
                        ?: "短视频播放失败，请重试"
                    // 失败态接管中央提示：清掉可能仍在 700ms 自动隐藏窗口内的暂停指示，
                    // 避免“暂停”与“播放失败”两个居中 chip 短暂叠显。
                    showCenterIndicator = false
                    centerIndicatorHideJob?.cancel()
                }
            }
        }
        sharedPlayer.addListener(listener)
        playerPlaybackState = sharedPlayer.playbackState
        isPlayerActuallyPlaying = sharedPlayer.isPlaying
        onDispose {
            val finalVideoId = latestCurrentVideoId.ifBlank { sharedPlayer.currentMediaItem?.mediaId.orEmpty() }
            if (finalVideoId.isNotBlank()) {
                val (watchSeconds, completed) = readTvShortWatchSnapshot(sharedPlayer)
                viewModel.reportHistory(finalVideoId, watchSeconds, completed)
            }
            centerIndicatorHideJob?.cancel()
            seekOverlayHideJob?.cancel()
            chromeHideJob?.cancel()
            sharedPlayer.removeListener(listener)
            diagnostics.detach(sharedPlayer)
            isPlayerActuallyPlaying = false
            playerPlaybackState = Player.STATE_IDLE
            sharedPlayer.release()
        }
    }

    LaunchedEffect(currentVideoId) {
        val previousVideoId = lastHistoryVideoId
        if (previousVideoId.isNotBlank() && previousVideoId != currentVideoId) {
            val (watchSeconds, completed) = readTvShortWatchSnapshot(sharedPlayer)
            viewModel.reportHistory(previousVideoId, watchSeconds, completed)
        }
        lastHistoryVideoId = currentVideoId
        renderedVideoId = null
        playbackErrorMessage = null
        hasEndedAtCurrentVideo = false
        showCenterIndicator = false
        centerIndicatorHideJob?.cancel()
        showSeekOverlay = false
        seekOverlayHideJob?.cancel()
        playbackRetryNonce = 0
        showChromeTemporarily()
    }

    LaunchedEffect(currentVideoId, baseUrl, dataSourceFactory, playbackRetryNonce) {
        if (currentVideoId.isBlank()) {
            sharedPlayer.stop()
            sharedPlayer.clearMediaItems()
            renderedVideoId = null
            return@LaunchedEffect
        }
        val normalizedBase = UrlBuilder.normalizeBaseUrl(baseUrl)
        if (normalizedBase.isBlank()) {
            playbackErrorMessage = "服务器地址无效，无法播放短视频"
            return@LaunchedEffect
        }
        playbackErrorMessage = null
        renderedVideoId = null
        hasEndedAtCurrentVideo = false
        sharedPlayer.stop()
        sharedPlayer.clearMediaItems()
        val sourceUrl = buildTvShortPlaybackSourceUrl(normalizedBase, currentVideoId)
        playbackAttemptSequence += 1L
        val attempt = createTvShortPlaybackAttempt(
            entry = TvShortPlaybackEntry.Local,
            attemptId = playbackAttemptSequence,
            retries = playbackRetryNonce,
            videoId = currentVideoId,
            sourceUrl = sourceUrl,
        )
        diagnostics.sourcePrepared(attempt)
        val mediaItem = MediaItem.Builder()
            .setUri(sourceUrl)
            .setMediaId(currentVideoId)
            .setTag(attempt)
            .build()
        val mediaSource = ProgressiveMediaSource.Factory(dataSourceFactory).createMediaSource(mediaItem)
        sharedPlayer.setMediaSource(mediaSource, true)
        sharedPlayer.prepare()
    }

    LaunchedEffect(uiState.currentIndex, uiState.items.size) {
        if (uiState.items.isNotEmpty()) {
            viewModel.ensureMoreLoaded(uiState.currentIndex)
        }
    }

    // 预热封面缓存：对当前条 ±2 条窗口预热 Coil 内存/磁盘缓存，让相邻切条命中缓存瞬时显示封面。
    // 去重：先查内存缓存命中即跳过；用 execute（挂起）+ Semaphore(2) 真正把并发抓取上限钉在 2，
    // 外盘休眠时单条缩略图阻塞数秒也不至于并发打爆磁盘；分页补货时重叠前缀走缓存命中、仅新尾部发请求。
    LaunchedEffect(uiState.items, uiState.currentIndex, baseUrl) {
        val items = uiState.items
        if (items.isEmpty()) {
            return@LaunchedEffect
        }
        val center = uiState.currentIndex
        val start = (center - 2).coerceAtLeast(0)
        val end = (center + 2).coerceAtMost(items.lastIndex)
        for (idx in start..end) {
            val item = items.getOrNull(idx) ?: continue
            if (item.id.isBlank()) {
                continue
            }
            val thumbUrl = resolveThumbnailUrl(baseUrl, item.thumbnailPath) ?: continue
            val cacheKey = MemoryCache.Key(thumbUrl)
            if (imageLoader.memoryCache?.get(cacheKey) != null) {
                continue
            }
            thumbnailPrefetchSemaphore.withPermit {
                // 拿到许可后二次检查：窗口内更早的请求或当前封面 AsyncImage 可能已填满缓存。
                if (imageLoader.memoryCache?.get(cacheKey) != null) {
                    return@withPermit
                }
                val request = ImageRequest.Builder(context)
                    .data(thumbUrl)
                    .memoryCacheKey(thumbUrl)
                    .diskCacheKey(thumbUrl)
                    .build()
                // execute 挂起至抓取完成，配合 Semaphore 把并发抓取上限钉在 2（enqueue 非阻塞会让信号量形同虚设）。
                // 抓取失败静默丢弃：封面 AsyncImage 仍会在该条成为当前条时自行重试。
                runCatching { imageLoader.execute(request) }
            }
        }
    }

    LaunchedEffect(uiState.items.size, uiState.currentIndex, currentVideoId, hasEndedAtCurrentVideo) {
        if (hasEndedAtCurrentVideo && currentVideoId.isNotBlank() && uiState.currentIndex < uiState.items.lastIndex) {
            hasEndedAtCurrentVideo = false
            viewModel.moveNext()
        }
    }

    LaunchedEffect(currentVideoId, currentPausedByUser, playbackErrorMessage, savedOpen) {
        val shouldPlay = !savedOpen && currentVideoId.isNotBlank() && !currentPausedByUser && playbackErrorMessage == null
        sharedPlayer.playWhenReady = shouldPlay
        if (shouldPlay) {
            sharedPlayer.play()
        } else {
            sharedPlayer.pause()
        }
    }

    DisposableEffect(lifecycleOwner, sharedPlayer, currentVideoId, currentPausedByUser, playbackErrorMessage, savedOpen) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_PAUSE -> sharedPlayer.pause()
                Lifecycle.Event.ON_RESUME -> {
                    if (!savedOpen && currentVideoId.isNotBlank() && !currentPausedByUser && playbackErrorMessage == null) {
                        sharedPlayer.play()
                    }
                }

                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
        }
    }

    val showInitialLoading = uiState.loading && uiState.items.isEmpty()
    val showInitialError = !uiState.loadErrorMessage.isNullOrBlank() && uiState.items.isEmpty()
    val showEmptyState = !showInitialLoading && !showInitialError && uiState.items.isEmpty()
    val showPlaybackLoading = currentVideoId.isNotBlank() &&
        playbackErrorMessage == null &&
        (renderedVideoId != currentVideoId || playerPlaybackState == Player.STATE_BUFFERING)

    val coverUrl = remember(baseUrl, currentVideoId, currentItem?.thumbnailPath) {
        resolveThumbnailUrl(baseUrl, currentItem?.thumbnailPath)
    }
    val showPoster = currentVideoId.isNotBlank() &&
        coverUrl != null &&
        renderedVideoId != currentVideoId &&
        playbackErrorMessage == null

    LaunchedTvInitialFocus(currentVideoId, playbackErrorMessage, uiState.loading, uiState.items.size) {
        if (currentVideoId.isNotBlank() && playbackErrorMessage == null && !showInitialLoading && !showEmptyState) {
            rootFocusRequester.tryRequestFocus()
        }
    }

    if (savedOpen) TvSavedVideos(baseUrl, "short",
        onDismiss = { savedOpen = false; rootFocusRequester.tryRequestFocus() },
        onSelect = { video ->
            savedOpen = false
            actionIndex = -1
            viewModel.openSaved(video)
            rootFocusRequester.tryRequestFocus()
            showChromeTemporarily()
        })
    when {
        showInitialLoading -> {
            TvShortFeedLoadingState()
        }

        showInitialError -> {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black),
                contentAlignment = Alignment.Center,
            ) {
                TvShortFeedProblemState(
                    title = "短视频加载失败",
                    message = uiState.loadErrorMessage.orEmpty(),
                    primaryActionLabel = "重试",
                    onPrimaryAction = { viewModel.load(force = true) },
                    secondaryActionLabel = "返回首页",
                    onSecondaryAction = onBack,
                )
            }
        }

        showEmptyState -> {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black),
                contentAlignment = Alignment.Center,
            ) {
                TvShortFeedProblemState(
                    title = "暂无短视频",
                    message = "当前没有可播放的短视频",
                    primaryActionLabel = "返回首页",
                    onPrimaryAction = onBack,
                )
            }
        }

        else -> {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black)
                    .focusRequester(rootFocusRequester)
                    .onPreviewKeyEvent { event ->
                        val native = event.nativeKeyEvent
                        val keyCode = native.keyCode
                        val confirm = keyCode == AndroidKeyEvent.KEYCODE_DPAD_CENTER ||
                            keyCode == AndroidKeyEvent.KEYCODE_ENTER || keyCode == AndroidKeyEvent.KEYCODE_NUMPAD_ENTER
                        // 确认键在松开时区分暂停与长按，避免打开操作栏时先切换一次播放状态。
                        if (confirm && actionIndex < 0) {
                            if (native.action == AndroidKeyEvent.ACTION_DOWN) {
                                if (native.repeatCount == 0) pressedVideo = currentVideoId
                                return@onPreviewKeyEvent true
                            }
                            val sameVideo = pressedVideo == currentVideoId
                            pressedVideo = null
                            if (!sameVideo || native.isCanceled || native.action != AndroidKeyEvent.ACTION_UP) {
                                return@onPreviewKeyEvent true
                            }
                            if (playbackErrorMessage == null &&
                                native.eventTime - native.downTime >= android.view.ViewConfiguration.getLongPressTimeout()) {
                                actionIndex = 0
                                showChromeTemporarily()
                                return@onPreviewKeyEvent true
                            }
                        } else if (native.action != AndroidKeyEvent.ACTION_DOWN) {
                            return@onPreviewKeyEvent false
                        }
                        if (keyCode == AndroidKeyEvent.KEYCODE_MENU && playbackErrorMessage == null) {
                            if (event.nativeKeyEvent.repeatCount == 0) actionIndex = if (actionIndex >= 0) -1 else 0
                            showChromeTemporarily()
                            return@onPreviewKeyEvent true
                        }
                        if (actionIndex >= 0) {
                            when (keyCode) {
                                AndroidKeyEvent.KEYCODE_DPAD_UP -> actionIndex = (actionIndex - 1).coerceAtLeast(0)
                                AndroidKeyEvent.KEYCODE_DPAD_DOWN -> actionIndex = (actionIndex + 1).coerceAtMost(5)
                                AndroidKeyEvent.KEYCODE_DPAD_LEFT, AndroidKeyEvent.KEYCODE_BACK,
                                AndroidKeyEvent.KEYCODE_ESCAPE -> { actionIndex = -1; showChromeTemporarily() }
                                AndroidKeyEvent.KEYCODE_DPAD_CENTER, AndroidKeyEvent.KEYCODE_ENTER,
                                AndroidKeyEvent.KEYCODE_NUMPAD_ENTER -> if (event.nativeKeyEvent.repeatCount == 0) chooseAction(actionIndex)
                            }
                            return@onPreviewKeyEvent true
                        }
                        when (keyCode) {
                            AndroidKeyEvent.KEYCODE_DPAD_UP -> {
                                if (event.nativeKeyEvent.repeatCount > 0) {
                                    // repeat 阶段仍刷新 chrome 计时，长按期间标题浮层不中途隐去（对齐投放页手感）。
                                    showChromeTemporarily()
                                    return@onPreviewKeyEvent true
                                }
                                showChromeTemporarily()
                                viewModel.movePrevious()
                            }

                            AndroidKeyEvent.KEYCODE_DPAD_DOWN -> {
                                if (event.nativeKeyEvent.repeatCount > 0) {
                                    showChromeTemporarily()
                                    return@onPreviewKeyEvent true
                                }
                                showChromeTemporarily()
                                viewModel.moveNext()
                            }

                            AndroidKeyEvent.KEYCODE_DPAD_LEFT,
                            AndroidKeyEvent.KEYCODE_MEDIA_REWIND,
                            -> {
                                if (playbackErrorMessage != null) {
                                    // 失败态：左右静默 no-op，消费按键不触发 seek
                                    return@onPreviewKeyEvent true
                                }
                                seekCurrentShortVideo(
                                    player = sharedPlayer,
                                    stepSeconds = uiState.seekStepSeconds,
                                    repeatCount = event.nativeKeyEvent.repeatCount,
                                    forward = false,
                                    onSeekApplied = { targetMs, durationMs ->
                                        seekOverlayPositionMs = targetMs
                                        seekOverlayDurationMs = durationMs
                                        showSeekOverlay = true
                                        seekOverlayHideJob?.cancel()
                                        seekOverlayHideJob = coroutineScope.launch {
                                            delay(TvShortSeekOverlayDurationMillis)
                                            showSeekOverlay = false
                                        }
                                        showChromeTemporarily()
                                    },
                                )
                            }

                            AndroidKeyEvent.KEYCODE_DPAD_RIGHT,
                            AndroidKeyEvent.KEYCODE_MEDIA_FAST_FORWARD,
                            -> {
                                if (playbackErrorMessage != null) {
                                    return@onPreviewKeyEvent true
                                }
                                seekCurrentShortVideo(
                                    player = sharedPlayer,
                                    stepSeconds = uiState.seekStepSeconds,
                                    repeatCount = event.nativeKeyEvent.repeatCount,
                                    forward = true,
                                    onSeekApplied = { targetMs, durationMs ->
                                        seekOverlayPositionMs = targetMs
                                        seekOverlayDurationMs = durationMs
                                        showSeekOverlay = true
                                        seekOverlayHideJob?.cancel()
                                        seekOverlayHideJob = coroutineScope.launch {
                                            delay(TvShortSeekOverlayDurationMillis)
                                            showSeekOverlay = false
                                        }
                                        showChromeTemporarily()
                                    },
                                )
                            }

                            AndroidKeyEvent.KEYCODE_DPAD_CENTER,
                            AndroidKeyEvent.KEYCODE_ENTER,
                            AndroidKeyEvent.KEYCODE_NUMPAD_ENTER,
                            AndroidKeyEvent.KEYCODE_MEDIA_PLAY_PAUSE,
                            AndroidKeyEvent.KEYCODE_MEDIA_PLAY,
                            AndroidKeyEvent.KEYCODE_MEDIA_PAUSE,
                            -> {
                                if (event.nativeKeyEvent.repeatCount > 0 || currentVideoId.isBlank()) {
                                    return@onPreviewKeyEvent true
                                }
                                if (playbackErrorMessage != null) {
                                    // 失败态：OK/中键重试当前条（等价于旧“重试”按钮）
                                    playbackErrorMessage = null
                                    renderedVideoId = null
                                    hasEndedAtCurrentVideo = false
                                    playbackRetryNonce += 1
                                    return@onPreviewKeyEvent true
                                }
                                val pausedNow = viewModel.togglePauseCurrent(currentVideoId)
                                centerIndicatorIsPause = pausedNow
                                showCenterIndicator = true
                                centerIndicatorHideJob?.cancel()
                                centerIndicatorHideJob = coroutineScope.launch {
                                    delay(TvShortCenterIndicatorDurationMillis)
                                    showCenterIndicator = false
                                }
                                showChromeTemporarily()
                            }

                            AndroidKeyEvent.KEYCODE_BACK,
                            AndroidKeyEvent.KEYCODE_ESCAPE,
                            -> {
                                handlePlaybackBack()
                            }

                            else -> return@onPreviewKeyEvent false
                        }
                        true
                    }.focusable(),
            ) {
                if (coverUrl != null) {
                    if (android.os.Build.VERSION.SDK_INT >= 31) {
                        AsyncImage(model = coverUrl, contentDescription = null, contentScale = ContentScale.Crop,
                            modifier = Modifier.fillMaxSize().blur(48.dp))
                    } else {
                        Box(Modifier.matchParentSize().background(AppChrome.HeroGradient))
                    }
                    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(
                        AppChrome.Canvas.copy(.64f), AppChrome.Canvas.copy(.52f), AppChrome.Canvas.copy(.92f)))))
                }
                AndroidView(
                    factory = {
                        PlayerView(it).apply {
                            useController = false
                            isFocusable = false
                            descendantFocusability = android.view.ViewGroup.FOCUS_BLOCK_DESCENDANTS
                            setShutterBackgroundColor(AndroidColor.TRANSPARENT)
                            setKeepContentOnPlayerReset(false)
                            resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                            player = sharedPlayer
                        }
                    },
                    update = { view ->
                        view.player = sharedPlayer
                        view.resizeMode = AspectRatioFrameLayout.RESIZE_MODE_FIT
                    },
                    modifier = Modifier.fillMaxSize(),
                )

                AnimatedVisibility(
                    visible = showPoster,
                    enter = fadeIn(animationSpec = tween(150)),
                    exit = fadeOut(animationSpec = tween(150)),
                ) {
                    AsyncImage(
                        model = coverUrl,
                        contentDescription = "${currentItem?.title.orEmpty()} 封面",
                        contentScale = ContentScale.Fit,
                        modifier = Modifier.fillMaxSize(),
                    )
                }

                if (showPlaybackLoading) {
                    TvShortFeedLoadingOverlay(
                        modifier = Modifier.align(Alignment.Center),
                    )
                }

                AnimatedVisibility(
                    visible = (showChrome || currentPausedByUser || actionIndex >= 0) && playbackErrorMessage == null,
                    enter = fadeIn(tween(TvMotionTokens.DurationStandardMs, easing = TvMotionTokens.EasingStandard)),
                    exit = fadeOut(tween(TvMotionTokens.DurationStandardMs, easing = TvMotionTokens.EasingStandard)),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    TvShortFeedOverlay(currentItem?.title.orEmpty(), sharedPlayer, currentVideoId,
                        actionIndex, liked, saved, autoNext, ::chooseAction)
                }

                if (uiState.loadingMore) {
                    TvShortFeedLoadingOverlay(
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .navigationBarsPadding()
                            .padding(bottom = 28.dp),
                        indicatorSize = 18.dp,
                    )
                }

                AnimatedVisibility(
                    visible = showCenterIndicator,
                    enter = fadeIn(),
                    exit = fadeOut(),
                    modifier = Modifier.align(Alignment.Center),
                ) {
                    Surface(
                        color = AppChrome.Surface.copy(alpha = 0.82f),
                        shape = CircleShape,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                imageVector = if (centerIndicatorIsPause) Icons.Filled.Pause else Icons.Filled.PlayArrow,
                                contentDescription = null,
                                tint = Color.White,
                            )
                            Text(
                                text = if (centerIndicatorIsPause) "已暂停" else "继续播放",
                                color = Color.White,
                                style = MaterialTheme.typography.bodyMedium,
                            )
                        }
                    }
                }

                AnimatedVisibility(
                    visible = showSeekOverlay && seekOverlayDurationMs > 0L,
                    enter = fadeIn(),
                    exit = fadeOut(),
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .navigationBarsPadding()
                        .padding(bottom = 24.dp),
                ) {
                    TvShortFeedBottomProgressBar(
                        positionMs = seekOverlayPositionMs,
                        durationMs = seekOverlayDurationMs,
                    )
                }

                AnimatedVisibility(
                    visible = playbackErrorMessage != null,
                    enter = fadeIn(),
                    exit = fadeOut(),
                    modifier = Modifier.align(Alignment.Center),
                ) {
                    Surface(
                        color = AppChrome.Surface.copy(alpha = 0.82f),
                        shape = CircleShape,
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Refresh,
                                contentDescription = null,
                                tint = Color.White,
                            )
                            Text(
                                text = "播放失败",
                                color = Color.White,
                                style = MaterialTheme.typography.bodyMedium,
                            )
                        }
                    }
                }

                if (showBackConfirmPrompt) {
                    TvPlayerBackConfirmPrompt(
                        modifier = Modifier
                            .align(Alignment.BottomCenter)
                            .navigationBarsPadding()
                            .padding(bottom = 48.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun TvShortFeedOverlay(
    title: String, player: ExoPlayer, videoId: String, selected: Int, liked: Boolean, saved: Boolean,
    autoNext: Boolean, onAction: (Int) -> Unit,
) {
    var at by remember(videoId) { mutableLongStateOf(0L) }
    var duration by remember(videoId) { mutableLongStateOf(0L) }
    LaunchedEffect(videoId) {
        while (true) {
            if (player.currentMediaItem?.mediaId == videoId) {
                at = player.currentPosition.coerceAtLeast(0L)
                duration = player.duration.coerceAtLeast(0L)
            }
            delay(400)
        }
    }
    Box(Modifier.fillMaxSize().background(Brush.horizontalGradient(
        0f to AppChrome.Canvas.copy(.68f), .38f to Color.Transparent, .65f to Color.Transparent, 1f to AppChrome.Canvas.copy(.5f)))) {
        Text("短视频", color = AppChrome.TextPrimary, fontSize = 20.sp, fontWeight = FontWeight.Bold,
            modifier = Modifier.statusBarsPadding().padding(start = 44.dp, top = 32.dp))
        Column(Modifier.align(Alignment.BottomStart).fillMaxWidth(.34f).padding(start = 44.dp, bottom = 52.dp, end = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(if (selected < 0) "长按确定  ·  视频操作" else "↑ ↓ 选择   ·   确定执行   ·   返回收起", color = AppChrome.Accent, fontSize = 13.sp)
            if (title.isNotBlank()) Text(
                title, color = AppChrome.TextPrimary, fontSize = 25.sp, lineHeight = 33.sp,
                fontWeight = FontWeight.Bold, maxLines = 3, overflow = TextOverflow.Ellipsis,
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Icon(if (player.isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow, null,
                    Modifier.size(28.dp).background(AppChrome.TextPrimary, CircleShape).padding(5.dp), tint = AppChrome.Canvas)
                Text("${formatTvShortPlaybackTime(at)}   /   ${formatTvShortPlaybackTime(duration)}", fontSize = 13.sp, color = AppChrome.TextPrimary)
            }
        }
        Column(Modifier.align(Alignment.CenterEnd).padding(end = 52.dp),
            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val actions = listOf(
                (if (liked) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder) to if (liked) "已喜欢" else "喜欢",
                (if (saved) Icons.Filled.Bookmark else Icons.Filled.BookmarkBorder) to if (saved) "已收藏" else "收藏",
                (if (autoNext) Icons.Filled.SkipNext else Icons.Filled.RepeatOne) to if (autoNext) "自动连播" else "单条循环",
                Icons.Filled.KeyboardArrowUp to "上一条", Icons.Filled.KeyboardArrowDown to "下一条",
                Icons.Filled.Tv to "我的收藏",
            )
            actions.forEachIndexed { i, (icon, label) ->
                val active = selected == i
                Column(Modifier.focusProperties { canFocus = false }.clickable { onAction(i) },
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Icon(icon, label, Modifier.size(38.dp).background(if (active) AppChrome.Accent else AppChrome.TextPrimary.copy(.14f),
                        CircleShape).padding(9.dp), tint = when {
                            active -> AppChrome.Canvas
                            (i == 0 && liked) || (i == 1 && saved) -> AppChrome.Accent
                            else -> AppChrome.TextPrimary
                        })
                    Text(label, color = if (active) AppChrome.Accent else AppChrome.TextPrimary, fontSize = 12.sp)
                }
            }
        }
        Spacer(Modifier.align(Alignment.BottomStart).fillMaxWidth((at.toFloat() / duration.coerceAtLeast(1L)).coerceIn(0f, 1f))
            .height(3.dp).background(AppChrome.ActionGradient))
    }
}

@Composable
private fun TvShortFeedLoadingState() {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black),
        contentAlignment = Alignment.Center,
    ) {
        TvShortFeedLoadingOverlay()
    }
}

@Composable
private fun TvShortFeedLoadingOverlay(
    modifier: Modifier = Modifier,
    indicatorSize: androidx.compose.ui.unit.Dp = 28.dp,
) {
    CircularProgressIndicator(
        modifier = modifier.size(indicatorSize),
        color = AppChrome.Accent,
        strokeWidth = 2.5.dp,
    )
}

@Composable
private fun TvShortFeedProblemState(
    title: String,
    message: String,
    primaryActionLabel: String,
    onPrimaryAction: () -> Unit,
    secondaryActionLabel: String? = null,
    onSecondaryAction: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val primaryFocusRequester = remember { FocusRequester() }

    LaunchedTvInitialFocus(title, message, primaryActionLabel, secondaryActionLabel) {
        primaryFocusRequester.tryRequestFocus()
    }

    Surface(
        modifier = modifier.widthIn(max = 560.dp),
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 28.dp, vertical = 24.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                text = title,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                text = message,
                color = AppChrome.TextSecondary,
                style = MaterialTheme.typography.bodyMedium,
            )
            Row(
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                TvShortFeedStateButton(
                    text = primaryActionLabel,
                    icon = if (primaryActionLabel == "重试") Icons.Filled.Refresh else Icons.Filled.Tv,
                    onClick = onPrimaryAction,
                    modifier = Modifier.focusRequester(primaryFocusRequester),
                )
                if (secondaryActionLabel != null && onSecondaryAction != null) {
                    TvShortFeedStateButton(
                        text = secondaryActionLabel,
                        icon = Icons.Filled.Tv,
                        onClick = onSecondaryAction,
                    )
                }
            }
        }
    }
}

@Composable
private fun TvShortFeedStateButton(
    text: String,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        color = AppChrome.AccentSoft,
        shape = AppChrome.SurfaceShape,
        modifier = modifier
            .tvFocusableScaleOnly(focusedScale = 1.04f)
            .clickable(onClick = onClick),
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = AppChrome.TextPrimary,
                modifier = Modifier.size(20.dp),
            )
            Text(
                text = text,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.bodyMedium,
            )
        }
    }
}

@Composable
private fun TvShortFeedBottomProgressBar(
    positionMs: Long,
    durationMs: Long,
) {
    val progress = if (durationMs <= 0L) {
        0f
    } else {
        (positionMs.toFloat() / durationMs.toFloat()).coerceIn(0f, 1f)
    }

    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Surface(
            color = AppChrome.Surface.copy(alpha = 0.92f),
            shape = AppChrome.SurfaceShape,
        ) {
            Text(
                text = "${formatTvShortPlaybackTime(positionMs)} / ${formatTvShortPlaybackTime(durationMs)}",
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.labelMedium,
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 7.dp),
            )
        }
        Box(
            modifier = Modifier
                .widthIn(min = 320.dp, max = 560.dp)
                .fillMaxWidth()
                .height(6.dp)
                .clip(CircleShape)
                .background(AppChrome.TextPrimary.copy(alpha = 0.18f)),
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth(progress)
                    .fillMaxSize()
                    .clip(CircleShape)
                    .background(AppChrome.AccentStrong, CircleShape),
            )
        }
    }
}

private fun seekCurrentShortVideo(
    player: ExoPlayer,
    stepSeconds: Int,
    repeatCount: Int,
    forward: Boolean,
    onSeekApplied: (targetMs: Long, durationMs: Long) -> Unit,
) {
    val durationMs = player.duration.takeIf { it > 0L } ?: return
    val currentPositionMs = player.currentPosition.coerceAtLeast(0L)
    val stepMs = TvPlaybackSeekStepSetting.normalize(stepSeconds) * 1_000L
    val deltaMs = stepMs * if (repeatCount > 0) 3L else 1L
    val targetMs = if (forward) {
        (currentPositionMs + deltaMs).coerceAtMost(durationMs)
    } else {
        (currentPositionMs - deltaMs).coerceAtLeast(0L)
    }
    player.seekTo(targetMs)
    onSeekApplied(targetMs, durationMs)
}

private fun readTvShortWatchSnapshot(player: ExoPlayer): Pair<Int, Boolean> {
    val watchSeconds = (player.currentPosition.coerceAtLeast(0L) / 1_000L).toInt()
    val durationMs = player.duration
    val durationSeconds = if (durationMs > 0L) (durationMs / 1_000L).toInt() else 0
    val completedThreshold = (durationSeconds - 3).coerceAtLeast(1)
    val completed = durationSeconds > 0 && watchSeconds >= completedThreshold
    return watchSeconds to completed
}

private fun formatTvShortPlaybackTime(ms: Long): String {
    val totalSeconds = (ms.coerceAtLeast(0L) / 1_000L)
    val hours = totalSeconds / 3_600L
    val minutes = (totalSeconds % 3_600L) / 60L
    val seconds = totalSeconds % 60L
    return buildString {
        append(hours.toString().padStart(2, '0'))
        append(':')
        append(minutes.toString().padStart(2, '0'))
        append(':')
        append(seconds.toString().padStart(2, '0'))
    }
}

private const val TvShortCenterIndicatorDurationMillis = 700L
private const val TvShortSeekOverlayDurationMillis = 1_200L
// 与远程投放页 TvRemoteChromeAutoHideDurationMillis 同值，保持两页标题浮层显隐手感一致。
private const val TvShortChromeAutoHideDurationMillis = 3_000L

/**
 * 把 [FeedVideoDto.thumbnailPath] 解析成可被 Coil 直接加载的绝对封面 URL。
 *
 * 服务端短信息流（`RandomShort` → `RecommendedVideo.ThumbnailPath`）恒为
 * `/api/v1/videos/:id/thumbnail` 形态的服务端相对路径，前置拼接规范化 base 即得公开端点
 * 绝对 URL（该端点无需鉴权）；已是 `http(s)://` 绝对地址则原样返回。该实现留在 `feature/tv`
 * 包内独立维护，不复用手机端 `feature/shorts` 等源码。
 */
private fun resolveThumbnailUrl(baseUrl: String, rawPath: String?): String? {
    val path = rawPath?.trim().orEmpty()
    if (path.isBlank()) {
        return null
    }
    if (path.startsWith("http://") || path.startsWith("https://")) {
        return path
    }
    val normalizedBase = UrlBuilder.normalizeBaseUrl(baseUrl)
    if (normalizedBase.isBlank()) {
        return null
    }
    return if (path.startsWith("/")) "$normalizedBase$path" else "$normalizedBase/$path"
}
