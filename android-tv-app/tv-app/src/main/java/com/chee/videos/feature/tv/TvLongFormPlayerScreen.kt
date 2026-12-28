package com.chee.videos.feature.tv

import android.app.Activity
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.*
import androidx.compose.ui.platform.LocalContext
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.chee.videos.core.model.SubtitleTrackDto
import com.chee.videos.core.model.TvSubtitlePreferenceMode
import com.chee.videos.core.model.TvTrackPreference
import com.chee.videos.core.ui.KeepScreenOnEffect
import com.chee.videos.core.ui.LongFormAudioTrack
import com.chee.videos.core.ui.TvErrorState
import com.chee.videos.core.ui.buildAudioTrackPreference
import com.chee.videos.core.ui.buildTvSubtitlePreference
import com.chee.videos.core.ui.rememberCloudPlayback
import com.chee.videos.core.ui.resolveAudioSelectionOnTrackLoad
import com.chee.videos.core.ui.resolveTvSubtitleSelection
import com.chee.videos.feature.detail.DetailViewModel
import com.chee.videos.feature.detail.LongFormPlaybackSession
import kotlinx.coroutines.delay

@Composable
internal fun TvLongFormPlayerScreen(
    movie: TvMoviePlayback? = null,
    collection: TvAvCatalogViewModel? = null,
    series: SeriesPlayback? = null,
    onBack: () -> Unit,
    viewModel: DetailViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    var shuffle by rememberSaveable { mutableStateOf(false) }
    androidx.compose.runtime.key(uiState.detail?.id) {
        LongFormContent(onBack, viewModel, uiState, movie, collection, series, shuffle) { shuffle = it }
    }
}

@Composable
private fun LongFormContent(
    navigateBack: () -> Unit,
    viewModel: DetailViewModel,
    uiState: com.chee.videos.feature.detail.DetailUiState,
    movie: TvMoviePlayback?,
    collection: TvAvCatalogViewModel?,
    series: SeriesPlayback?,
    shuffle: Boolean,
    onShuffle: (Boolean) -> Unit,
) {
    TvScreensaverPlaybackEffect(busy = uiState.loading)
    val context = LocalContext.current
    val activity = context as? Activity
    var showDolbyVisionDiagnostics by remember { mutableStateOf(false) }

    var playbackRetries by remember(viewModel.videoId) { mutableStateOf(0) }
    if (uiState.loading) {
        BackHandler(onBack = navigateBack)
        TvLongFormStartupLoadingCanvas()
        return
    }

    val report = LocalPlaybackErrors.current
    val detail = uiState.detail
    if (detail == null) {
        LaunchedEffect(viewModel.videoId) {
            report(tvFailure(viewModel.videoId, "long", 0, playbackRetries, "DETAIL_FAILED"))
        }
        BackHandler(onBack = navigateBack)
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black),
        ) {
            TvErrorState(
                focusActions = true,
                message = uiState.errorMessage ?: "播放器数据不存在",
                secondaryActionLabel = series?.let { "选集" },
                onSecondaryAction = series?.openDrawer,
                tertiaryActionLabel = series?.let { "返回" },
                onTertiaryAction = navigateBack,
                onAction = {
                    playbackRetries += 1
                    viewModel.load()
                },
            )
        }
        return
    }

    val mediaTitle = series?.title ?: detail.title
    val fromBeginning = series?.restart ?: uiState.startFromBeginning
    val quickPlay = series?.quickPlay ?: (movie?.quickPlay == true)
    val progress = remember(movie, series?.episode, detail) {
        series?.episode?.watchProgress ?: movie?.let {
            it.returnedProgress ?: TvWatchProgress(detail.userState.watchSeconds, detail.duration)
        }
    }
    val historyMs = progress?.initialPositionMs(fromBeginning)
        ?: if (fromBeginning) 0L else detail.userState.watchSeconds.coerceAtLeast(0) * 1000L
    LaunchedEffect(detail.id) {
        showDolbyVisionDiagnostics = false
    }

    var routeRetryNonce by remember(detail.id) { mutableStateOf(0) }
    val currentPlaybackIdentity = remember(detail.id, routeRetryNonce) {
        TvLongFormMedia3EventIdentity(detail.id, routeRetryNonce)
    }
    val displayCapability = remember(context, detail.id, routeRetryNonce) {
        evaluateDolbyVisionDisplayCapability(AndroidDisplayHdrCapabilityReader(context))
    }
    val playbackRoute = remember(detail.metadata, displayCapability, uiState.baseUrl, uiState.preferredPlaybackProfile) {
        resolveTvPlaybackRoute(
            metadata = detail.metadata,
            displayCapability = displayCapability,
            playbackUrl = resolveTvLongFormPlayUrl(
                baseUrl = uiState.baseUrl,
                detail = detail,
                preferredPlaybackProfile = uiState.preferredPlaybackProfile,
                overridePlaybackProfile = null,
            ),
            media3Available = true,
        )
    }
    val defaultUrl = remember(uiState.baseUrl, detail, uiState.preferredPlaybackProfile, playbackRoute.playbackProfile) {
        resolveTvLongFormPlayUrl(
            baseUrl = uiState.baseUrl,
            detail = detail,
            preferredPlaybackProfile = uiState.preferredPlaybackProfile,
            overridePlaybackProfile = playbackRoute.playbackProfile,
        )
    }
    val cloud = rememberCloudPlayback(defaultUrl, viewModel::cloudQualities)
    val playUrl = cloud.url
    val showDolbyVisionDiagnosticsButton = remember(detail.metadata, playbackRoute) {
        isTvDolbyVisionDiagnosticsAvailable(playbackRoute)
    }
    val playerBlockMessage = playbackRoute.blockMessage
    val playableUrl = playUrl?.takeIf { playbackRoute.kind != TvPlaybackRouteKind.BLOCKED }
    val isMedia3Route = playbackRoute.kind == TvPlaybackRouteKind.EXOPLAYER && !playableUrl.isNullOrBlank()
    val canPlay = isMedia3Route
    LaunchedEffect(canPlay, cloud.loading, detail.id, routeRetryNonce) {
        if (!canPlay && !cloud.loading) {
            val code = if (playerBlockMessage != null) "ROUTE_BLOCKED" else "SOURCE_MISSING"
            report(tvFailure(detail.id, "long", 0, playbackRetries, code))
        }
    }
    val latestDetailId by rememberUpdatedState(detail.id)
    var media3Snapshot by remember(detail.id) { mutableStateOf(TvMedia3PlaybackSnapshot(positionMs = 0L, durationMs = 0L)) }
    val latestMedia3Snapshot by rememberUpdatedState(media3Snapshot)
    var hasStartedPlayback by rememberSaveable(detail.id) { mutableStateOf(true) }
    var isPausedByUser by rememberSaveable(detail.id) { mutableStateOf(false) }
    var resumedFromHistoryVideoId by remember(detail.id, uiState.accessToken) { mutableStateOf("") }
    var resumePromptLastPositionMs by remember(detail.id, uiState.accessToken) { mutableStateOf(0L) }
    var resumePromptDismissed by remember(detail.id, uiState.accessToken) { mutableStateOf(false) }
    val subtitleSettings = remember(detail.id) { TvSubtitleSettings(context) }
    var embedded by remember(detail.id) { mutableStateOf(emptyList<SubtitleTrackDto>()) }
    val subtitleChoices = detail.subtitleTracks.filter { it.available && it.url.isNotBlank() } + embedded
    var manualSubtitleId by remember(detail.id) { mutableStateOf<String?>(null) }
    var selectedSubtitleTrackId by rememberSaveable(detail.id) { mutableStateOf<String?>(null) }
    var subtitlePreferenceMode by rememberSaveable(detail.id) { mutableStateOf(TvSubtitlePreferenceMode.AUTO) }
    var storedSubtitlePreference by remember(detail.id) { mutableStateOf<TvTrackPreference?>(null) }
    var storedAudioPreference by remember(detail.id) { mutableStateOf<TvTrackPreference?>(null) }
    var selectedAudioTrackId by rememberSaveable(detail.id) { mutableStateOf<String?>(null) }
    var media3AudioTracks by remember(detail.id) { mutableStateOf(emptyList<LongFormAudioTrack>()) }
    var media3SeekPositionMs by remember(detail.id) { mutableStateOf<Long?>(null) }
    var media3SeekRequestKey by remember(detail.id) { mutableStateOf(0) }
    var isPlayerActuallyPlaying by remember(detail.id, uiState.accessToken) { mutableStateOf(false) }
    var playerErrorMessage by remember(detail.id, uiState.accessToken) { mutableStateOf<String?>(null) }
    var hasRenderedFirstFrame by rememberSaveable(detail.id) { mutableStateOf(false) }
    var playbackStatus by remember(detail.id) { mutableStateOf(TvLongFormPlaybackStatus.Idle) }
    val dialogue = remember(detail.id, selectedSubtitleTrackId, subtitlePreferenceMode) { TvDialogueHistory() }
    var chapters by remember(detail.id) { mutableStateOf(emptyList<TvTimedText>()) }
    var playbackSpeed by rememberSaveable { mutableStateOf(1f) }
    val markKey = remember(uiState.baseUrl, uiState.accessToken, detail.id) {
        com.chee.videos.core.model.tvDramaAccountKey(uiState.baseUrl, uiState.accessToken)?.plus(detail.id)
    }
    val storage = remember(context) { context.getSharedPreferences("tv_playback_marks", android.content.Context.MODE_PRIVATE) }
    var savedSeconds by remember(markKey) {
        mutableStateOf(markKey?.let { storage.getStringSet(it, emptySet()) }.orEmpty())
    }
    var interactionMode by remember(detail.id) { mutableStateOf(TvLongFormInteractionMode.Hidden) }
    var loadingFeedback by remember(detail.id) { mutableStateOf(TvLongFormLoadingFeedback.Hidden) }
    var completedAutomaticRetries by remember(detail.id) { mutableStateOf(0) }
    var scheduledRetry by remember(detail.id) { mutableStateOf<TvLongFormErrorAction.ScheduleRetry?>(null) }
    var completionVisible by rememberSaveable(detail.id) { mutableStateOf(false) }
    var pending by remember { mutableStateOf<Int?>(null) }
    var screenPositionMs by remember(detail.id) { mutableStateOf(0L) }
    var screenDurationMs by remember(detail.id) { mutableStateOf(0L) }
    val skips = remember(series?.history) {
        series?.takeIf { it.episode.videoId == detail.id && !it.episode.skipSegments.isNullOrEmpty() }?.let {
            TvSeriesSkips(it.episode, historyMs, it.continuous)
        }
    }
    var sourceRendered by remember(routeRetryNonce) { mutableStateOf(false) }
    var stepSeekPending by remember(routeRetryNonce) { mutableStateOf(false) }
    var undo by remember(routeRetryNonce) { mutableStateOf<TvSkipPlan?>(null) }
    val playbackDiagnosticMessage = remember(playbackRoute, displayCapability, playUrl, playerErrorMessage) {
        buildTvDolbyVisionDiagnosticMessage(
            route = playbackRoute,
            displayCapability = displayCapability,
            playbackUrl = playUrl,
            media3Available = true,
            failureMessage = playerErrorMessage,
        )
    }

    val playbackSession = remember(hasStartedPlayback, isPausedByUser) {
        LongFormPlaybackSession(
            hasStartedPlayback = hasStartedPlayback,
            isPausedByUser = isPausedByUser,
        )
    }

    fun closeDiagnosticsPanel() {
        showDolbyVisionDiagnostics = false
    }

    fun changeCloudSource() {
        skips?.protect(screenPositionMs, screenPositionMs)
        media3SeekPositionMs = null
        scheduledRetry = null
        completedAutomaticRetries = 0
        playerErrorMessage = null
        routeRetryNonce += 1
    }

    fun requestPlaybackRetry() {
        playbackRetries += 1
        showDolbyVisionDiagnostics = false
        playerErrorMessage = null
        completedAutomaticRetries = 0
        scheduledRetry = null
        completionVisible = false
        routeRetryNonce += 1
        hasStartedPlayback = true
        isPausedByUser = false
    }

    fun seekTo(targetMs: Long) {
        if (progress != null) resumePromptDismissed = true
        media3SeekPositionMs = targetMs
        media3SeekRequestKey += 1
    }

    fun seekManually(targetMs: Long) {
        undo = null
        skips?.protect(screenPositionMs, targetMs)
        seekTo(targetMs)
    }

    fun skip(plan: TvSkipPlan) {
        // 定位会异步生效，先保护已跳段。旧快照、撤销和回退都不能触发二次跳转。
        skips?.protect(plan.endMs, plan.startMs)
        undo = plan.takeIf { it.endMs < screenDurationMs }
        seekTo(plan.endMs)
    }

    val onBack: () -> Unit = {
        if (movie != null && progress != null) {
            movie.exit(progress, media3Snapshot, completionVisible)
        } else {
            navigateBack()
        }
    }

    BackHandler(enabled = !showDolbyVisionDiagnostics && (!canPlay || playerErrorMessage != null), onBack = onBack)
    BackHandler(enabled = showDolbyVisionDiagnostics) {
        closeDiagnosticsPanel()
    }
    val media3SubtitleConfigurations = remember(detail.subtitleTracks, uiState.baseUrl, uiState.accessToken) {
        buildTvMedia3SubtitleConfigurations(
            tracks = detail.subtitleTracks,
            baseUrl = uiState.baseUrl,
        )
    }

    fun saveProgress(snapshot: TvMedia3PlaybackSnapshot, ended: Boolean = false) {
        if (movie != null) {
            if (!completionVisible || ended) movie.report(snapshot, detail.duration, ended)
        } else if (series != null) {
            if (resumedFromHistoryVideoId == detail.id || ended) series.history.report(snapshot, ended)
        } else {
            if (ended) reportTvLongFormMedia3History(viewModel, detail.id, snapshot, completedOverride = true)
            else reportTvLongFormMedia3History(viewModel, detail.id, snapshot)
        }
    }

    fun updatePlaybackSession(nextSession: LongFormPlaybackSession) {
        if (progress != null && nextSession.isPausedByUser && !isPausedByUser) {
            // 遥控器的独立暂停键不会总是打开控制栏。
            resumePromptDismissed = true
            saveProgress(media3Snapshot)
        }
        hasStartedPlayback = nextSession.hasStartedPlayback
        isPausedByUser = nextSession.isPausedByUser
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

    LaunchedEffect(detail.id) {
        storedSubtitlePreference = viewModel.readTvSubtitlePreference()
        storedAudioPreference = viewModel.readTvAudioPreference()
    }

    LaunchedEffect(detail.id, subtitleChoices, storedSubtitlePreference) {
        if (manualSubtitleId != null && subtitleChoices.any { it.id == manualSubtitleId }) {
            selectedSubtitleTrackId = manualSubtitleId
            subtitlePreferenceMode = TvSubtitlePreferenceMode.SPECIFIC
            return@LaunchedEffect
        }
        val selection = resolveTvSubtitleSelection(
            tracks = subtitleChoices,
            preference = storedSubtitlePreference,
        )
        subtitlePreferenceMode = selection.mode
        selectedSubtitleTrackId = selection.trackId
    }

    LaunchedEffect(
        detail.id,
        isMedia3Route,
        playbackSession.hasStartedPlayback,
        playbackSession.isPausedByUser,
    ) {
        if (!shouldStartPeriodicHistoryReport(
                videoId = detail.id,
                canPlay = isMedia3Route,
                hasStartedPlayback = playbackSession.hasStartedPlayback,
                isPausedByUser = playbackSession.isPausedByUser,
            )
        ) {
            return@LaunchedEffect
        }
        while (true) {
            delay(TvPeriodicHistoryReportIntervalMillis)
            saveProgress(latestMedia3Snapshot)
        }
    }

    LaunchedEffect(playerErrorMessage, series?.drawer) {
        if (playerErrorMessage != null || series?.drawer == true) {
            resumePromptDismissed = true
        }
    }

    LaunchedEffect(scheduledRetry) {
        val retry = scheduledRetry ?: return@LaunchedEffect
        delay(retry.delayMs)
        if (scheduledRetry == retry) {
            playbackRetries += 1
            scheduledRetry = null
            playerErrorMessage = null
            routeRetryNonce += 1
            hasStartedPlayback = true
            isPausedByUser = false
        }
    }

    val playIntent = playbackSession.hasStartedPlayback && !playbackSession.isPausedByUser && !completionVisible
    LaunchedEffect(playbackStatus, playIntent, hasRenderedFirstFrame, routeRetryNonce) {
        loadingFeedback = TvLongFormLoadingFeedback.Hidden
        if (!playIntent || playbackStatus !in setOf(TvLongFormPlaybackStatus.Preparing, TvLongFormPlaybackStatus.Buffering)) {
            return@LaunchedEffect
        }
        val delayMs = if (hasRenderedFirstFrame) {
            TvLongFormBufferingFeedbackDelayMillis
        } else {
            TvLongFormStartupFeedbackDelayMillis
        }
        delay(delayMs)
        loadingFeedback = if (hasRenderedFirstFrame) {
            TvLongFormLoadingFeedback.Buffering
        } else {
            TvLongFormLoadingFeedback.Startup
        }
    }

    LaunchedEffect(detail.id, resumePromptLastPositionMs, resumePromptDismissed) {
        if (resumePromptLastPositionMs <= 0L || resumePromptDismissed) return@LaunchedEffect
        delay(if (progress != null) TvResumePromptTokens.CountdownDurationMs else 3_000L)
        resumePromptDismissed = true
    }

    DisposableEffect(isMedia3Route, latestDetailId) {
        onDispose {
            if (isMedia3Route && !completionVisible && pending == null) {
                saveProgress(latestMedia3Snapshot)
            }
        }
    }

    val screenOnPlaybackStatus = if (scheduledRetry != null) {
        TvLongFormPlaybackStatus.Preparing
    } else {
        playbackStatus
    }
    KeepScreenOnEffect(enabled = shouldKeepTvLongFormScreenOn(playIntent, screenOnPlaybackStatus))
    TvScreensaverPlaybackEffect(busy = shouldKeepTvLongFormScreenOn(playIntent, screenOnPlaybackStatus))
    BackHandler(enabled = completionVisible, onBack = onBack)
    val members = collection?.state?.collectAsStateWithLifecycle()?.value
    val current = remember(members?.items, detail.id) {
        members?.items?.indexOfFirst { it.id == detail.id } ?: -1
    }
    var drawer by remember { mutableStateOf(false) }
    val next = series?.next
    var ended by remember { mutableStateOf(false) }
    var cancelled by remember { mutableStateOf(false) }
    var countdown by remember { mutableStateOf<Int?>(null) }
    val canAdvance = allowSeriesAdvance(interactionMode, isPausedByUser || series?.drawer == true ||
        playerErrorMessage != null || showDolbyVisionDiagnostics || stepSeekPending || scheduledRetry != null)
    val automatic = series?.autoplay == true && !cancelled && next != null
    val playNext: (() -> Unit)? = if (series != null && next != null) {
        { series.switch(next, true) }
    } else null
    val naturalCountdown = automatic && (countdown ?: 0) > 0
    val skipReady = skips != null && canRunTvSkips(interactionMode, playbackStatus,
        playing = playIntent && isPlayerActuallyPlaying, rendered = sourceRendered,
        blocked = !canAdvance || ended || cloud.loading || !isMedia3Route || naturalCountdown)
    val plan = if (skipReady && series != null) {
        skips?.at(screenPositionMs, screenDurationMs, series.skipSettings, automatic)
            ?.takeUnless { cancelled && it.endMs == screenDurationMs }
    } else null
    val early = plan?.takeIf { it.action == TvSkipAction.Advance }
    var earlyCountdown by remember(early) { mutableStateOf<Int?>(null) }
    val playingUndo = undo?.takeIf { playIntent && isPlayerActuallyPlaying && playbackStatus == TvLongFormPlaybackStatus.Playing }
    val visibleUndo = playingUndo?.takeIf { skipReady && early == null }
    if (series != null) {
        LaunchedEffect(playingUndo) {
            if (playingUndo != null) {
                delay(TvSkipUndoMillis)
                undo = null
            }
        }
        LaunchedEffect(plan, routeRetryNonce) {
            when (plan?.action) {
                TvSkipAction.Seek -> skip(plan)
                TvSkipAction.Advance -> {
                    countDownTvCredits { earlyCountdown = it }
                    if (!ended && !cancelled && !isPausedByUser && !stepSeekPending &&
                        currentPlaybackIdentity.retryKey == routeRetryNonce &&
                        isPlayerActuallyPlaying && interactionMode == TvLongFormInteractionMode.Hidden &&
                        skips?.at(screenPositionMs, screenDurationMs, series.skipSettings, automatic) == plan) {
                        series.advance(media3Snapshot)
                    }
                }
                else -> Unit
            }
        }
        val timer = remember(automatic) { SeriesEndTimer() }
        LaunchedEffect(screenPositionMs, screenDurationMs, automatic, canAdvance, ended, early) {
            if (!ended && automatic && screenDurationMs > 0 && early == null) {
                countdown = timer.update(screenDurationMs - screenPositionMs, canAdvance)
            }
        }
        // 面板内允许正片自然结束，挂起自动推进。关闭后给足取消时间。
        LaunchedEffect(ended, canAdvance, automatic) {
            if (!ended || !canAdvance || completionVisible) return@LaunchedEffect
            if (automatic) {
                if (timer.remainingMs > 500L) {
                    while ((countdown ?: 0) > 0) {
                        delay(1000)
                        countdown = (countdown ?: 1) - 1
                    }
                }
                if (!cancelled) series.advance(media3Snapshot)
            } else {
                completionVisible = true
            }
        }
    }

    fun selectMember(index: Int, id: String) {
        drawer = false
        collection?.focus(index)
        if (id != detail.id) viewModel.playCollectionVideo(id)
    }

    BackHandler(enabled = pending != null, onBack = onBack)
    LaunchedEffect(pending) {
        val index = pending ?: return@LaunchedEffect
        val card = collection?.awaitMember(index)
        if (card != null && card.id != detail.id) {
            selectMember(index, card.id)
        } else {
            pending = null
            completionVisible = true
            android.widget.Toast.makeText(context, "下一部加载失败", android.widget.Toast.LENGTH_SHORT).show()
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
            .onPreviewKeyEvent { event ->
                if (canPlay && playerErrorMessage == null && !showDolbyVisionDiagnostics &&
                    (current >= 0 || series != null) && !drawer && pending == null && !completionVisible &&
                    interactionMode == TvLongFormInteractionMode.Hidden &&
                    event.key == Key.DirectionUp && event.type == KeyEventType.KeyDown
                ) {
                    if (series != null) series.openDrawer() else drawer = true
                    true
                } else false
            },
    ) {
        if (cloud.loading) {
            TvLongFormStartupLoadingCanvas()
        } else if (isMedia3Route && playableUrl != null) {
            TvLongFormMedia3Player(
                onDialogue = dialogue::record,
                onChapters = { chapters = it },
                playbackSpeed = playbackSpeed,
                sourceUrl = playableUrl,
                mediaId = detail.id,
                title = mediaTitle,
                accessToken = uiState.accessToken,
                retryKey = routeRetryNonce,
                retryCount = playbackRetries,
                shouldPlay = playIntent,
                initialPositionMs = resolveTvMedia3ResumePositionMs(
                    historyPositionMs = historyMs,
                    currentSnapshotPositionMs = latestMedia3Snapshot.positionMs,
                    hasCurrentPlaybackSnapshot = resumedFromHistoryVideoId == detail.id,
                ),
                tvSeekStepSeconds = uiState.tvSeekStepSeconds,
                episodeStartMs = historyMs.takeIf { series != null && resumedFromHistoryVideoId != detail.id },
                seekPositionMs = media3SeekPositionMs,
                seekRequestKey = media3SeekRequestKey,
                outputSurface = playbackRoute.outputSurface,
                allSubtitles = media3SubtitleConfigurations,
                subtitleSettings = subtitleSettings,
                onEmbeddedTracksChanged = { embedded = it },
                selectedSubtitleTrackId = selectedSubtitleTrackId?.takeIf { it.isNotBlank() },
                subtitlePreferenceMode = subtitlePreferenceMode,
                selectedAudioTrackId = selectedAudioTrackId,
                interactionMode = interactionMode,
                modifier = Modifier.fillMaxSize(),
                onRenderedFirstFrame = { eventIdentity ->
                    if (eventIdentity == currentPlaybackIdentity) {
                        hasRenderedFirstFrame = true
                        sourceRendered = true
                    }
                },
                onPlayingChanged = { playing, eventIdentity ->
                    if (eventIdentity == currentPlaybackIdentity) {
                        isPlayerActuallyPlaying = playing
                        if (playing) {
                            playerErrorMessage = null
                            completedAutomaticRetries = 0
                            scheduledRetry = null
                            if (detail.id.isNotBlank() && resumedFromHistoryVideoId != detail.id) {
                                val resumePositionMs = historyMs
                                resumedFromHistoryVideoId = detail.id
                                val showNotice = if (progress != null) {
                                    progress.showTailNotice(quickPlay, fromBeginning) && !resumePromptDismissed
                                } else shouldTriggerResumePrompt(resumePositionMs)
                                if (showNotice) {
                                    resumePromptLastPositionMs = resumePositionMs
                                    resumePromptDismissed = false
                                }
                            }
                        }
                    }
                },
                onError = { message, eventIdentity, retryable ->
                    if (eventIdentity == currentPlaybackIdentity) {
                        skips?.protect(screenPositionMs, screenPositionMs)
                        isPlayerActuallyPlaying = false
                        if (cloud.fallback()) {
                            playbackRetries += 1
                            changeCloudSource()
                            android.widget.Toast.makeText(context, cloud.switchMessage, android.widget.Toast.LENGTH_SHORT).show()
                        } else when (val action = resolveTvLongFormErrorAction(retryable && !cloud.isCloud, completedAutomaticRetries)) {
                            is TvLongFormErrorAction.ScheduleRetry -> {
                                completedAutomaticRetries = action.attempt
                                scheduledRetry = action
                                playerErrorMessage = null
                            }

                            TvLongFormErrorAction.ShowFinalError -> {
                                drawer = false
                                scheduledRetry = null
                                playerErrorMessage = cloud.playbackError(message.ifBlank { "请稍后重试" })
                                updatePlaybackSession(playbackSession.copy(hasStartedPlayback = false))
                            }
                        }
                    }
                },
                onEnded = { eventIdentity ->
                    if (eventIdentity == currentPlaybackIdentity && !ended) {
                        resumePromptDismissed = true
                        saveProgress(latestMedia3Snapshot, ended = true)
                        updatePlaybackSession(playbackSession.copy(hasStartedPlayback = false))
                        drawer = false
                        if (series == null) {
                            pending = nextCollectionIndex(current, members?.total ?: 0, shuffle)
                            completionVisible = pending == null
                        } else {
                            ended = true
                        }
                    }
                },
                onSnapshotChanged = { snapshot ->
                    if (resumedFromHistoryVideoId == detail.id) series?.history?.capture(snapshot)
                    media3Snapshot = snapshot
                    screenPositionMs = snapshot.positionMs
                    screenDurationMs = snapshot.durationMs
                },
                onSeekDiscontinuity = { fromMs, targetMs, identity ->
                    if (skips != null && identity == currentPlaybackIdentity && undo?.endMs != targetMs) {
                        undo = null
                        skips.protect(fromMs, targetMs)
                    }
                },
                onLifecyclePauseSnapshot = { snapshot ->
                    media3Snapshot = snapshot
                    screenPositionMs = snapshot.positionMs
                    screenDurationMs = snapshot.durationMs
                    saveProgress(snapshot)
                },
                onLifecyclePaused = {
                    isPausedByUser = true
                    isPlayerActuallyPlaying = false
                },
                onPlaybackIntentChanged = { shouldPlay ->
                    updatePlaybackSession(playbackSession.setPlayIntent(shouldPlay = shouldPlay, canPlay = canPlay))
                },
                onPlaybackStatusChanged = { status ->
                    playbackStatus = status
                },
                onMissingAudio = { identity ->
                    if (identity == currentPlaybackIdentity && cloud.recoverMissingAudio()) {
                        changeCloudSource()
                        android.widget.Toast.makeText(context, "在线画质无可用音轨，已切换到原画", android.widget.Toast.LENGTH_SHORT).show()
                    }
                },
                onAudioTracksChanged = { tracks ->
                    media3AudioTracks = tracks
                    val resolvedSelection = resolveAudioSelectionOnTrackLoad(
                        currentSelection = selectedAudioTrackId,
                        storedPreference = storedAudioPreference,
                        tracks = tracks,
                    )
                    if (resolvedSelection != selectedAudioTrackId?.takeIf { it.isNotBlank() }) {
                        selectedAudioTrackId = resolvedSelection ?: ""
                    }
                },
            )
            TvLongFormPlaybackChrome(
                dialogue = dialogue,
                chapters = chapters,
                playbackSpeed = playbackSpeed,
                onSpeed = { playbackSpeed = it },
                marks = remember(savedSeconds, screenDurationMs) { tvPlaybackMarks(savedSeconds, screenDurationMs) },
                onMarksChanged = { marks ->
                    savedSeconds = marks.map { (it / 1000).toString() }.toSet()
                    if (markKey != null) storage.edit().putStringSet(markKey, savedSeconds).apply()
                },
                cloud = cloud,
                onSelectQuality = { id ->
                    if (cloud.selectedId != id) {
                        cloud.select(id)
                        changeCloudSource()
                    }
                },
                title = mediaTitle,
                secondaryTitle = if (series != null) "↑ 选集 · ${if (series.autoplay) "自动连播" else "单集播放"}" else if (current >= 0) "↑ 合集列表 · ${if (shuffle) "随机播放" else "顺序播放"}" else "↑ 播放定位 · 左右快退快进",
                isPlaying = playbackSession.hasStartedPlayback && !playbackSession.isPausedByUser && isPlayerActuallyPlaying,
                positionMs = screenPositionMs,
                durationMs = screenDurationMs,
                tvSeekStepSeconds = uiState.tvSeekStepSeconds,
                subtitleTracks = subtitleChoices,
                subtitleSettings = subtitleSettings,
                selectedSubtitleTrackId = selectedSubtitleTrackId?.takeIf { it.isNotBlank() },
                subtitlePreferenceMode = subtitlePreferenceMode,
                audioTracks = media3AudioTracks,
                selectedAudioTrackId = selectedAudioTrackId?.takeIf { it.isNotBlank() },
                seasons = emptyList(),
                currentEpisodeId = series?.episode?.id,
                onOpenEpisodes = series?.openDrawer,
                onTogglePlayPause = {
                    updatePlaybackSession(playbackSession.togglePlayPause(canPlay = canPlay))
                },
                onSetPlaybackIntent = { shouldPlay ->
                    updatePlaybackSession(playbackSession.setPlayIntent(shouldPlay = shouldPlay, canPlay = canPlay))
                },
                onSeekTo = ::seekManually,
                onStepSeekPending = { stepSeekPending = it },
                skipPrompt = plan?.takeIf { it.action == TvSkipAction.Prompt && visibleUndo == null },
                onSkip = ::skip,
                onSelectSubtitleTrack = { mode, trackId ->
                    manualSubtitleId = trackId
                    subtitlePreferenceMode = mode
                    selectedSubtitleTrackId = trackId
                    val preference = buildTvSubtitlePreference(
                        mode = mode,
                        track = subtitleChoices.firstOrNull { it.id == trackId },
                    )
                    storedSubtitlePreference = preference
                    viewModel.saveTvSubtitlePreference(preference)
                },
                onSelectAudioTrack = { trackId ->
                    selectedAudioTrackId = trackId ?: ""
                    val preference = buildAudioTrackPreference(media3AudioTracks.firstOrNull { it.id == trackId })
                    storedAudioPreference = preference
                    viewModel.saveTvAudioPreference(preference)
                },
                onSelectEpisode = {},
                onPlayNextEpisode = playNext,
                onExitPlayback = onBack,
                showCurrentPositionInBookmarks = progress != null,
                resumeNoticeText = when {
                    visibleUndo != null -> "已跳过${visibleUndo.label}　·　按返回键撤销"
                    resumePromptDismissed || resumePromptLastPositionMs <= 0L -> null
                    series?.drawer == true || (countdown != null && automatic) -> null
                    progress != null -> "上次看到片尾　按返回键到详情页重看"
                    else -> "已从 ${formatTvLongFormTime(resumePromptLastPositionMs)} 继续播放"
                },
                loadingFeedback = if (scheduledRetry != null) {
                    TvLongFormLoadingFeedback.Startup
                } else {
                    loadingFeedback
                },
                blockingUiVisible = series?.drawer == true || drawer || pending != null || showDolbyVisionDiagnostics || !playerErrorMessage.isNullOrBlank() || completionVisible,
                onInteractionModeChanged = { mode ->
                    interactionMode = mode
                    if (progress != null && mode != TvLongFormInteractionMode.Hidden) resumePromptDismissed = true
                },
                modifier = Modifier.fillMaxSize(),
            )
            if (showDolbyVisionDiagnostics && !playerErrorMessage.isNullOrBlank()) {
                TvErrorState(
                    focusActions = true,
                    title = "诊断信息",
                    message = playbackDiagnosticMessage,
                    onAction = {
                        closeDiagnosticsPanel()
                    },
                    actionLabel = "返回",
                )
            } else if (!playerErrorMessage.isNullOrBlank()) {
                val offerOriginal = cloud.selection.isEmpty() && cloud.choices.any { it.id == "original" }
                TvErrorState(
                    focusActions = true,
                    title = "暂不能播放",
                    message = playerErrorMessage.orEmpty(),
                    actionLabel = "重试播放",
                    onAction = ::requestPlaybackRetry,
                    secondaryActionLabel = "返回详情",
                    onSecondaryAction = onBack,
                    tertiaryActionLabel = when {
                        series != null -> "选集"
                        offerOriginal -> "播放原画"
                        showDolbyVisionDiagnosticsButton -> "诊断信息"
                        else -> null
                    },
                    onTertiaryAction = if (series != null) {
                        series.openDrawer
                    } else if (offerOriginal) {
                        {
                            cloud.select("original")
                            media3SeekPositionMs = null
                            requestPlaybackRetry()
                        }
                    } else if (showDolbyVisionDiagnosticsButton) {
                        {
                            showDolbyVisionDiagnostics = true
                        }
                    } else {
                        null
                    },
                )
            }
            if (visibleUndo != null) {
                BackHandler { seekManually(visibleUndo.startMs) }
            }
            val remaining = earlyCountdown ?: countdown
            if (automatic && next != null && canAdvance && !completionVisible && (remaining ?: 0) > 0) {
                TvSeriesCountdown(remaining ?: 1, next) { cancelled = true }
            }
            if (completionVisible) {
                TvLongFormCompletionOverlay(
                    headline = series?.show?.ending(series.episode) ?: "播放结束",
                    onEpisodes = series?.openDrawer,
                    onNext = playNext,
                    title = mediaTitle,
                    replayLabel = if (series != null) "重播本集" else "重新播放",
                    onBackToDetail = onBack,
                    onReplay = {
                        if (series != null) {
                            series.switch(series.episode, true)
                            return@TvLongFormCompletionOverlay
                        }
                        completionVisible = false
                        completedAutomaticRetries = 0
                        scheduledRetry = null
                        media3SeekPositionMs = 0L
                        media3SeekRequestKey += 1
                        hasStartedPlayback = true
                        isPausedByUser = false
                    },
                    modifier = Modifier.fillMaxSize(),
                )
            }
        } else {
            if (showDolbyVisionDiagnostics) {
                TvErrorState(
                    focusActions = true,
                    title = "诊断信息",
                    message = playbackDiagnosticMessage,
                    onAction = {
                        closeDiagnosticsPanel()
                    },
                    actionLabel = "返回",
                )
            } else {
                TvErrorState(
                    focusActions = true,
                    title = "暂不能播放",
                    message = playerBlockMessage ?: cloud.failure ?: "暂无可播放视频",
                    onAction = {
                        playbackRetries += 1
                        routeRetryNonce += 1
                        if (cloud.failure != null) cloud.retry() else viewModel.load()
                    },
                    tertiaryActionLabel = series?.let { "返回" },
                    onTertiaryAction = onBack,
                    secondaryActionLabel = if (series != null) "选集" else if (showDolbyVisionDiagnosticsButton) "诊断信息" else null,
                    onSecondaryAction = if (series != null) {
                        series.openDrawer
                    } else if (showDolbyVisionDiagnosticsButton) {
                        {
                            showDolbyVisionDiagnostics = true
                        }
                    } else {
                        null
                    },
                )
            }
        }
        if (pending != null) TvLongFormStartupLoadingCanvas()
        if (drawer && collection != null && members != null && current >= 0) {
            TvCollectionDrawer(
                catalog = collection, state = members, current = current, shuffle = shuffle,
                onShuffle = onShuffle,
                onSelect = { index -> selectMember(index, members.items[index].id) },
                onClose = { drawer = false },
                baseUrl = uiState.baseUrl, token = uiState.accessToken,
                snapshot = media3Snapshot,
            )
        }
    }
}

private fun reportTvLongFormMedia3History(
    viewModel: DetailViewModel,
    videoId: String,
    playerSnapshot: TvMedia3PlaybackSnapshot,
    completedOverride: Boolean? = null,
) {
    val snapshot = tvPlaybackHistorySnapshot(
        positionMs = playerSnapshot.positionMs,
        durationMs = playerSnapshot.durationMs,
    )
    val completed = completedOverride ?: snapshot.completed
    if (shouldSubmitTvPlaybackHistory(videoId, snapshot.watchSeconds, completed)) {
        viewModel.reportHistory(videoId, snapshot.watchSeconds, completed)
    }
}
