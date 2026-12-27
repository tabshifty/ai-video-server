package com.chee.videos.feature.tv

import android.view.KeyEvent as AndroidKeyEvent
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Audiotrack
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.FastForward
import androidx.compose.material.icons.filled.FastRewind
import androidx.compose.material.icons.filled.HighQuality
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material.icons.filled.Subtitles
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.chee.videos.core.model.SubtitleTrackDto
import com.chee.videos.core.model.TvSubtitlePreferenceMode
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.CloudPlayback
import com.chee.videos.core.ui.LongFormAudioTrack
import com.chee.videos.core.ui.TvIconActionButton
import com.chee.videos.core.ui.subtitleTrackDisplayLabel
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.tvFocusableScaleOnly
import kotlin.math.abs
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private val TvLongFormSafeHorizontal = 44.dp
private val TvLongFormSafeVertical = 28.dp
private val TvLongFormPanelWidth = 440.dp
private const val TvLongFormSeekCommitDelayMillis: Long = 300L
private const val TvLongFormSubtitleAutoOptionId = "__tv_subtitle_auto__"
private const val TvLongFormSubtitleOffOptionId = "__tv_subtitle_off__"

internal data class TvLongFormEpisodeOption(
    val id: String,
    val seasonNumber: Int,
    val episodeNumber: Int,
    val title: String,
    val progressPercent: Int,
    val playable: Boolean,
    val current: Boolean,
    val status: String = "",
)

internal data class TvLongFormSeasonOption(
    val number: Int,
    val title: String,
    val episodes: List<TvLongFormEpisodeOption>,
)

@Composable
internal fun TvLongFormStartupLoadingCanvas(
    modifier: Modifier = Modifier,
) {
    var feedbackVisible by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(TvLongFormStartupFeedbackDelayMillis)
        feedbackVisible = true
    }
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(Color.Black),
        contentAlignment = Alignment.Center,
    ) {
        if (feedbackVisible) {
            CircularProgressIndicator(
                color = Color.White,
                strokeWidth = 3.dp,
                modifier = Modifier.size(42.dp),
            )
        }
    }
}

@Composable
internal fun TvLongFormPlaybackChrome(
    dialogue: TvDialogueHistory,
    chapters: List<TvTimedText>,
    title: String,
    secondaryTitle: String?,
    playbackSpeed: Float,
    marks: List<Long>,
    isPlaying: Boolean,
    positionMs: Long,
    durationMs: Long,
    tvSeekStepSeconds: Int,
    subtitleSettings: TvSubtitleSettings,
    subtitleTracks: List<SubtitleTrackDto>,
    selectedSubtitleTrackId: String?,
    subtitlePreferenceMode: TvSubtitlePreferenceMode,
    audioTracks: List<LongFormAudioTrack>,
    selectedAudioTrackId: String?,
    seasons: List<TvLongFormSeasonOption>,
    currentEpisodeId: String?,
    onSpeed: (Float) -> Unit,
    onMarksChanged: (List<Long>) -> Unit,
    onTogglePlayPause: () -> Unit,
    onSetPlaybackIntent: (Boolean) -> Unit,
    onSeekTo: (Long) -> Unit,
    onSelectSubtitleTrack: (TvSubtitlePreferenceMode, String?) -> Unit,
    onSelectAudioTrack: (String?) -> Unit,
    onSelectEpisode: (TvLongFormEpisodeOption) -> Unit,
    onPlayNextEpisode: (() -> Unit)?,
    onExitPlayback: () -> Unit,
    modifier: Modifier = Modifier,
    cloud: CloudPlayback? = null,
    onSelectQuality: (String) -> Unit = {},
    onOpenEpisodes: (() -> Unit)? = null,
    resumeNoticeText: String? = null,
    showCurrentPositionInBookmarks: Boolean = false,
    loadingFeedback: TvLongFormLoadingFeedback = TvLongFormLoadingFeedback.Hidden,
    blockingUiVisible: Boolean = false,
    onInteractionModeChanged: (TvLongFormInteractionMode) -> Unit = {},
    skipPrompt: TvSkipPlan? = null,
    onSkip: (TvSkipPlan) -> Unit = {},
    onStepSeekPending: (Boolean) -> Unit = {},
) {
    val scope = rememberCoroutineScope()
    val rootFocusRequester = remember { FocusRequester() }
    val timelineFocusRequester = remember { FocusRequester() }
    var mode by remember { mutableStateOf(TvLongFormInteractionMode.Hidden) }
    var lastInteractionAt by remember { mutableLongStateOf(0L) }
    var pendingStepSeek by remember { mutableStateOf<TvStepSeek?>(null) }
    val confirmKey = remember { TvPlaybackConfirmKey() }
    var precisionSeekStartMs by remember { mutableLongStateOf(0L) }
    var precisionSeekTargetMs by remember { mutableLongStateOf(0L) }
    var centerFeedback by remember { mutableStateOf<TvChromeCenterFeedback?>(null) }
    val prompt = skipPrompt?.takeIf { !blockingUiVisible && mode == TvLongFormInteractionMode.Hidden &&
        pendingStepSeek == null && centerFeedback == null }
    var skipSelected by remember(prompt) { mutableStateOf(false) }
    var focusedAction by remember { mutableStateOf(TvLongFormControlAction.PlayPause) }
    var panelSeasonNumber by remember(currentEpisodeId, seasons) {
        mutableStateOf(
            seasons.firstOrNull { season -> season.episodes.any { it.current } }?.number
                ?: seasons.firstOrNull()?.number,
        )
    }
    var seekCommitJob by remember { mutableStateOf<Job?>(null) }
    var centerFeedbackJob by remember { mutableStateOf<Job?>(null) }

    val hasQualities = cloud?.choices?.isNotEmpty() == true
    val hasOriginal = cloud?.choices?.any { it.id == "original" } == true
    val capabilities = remember(hasQualities, hasOriginal, subtitleTracks.size, audioTracks.size, seasons, onPlayNextEpisode, onOpenEpisodes) {
        TvLongFormPlaybackCapabilities(
            subtitleTrackCount = subtitleTracks.size,
            audioTrackCount = audioTracks.size,
            hasQualities = hasQualities,
            hasOriginal = hasOriginal,
            hasEpisodePicker = onOpenEpisodes != null || seasons.any { it.episodes.isNotEmpty() },
            hasNextEpisode = onPlayNextEpisode != null,
        )
    }
    val visibleActions = remember(capabilities) { buildTvLongFormVisibleActions(capabilities) }
    val actionFocusRequesters = remember(visibleActions) {
        visibleActions.associateWith { FocusRequester() }
    }
    val safeDurationMs = durationMs.coerceAtLeast(0L)
    LaunchedEffect(visibleActions) {
        if (focusedAction !in visibleActions) {
            focusedAction = TvLongFormControlAction.PlayPause
            if (mode == TvLongFormInteractionMode.Controls) actionFocusRequesters[focusedAction]?.tryRequestFocus()
        }
    }
    val effectivePositionMs = when (mode) {
        TvLongFormInteractionMode.PrecisionSeek -> precisionSeekTargetMs
        else -> pendingStepSeek?.targetMs ?: positionMs.coerceAtLeast(0L)
    }

    fun updateMode(nextMode: TvLongFormInteractionMode) {
        mode = nextMode
        lastInteractionAt = android.os.SystemClock.uptimeMillis()
    }

    fun clampPosition(targetMs: Long): Long = if (safeDurationMs > 0L) {
        targetMs.coerceIn(0L, safeDurationMs)
    } else {
        targetMs.coerceAtLeast(0L)
    }

    fun showCenterFeedback(icon: ImageVector, text: String, stepSeek: Boolean = false) {
        centerFeedback = TvChromeCenterFeedback(icon, text, stepSeek)
        centerFeedbackJob?.cancel()
        centerFeedbackJob = scope.launch {
            delay(900L)
            centerFeedback = null
        }
    }

    fun togglePlayback() {
        onTogglePlayPause()
        showCenterFeedback(
            icon = if (isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow,
            text = if (isPlaying) "已暂停" else "继续播放",
        )
    }

    fun setPlaybackIntent(shouldPlay: Boolean) {
        onSetPlaybackIntent(shouldPlay)
        showCenterFeedback(
            icon = if (shouldPlay) Icons.Filled.PlayArrow else Icons.Filled.Pause,
            text = if (shouldPlay) "继续播放" else "已暂停",
        )
    }

    fun setStepSeek(value: TvStepSeek?) {
        pendingStepSeek = value
        onStepSeekPending(value != null)
    }

    fun commitStepSeek() {
        val pending = pendingStepSeek ?: return
        setStepSeek(null)
        onSeekTo(pending.targetMs)
    }

    fun performStepSeek(deltaMs: Long) {
        val next = nextTvStepSeek(pendingStepSeek, positionMs, safeDurationMs, deltaMs)
        setStepSeek(next)
        val (anchor, target) = next
        showCenterFeedback(
            icon = if (target >= anchor) Icons.Filled.FastForward else Icons.Filled.FastRewind,
            stepSeek = true,
            text = buildString {
                append(if (target >= anchor) "+" else "-")
                append(formatTvLongFormTime(abs(target - anchor)))
                append("  ")
                append(formatTvLongFormTime(target))
            },
        )
        seekCommitJob?.cancel()
        seekCommitJob = scope.launch {
            delay(TvLongFormSeekCommitDelayMillis)
            commitStepSeek()
        }
    }

    fun revealControls() {
        focusedAction = TvLongFormControlAction.PlayPause
        updateMode(TvLongFormInteractionMode.Controls)
    }

    fun hideControls() {
        updateMode(TvLongFormInteractionMode.Hidden)
        rootFocusRequester.tryRequestFocus()
    }

    fun beginPrecisionSeek() {
        if (mode == TvLongFormInteractionMode.PrecisionSeek) return
        seekCommitJob?.cancel()
        setStepSeek(null)
        precisionSeekStartMs = effectivePositionMs
        precisionSeekTargetMs = clampPosition(effectivePositionMs)
        updateMode(TvLongFormInteractionMode.PrecisionSeek)
    }

    fun closePanel() {
        updateMode(TvLongFormInteractionMode.Controls)
        actionFocusRequesters[focusedAction]?.tryRequestFocus()
    }

    BackHandler(enabled = !blockingUiVisible) {
        if (skipSelected) {
            skipSelected = false
            return@BackHandler
        }
        when (resolveTvLongFormBackAction(mode)) {
            TvLongFormBackAction.ClosePanel -> closePanel()
            TvLongFormBackAction.CancelPrecisionSeek -> {
                precisionSeekTargetMs = precisionSeekStartMs
                updateMode(TvLongFormInteractionMode.Controls)
                actionFocusRequesters[TvLongFormControlAction.PlayPause]?.tryRequestFocus()
            }
            TvLongFormBackAction.HideControls -> hideControls()
            TvLongFormBackAction.ExitPlayback -> onExitPlayback()
        }
    }

    LaunchedEffect(mode) {
        onInteractionModeChanged(mode)
    }

    LaunchedEffect(blockingUiVisible, cloud?.selectedId) {
        seekCommitJob?.cancel()
        setStepSeek(null)
        if (centerFeedback?.stepSeek == true) centerFeedback = null
        if (blockingUiVisible && mode != TvLongFormInteractionMode.Hidden) {
            updateMode(TvLongFormInteractionMode.Hidden)
        }
    }

    LaunchedEffect(mode, blockingUiVisible) {
        if (blockingUiVisible) return@LaunchedEffect
        when (mode) {
            TvLongFormInteractionMode.Hidden -> rootFocusRequester.tryRequestFocus()
            TvLongFormInteractionMode.Controls -> {
                delay(16L)
                (actionFocusRequesters[focusedAction] ?: actionFocusRequesters[TvLongFormControlAction.PlayPause])?.tryRequestFocus()
            }
            TvLongFormInteractionMode.PrecisionSeek -> {
                delay(16L)
                timelineFocusRequester.tryRequestFocus()
            }
            else -> Unit
        }
    }

    LaunchedEffect(isPlaying, mode, lastInteractionAt, blockingUiVisible) {
        if (!isPlaying || mode != TvLongFormInteractionMode.Controls || blockingUiVisible) {
            return@LaunchedEffect
        }
        val startedAt = lastInteractionAt
        delay(TvLongFormControlsAutoHideMillis)
        if (
            startedAt == lastInteractionAt &&
            shouldAutoHideTvLongFormControls(
                isPlaying = isPlaying,
                mode = mode,
                idleMs = TvLongFormControlsAutoHideMillis,
            )
        ) {
            hideControls()
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .focusRequester(rootFocusRequester)
            .onPreviewKeyEvent { event ->
                if (blockingUiVisible) return@onPreviewKeyEvent false
                val nativeEvent = event.nativeKeyEvent
                val keyCode = nativeEvent.keyCode
                val confirmation = confirmKey.resolve(
                    keyCode, nativeEvent.action, nativeEvent.repeatCount, mode,
                    pending = pendingStepSeek != null, stepFeedback = centerFeedback?.stepSeek == true,
                    skipSelected = skipSelected,
                )
                when (confirmation) {
                    TvConfirmAction.Skip -> {
                        skipSelected = false
                        prompt?.let(onSkip)
                        return@onPreviewKeyEvent true
                    }
                    TvConfirmAction.FinishStep -> {
                        // 跳转已自动执行但提示仍可见时，确定只收起提示。
                        seekCommitJob?.cancel()
                        commitStepSeek()
                        centerFeedback = null
                        return@onPreviewKeyEvent true
                    }
                    TvConfirmAction.CommitTimeline -> {
                        onSeekTo(precisionSeekTargetMs)
                        updateMode(TvLongFormInteractionMode.Controls)
                        return@onPreviewKeyEvent true
                    }
                    TvConfirmAction.Toggle -> {
                        togglePlayback()
                        revealControls()
                        return@onPreviewKeyEvent true
                    }
                    TvConfirmAction.Consume -> return@onPreviewKeyEvent true
                    TvConfirmAction.Pass -> Unit
                }
                if (nativeEvent.action != AndroidKeyEvent.ACTION_DOWN) {
                    return@onPreviewKeyEvent false
                }
                when (resolveTvLongFormMediaPlaybackCommand(keyCode)) {
                    TvLongFormMediaPlaybackCommand.Play -> {
                        setPlaybackIntent(true)
                        return@onPreviewKeyEvent true
                    }
                    TvLongFormMediaPlaybackCommand.Pause -> {
                        setPlaybackIntent(false)
                        return@onPreviewKeyEvent true
                    }
                    TvLongFormMediaPlaybackCommand.Toggle -> {
                        togglePlayback()
                        return@onPreviewKeyEvent true
                    }
                    null -> Unit
                }
                if (mode == TvLongFormInteractionMode.PrecisionSeek &&
                    (keyCode == AndroidKeyEvent.KEYCODE_MEDIA_REWIND || keyCode == AndroidKeyEvent.KEYCODE_MEDIA_FAST_FORWARD)) {
                    val direction = if (keyCode == AndroidKeyEvent.KEYCODE_MEDIA_FAST_FORWARD) 1 else -1
                    precisionSeekTargetMs = clampPosition(precisionSeekTargetMs +
                        direction * tvPreviewSeekStepMs(tvSeekStepSeconds, nativeEvent.repeatCount))
                    return@onPreviewKeyEvent true
                }
                if (keyCode == AndroidKeyEvent.KEYCODE_MEDIA_REWIND) {
                    performStepSeek(-tvSeekStepSeconds.coerceAtLeast(1) * 1_000L)
                    return@onPreviewKeyEvent true
                }
                if (keyCode == AndroidKeyEvent.KEYCODE_MEDIA_FAST_FORWARD) {
                    performStepSeek(tvSeekStepSeconds.coerceAtLeast(1) * 1_000L)
                    return@onPreviewKeyEvent true
                }
                if (resolveTvLongFormBackAction(mode) == TvLongFormBackAction.ClosePanel) {
                    if (keyCode == AndroidKeyEvent.KEYCODE_DPAD_LEFT && mode != TvLongFormInteractionMode.EpisodePanel) {
                        closePanel()
                        return@onPreviewKeyEvent true
                    }
                    return@onPreviewKeyEvent false
                }
                if (mode != TvLongFormInteractionMode.Hidden) {
                    return@onPreviewKeyEvent false
                }
                when (keyCode) {
                    AndroidKeyEvent.KEYCODE_DPAD_UP -> {
                        // 剧集、合集由外层优先接管上键，普通影片可直接打开播放定位。
                        focusedAction = TvLongFormControlAction.Bookmarks
                        updateMode(TvLongFormInteractionMode.BookmarkPanel)
                        true
                    }
                    AndroidKeyEvent.KEYCODE_DPAD_DOWN -> {
                        if (prompt != null && !skipSelected) skipSelected = true else revealControls()
                        true
                    }
                    AndroidKeyEvent.KEYCODE_DPAD_LEFT, AndroidKeyEvent.KEYCODE_DPAD_RIGHT -> {
                        val direction = if (keyCode == AndroidKeyEvent.KEYCODE_DPAD_RIGHT) 1 else -1
                        performStepSeek(direction * tvPreviewSeekStepMs(tvSeekStepSeconds, nativeEvent.repeatCount))
                        true
                    }
                    else -> false
                }
            }.focusable(enabled = !blockingUiVisible),
    ) {
        AnimatedVisibility(
            visible = mode != TvLongFormInteractionMode.Hidden && !blockingUiVisible,
            enter = fadeIn(tween(180)),
            exit = fadeOut(tween(160)),
            modifier = Modifier.fillMaxSize(),
        ) {
            TvLongFormControlsLayer(
                chapters = chapters,
                title = title,
                secondaryTitle = secondaryTitle,
                playbackSpeed = playbackSpeed,
                marks = marks,
                onBack = onExitPlayback,
                quality = cloud?.choices?.firstOrNull { it.id == cloud.selectedId }?.label,
                seekStep = tvSeekStepSeconds,
                isPlaying = isPlaying,
                positionMs = effectivePositionMs,
                durationMs = safeDurationMs,
                mode = mode,
                visibleActions = visibleActions,
                focusedAction = focusedAction,
                actionFocusRequesters = actionFocusRequesters,
                timelineFocusRequester = timelineFocusRequester,
                onTimelineFocused = { beginPrecisionSeek() },
                onTimelineKey = { keyCode, repeats ->
                    val seekStep = tvPreviewSeekStepMs(tvSeekStepSeconds, repeats)
                    when (keyCode) {
                        AndroidKeyEvent.KEYCODE_DPAD_LEFT -> {
                            precisionSeekTargetMs = clampPosition(
                                precisionSeekTargetMs - seekStep,
                            )
                            true
                        }
                        AndroidKeyEvent.KEYCODE_DPAD_RIGHT -> {
                            precisionSeekTargetMs = clampPosition(
                                precisionSeekTargetMs + seekStep,
                            )
                            true
                        }
                        AndroidKeyEvent.KEYCODE_DPAD_UP -> true
                        AndroidKeyEvent.KEYCODE_DPAD_DOWN -> {
                            precisionSeekTargetMs = precisionSeekStartMs
                            updateMode(TvLongFormInteractionMode.Controls)
                            actionFocusRequesters[TvLongFormControlAction.PlayPause]?.tryRequestFocus()
                            true
                        }
                        else -> false
                    }
                },
                onActionFocused = { action ->
                    focusedAction = action
                    lastInteractionAt = android.os.SystemClock.uptimeMillis()
                },
                onActionClick = { action ->
                    lastInteractionAt = android.os.SystemClock.uptimeMillis()
                    when (action) {
                        TvLongFormControlAction.Rewind -> performStepSeek(-tvSeekStepSeconds.coerceAtLeast(1) * 1_000L)
                        TvLongFormControlAction.PlayPause -> togglePlayback()
                        TvLongFormControlAction.Forward -> performStepSeek(tvSeekStepSeconds.coerceAtLeast(1) * 1_000L)
                        TvLongFormControlAction.Speed -> updateMode(TvLongFormInteractionMode.SpeedPanel)
                        TvLongFormControlAction.Bookmarks -> updateMode(TvLongFormInteractionMode.BookmarkPanel)
                        TvLongFormControlAction.NextEpisode -> onPlayNextEpisode?.invoke()
                        TvLongFormControlAction.Subtitles -> updateMode(TvLongFormInteractionMode.SubtitlePanel)
                        TvLongFormControlAction.Quality -> updateMode(TvLongFormInteractionMode.QualityPanel)
                        TvLongFormControlAction.AudioTracks -> updateMode(TvLongFormInteractionMode.AudioPanel)
                        TvLongFormControlAction.Episodes -> onOpenEpisodes?.invoke() ?: updateMode(TvLongFormInteractionMode.EpisodePanel)
                    }
                },
            )
        }

        centerFeedback?.let { feedback ->
            TvLongFormCenterFeedback(
                feedback = feedback,
                modifier = Modifier.align(Alignment.Center),
            )
        }

        if (prompt != null) {
            Text(
                text = if (skipSelected) "确定跳过${prompt.label}　·　返回取消" else "↓  跳过${prompt.label}",
                color = if (skipSelected) AppChrome.Canvas else AppChrome.TextPrimary,
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.align(Alignment.TopEnd).padding(32.dp)
                    .background(if (skipSelected) AppChrome.Accent else AppChrome.Canvas.copy(.92f), AppChrome.ChipShape)
                    .padding(horizontal = 18.dp, vertical = 12.dp),
            )
        }

        if (!resumeNoticeText.isNullOrBlank() && mode == TvLongFormInteractionMode.Hidden && !blockingUiVisible) {
            Text(
                text = resumeNoticeText,
                color = AppChrome.TextPrimary,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier
                    .align(Alignment.BottomStart)
                    .padding(start = TvLongFormSafeHorizontal, bottom = 72.dp)
                    .background(AppChrome.Canvas.copy(alpha = 0.72f), AppChrome.ChipShape)
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        when (loadingFeedback) {
            TvLongFormLoadingFeedback.Startup,
            TvLongFormLoadingFeedback.Buffering,
            -> CircularProgressIndicator(
                color = AppChrome.TextPrimary,
                strokeWidth = 3.dp,
                modifier = Modifier
                    .align(Alignment.Center)
                    .size(if (loadingFeedback == TvLongFormLoadingFeedback.Startup) 42.dp else 30.dp),
            )
            else -> Unit
        }

        TvLongFormRightPanel(
            chapters = chapters,
            dialogue = dialogue,
            playbackSpeed = playbackSpeed,
            onSpeed = { onSpeed(it); closePanel() },
            marks = marks,
            currentPositionMs = positionMs.takeIf { showCurrentPositionInBookmarks },
            onBookmark = { id ->
                when (id) {
                    "current" -> hideControls()
                    "save" -> {
                        val at = positionMs.coerceAtLeast(0L) / 1000 * 1000
                        onMarksChanged((marks + at).distinct().sorted())
                        showCenterFeedback(Icons.Filled.BookmarkBorder, "已收藏 ${formatTvLongFormTime(at)}")
                    }
                    "clear" -> onMarksChanged(emptyList())
                    else -> id.substringAfterLast(':').toLongOrNull()?.let { onSeekTo(clampPosition(it)) }
                }
                if (id != "current") closePanel()
            },
            cloud = cloud,
            onSelectQuality = { id ->
                onSelectQuality(id)
                closePanel()
            },
            mode = mode,
            subtitleSettings = subtitleSettings,
            subtitleTracks = subtitleTracks,
            selectedSubtitleTrackId = selectedSubtitleTrackId,
            subtitlePreferenceMode = subtitlePreferenceMode,
            audioTracks = audioTracks,
            selectedAudioTrackId = selectedAudioTrackId,
            seasons = seasons,
            selectedSeasonNumber = panelSeasonNumber,
            currentEpisodeId = currentEpisodeId,
            onSelectSubtitleTrack = onSelectSubtitleTrack,
            onSelectAudioTrack = onSelectAudioTrack,
            onSelectSeason = { panelSeasonNumber = it },
            onSelectEpisode = { option ->
                if (option.current) {
                    closePanel()
                } else {
                    onSelectEpisode(option)
                    updateMode(TvLongFormInteractionMode.Hidden)
                }
            },
        )
    }
}

@Composable
private fun TvLongFormControlsLayer(
    chapters: List<TvTimedText>,
    title: String,
    secondaryTitle: String?,
    playbackSpeed: Float,
    marks: List<Long>,
    isPlaying: Boolean,
    positionMs: Long,
    durationMs: Long,
    mode: TvLongFormInteractionMode,
    visibleActions: List<TvLongFormControlAction>,
    focusedAction: TvLongFormControlAction,
    actionFocusRequesters: Map<TvLongFormControlAction, FocusRequester>,
    timelineFocusRequester: FocusRequester,
    onTimelineFocused: () -> Unit,
    onBack: () -> Unit,
    quality: String?,
    seekStep: Int,
    onTimelineKey: (Int, Int) -> Boolean,
    onActionFocused: (TvLongFormControlAction) -> Unit,
    onActionClick: (TvLongFormControlAction) -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(
                Brush.verticalGradient(
                    0f to Color.Black.copy(alpha = 0.72f),
                    0.24f to Color.Transparent,
                    0.62f to Color.Transparent,
                    1f to Color.Black.copy(alpha = 0.88f),
                ),
            ),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = TvLongFormSafeHorizontal, vertical = TvLongFormSafeVertical),
            horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically,
        ) {
            TvIconActionButton(Icons.AutoMirrored.Filled.ArrowBack, "退出播放", onBack, size = 38.dp, iconSize = 19.dp)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(title, color = AppChrome.TextPrimary, fontSize = 21.sp, fontWeight = FontWeight.SemiBold,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (!secondaryTitle.isNullOrBlank()) Text(secondaryTitle, color = AppChrome.TextSecondary,
                    fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            PlaybackClock(tvRemainingPlaybackMs(durationMs, positionMs, playbackSpeed))
        }

        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .padding(horizontal = TvLongFormSafeHorizontal, vertical = TvLongFormSafeVertical),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            TvLongFormTimeline(
                chapters = chapters,
                marks = marks,
                positionMs = positionMs,
                durationMs = durationMs,
                seeking = mode == TvLongFormInteractionMode.PrecisionSeek,
                focusRequester = timelineFocusRequester,
                onFocused = onTimelineFocused,
                onKey = onTimelineKey,
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(7.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                val tools = visibleActions.dropWhile { it != TvLongFormControlAction.Bookmarks }.drop(1)
                visibleActions.forEach { action ->
                    if (action == tools.firstOrNull()) Spacer(Modifier.weight(1f))
                    TvLongFormIconButton(
                        action = action,
                        label = when (action) {
                            TvLongFormControlAction.Speed -> speedLabel(playbackSpeed)
                            TvLongFormControlAction.Quality -> quality ?: "画质"
                            TvLongFormControlAction.Rewind, TvLongFormControlAction.Forward -> "${seekStep}秒"
                            TvLongFormControlAction.PlayPause -> null
                            TvLongFormControlAction.Bookmarks -> "定位"
                            else -> action.displayLabel(isPlaying)
                        },
                        isPlaying = isPlaying,
                        focused = focusedAction == action && mode == TvLongFormInteractionMode.Controls,
                        focusRequester = actionFocusRequesters.getValue(action),
                        onFocused = { onActionFocused(action) },
                        onMoveFocus = { move ->
                            val next = resolveTvLongFormHorizontalFocus(action, move, visibleActions)
                            actionFocusRequesters[next]?.tryRequestFocus()
                        },
                        onMoveUp = { timelineFocusRequester.tryRequestFocus() },
                        onClick = { onActionClick(action) },
                    )
                }
            }
        }
    }
}

internal fun speedLabel(speed: Float) = speed.toString().removeSuffix(".0") + "×"

@Composable
private fun PlaybackClock(remaining: Long) {
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1_000)
            now = System.currentTimeMillis()
        }
    }
    val clock = remember { java.text.SimpleDateFormat("HH:mm", java.util.Locale.ROOT) }
    if (remaining > 0L) Text("预计 ${clock.format(java.util.Date(now + remaining))} 结束", fontSize = 13.sp,
        color = AppChrome.TextSecondary)
    Spacer(Modifier.size(1.dp, 16.dp).background(AppChrome.Divider))
    Text(clock.format(java.util.Date(now)), color = AppChrome.TextPrimary, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
}

@Composable
private fun TvLongFormTimeline(
    chapters: List<TvTimedText>,
    marks: List<Long>,
    positionMs: Long,
    durationMs: Long,
    seeking: Boolean,
    focusRequester: FocusRequester,
    onFocused: () -> Unit,
    onKey: (Int, Int) -> Boolean,
) {
    var focused by remember { mutableStateOf(false) }
    val progress = if (durationMs > 0L) {
        (positionMs.toFloat() / durationMs.toFloat()).coerceIn(0f, 1f)
    } else {
        0f
    }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .focusRequester(focusRequester)
            .onFocusChanged { state ->
                val nowFocused = state.isFocused || state.hasFocus
                if (nowFocused && !focused) onFocused()
                focused = nowFocused
            }
            .onPreviewKeyEvent { event ->
                if (event.nativeKeyEvent.action != AndroidKeyEvent.ACTION_DOWN) false
                else onKey(event.nativeKeyEvent.keyCode, event.nativeKeyEvent.repeatCount)
            }
            .focusable(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            if (seeking) Text("左右调整位置   ·   确定跳转   ·   返回取消", color = AppChrome.Accent, fontSize = 14.sp)
            else chapters.lastOrNull { it.atMs <= positionMs }?.let { chapter ->
                Text(chapter.text, color = AppChrome.TextPrimary, fontSize = 14.sp, maxLines = 1,
                    modifier = Modifier.fillMaxWidth(.6f), overflow = TextOverflow.Ellipsis)
            }
            Spacer(Modifier.weight(1f))
            Text(formatTvLongFormTime(positionMs), fontWeight = FontWeight.Bold, color = AppChrome.TextPrimary)
            Text("   /   " + formatTvLongFormTime(durationMs), color = AppChrome.TextSecondary)
        }
        BoxWithConstraints(Modifier.fillMaxWidth().height(18.dp), contentAlignment = Alignment.CenterStart) {
            val thickness = if (focused || seeking) 6.dp else 4.dp
            Spacer(Modifier.fillMaxWidth().height(thickness).background(AppChrome.TextPrimary.copy(.3f), AppChrome.PillShape))
            Spacer(Modifier.fillMaxWidth(progress).height(thickness).background(AppChrome.ActionGradient, AppChrome.PillShape))
            if (durationMs > 0L) chapters.forEach { chapter ->
                if (chapter.atMs in 1 until durationMs) {
                    Spacer(Modifier.offset(x = (maxWidth - 2.dp) * (chapter.atMs.toFloat() / durationMs))
                        .size(2.dp, thickness).background(AppChrome.Canvas))
                }
            }
            if (durationMs > 0L) marks.forEach { at ->
                Spacer(Modifier.offset(x = (maxWidth - 2.dp) * (at.toFloat() / durationMs))
                    .size(2.dp, 10.dp).background(AppChrome.TextPrimary))
            }
            val knob = if (focused || seeking) 16.dp else 10.dp
            Spacer(Modifier.offset(x = (maxWidth - knob) * progress).size(knob).background(AppChrome.Accent, CircleShape))
        }
    }
}

@Composable
private fun TvLongFormIconButton(
    action: TvLongFormControlAction,
    label: String?,
    isPlaying: Boolean,
    focused: Boolean,
    focusRequester: FocusRequester,
    onFocused: () -> Unit,
    onMoveFocus: (TvLongFormFocusMove) -> Unit,
    onMoveUp: () -> Unit,
    onClick: () -> Unit,
) {
    val icon = action.icon(isPlaying)
    val primary = action == TvLongFormControlAction.PlayPause
    val ink = if (focused || primary) AppChrome.Canvas else AppChrome.TextPrimary
    val compact = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp < 880
    val showLabel = label != null && (!compact || action == TvLongFormControlAction.Speed)
    Surface(
        color = if (focused) AppChrome.Accent else if (primary) AppChrome.TextPrimary else Color.Transparent,
        contentColor = ink,
        shape = AppChrome.PillShape,
        modifier = Modifier
            .then(if (primary) Modifier.size(48.dp) else Modifier.height(40.dp).widthIn(min = 40.dp, max = 92.dp))
            .focusRequester(focusRequester)
            .onFocusChanged { state -> if (state.isFocused || state.hasFocus) onFocused() }
            .onPreviewKeyEvent { event ->
                if (event.nativeKeyEvent.action != AndroidKeyEvent.ACTION_DOWN) {
                    return@onPreviewKeyEvent false
                }
                when (event.nativeKeyEvent.keyCode) {
                    AndroidKeyEvent.KEYCODE_DPAD_LEFT -> {
                        onMoveFocus(TvLongFormFocusMove.Left)
                        true
                    }
                    AndroidKeyEvent.KEYCODE_DPAD_RIGHT -> {
                        onMoveFocus(TvLongFormFocusMove.Right)
                        true
                    }
                    AndroidKeyEvent.KEYCODE_DPAD_UP -> {
                        onMoveUp()
                        true
                    }
                    AndroidKeyEvent.KEYCODE_DPAD_DOWN -> true
                    else -> false
                }
            }
            .tvFocusableScaleOnly(focusedScale = 1.08f, ownsFocus = false)
            .clickable(onClick = onClick),
    ) {
        Row(Modifier.padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally)) {
            Icon(icon, action.displayLabel(isPlaying), tint = ink, modifier = Modifier.size(if (primary) 29.dp else 20.dp))
            if (showLabel) Text(label.orEmpty(), color = ink, fontWeight = FontWeight.SemiBold, fontSize = 13.sp,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

@Composable
private fun TvLongFormCenterFeedback(
    feedback: TvChromeCenterFeedback,
    modifier: Modifier = Modifier,
) {
    Surface(
        color = Color.Black.copy(alpha = 0.70f),
        contentColor = Color.White,
        shape = CircleShape,
        modifier = modifier.size(116.dp),
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            Icon(
                imageVector = feedback.icon,
                contentDescription = null,
                tint = Color.White,
                modifier = Modifier.size(36.dp),
            )
            Text(
                text = feedback.text,
                color = Color.White,
                style = MaterialTheme.typography.labelMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun TvLongFormRightPanel(
    dialogue: TvDialogueHistory,
    chapters: List<TvTimedText>,
    playbackSpeed: Float,
    onSpeed: (Float) -> Unit,
    marks: List<Long>,
    currentPositionMs: Long?,
    onBookmark: (String) -> Unit,
    cloud: CloudPlayback?,
    onSelectQuality: (String) -> Unit,
    mode: TvLongFormInteractionMode,
    subtitleSettings: TvSubtitleSettings,
    subtitleTracks: List<SubtitleTrackDto>,
    selectedSubtitleTrackId: String?,
    subtitlePreferenceMode: TvSubtitlePreferenceMode,
    audioTracks: List<LongFormAudioTrack>,
    selectedAudioTrackId: String?,
    seasons: List<TvLongFormSeasonOption>,
    selectedSeasonNumber: Int?,
    currentEpisodeId: String?,
    onSelectSubtitleTrack: (TvSubtitlePreferenceMode, String?) -> Unit,
    onSelectAudioTrack: (String?) -> Unit,
    onSelectSeason: (Int) -> Unit,
    onSelectEpisode: (TvLongFormEpisodeOption) -> Unit,
) {
    val visible = mode in setOf(
        TvLongFormInteractionMode.SpeedPanel,
        TvLongFormInteractionMode.BookmarkPanel,
        TvLongFormInteractionMode.SubtitlePanel,
        TvLongFormInteractionMode.AudioPanel,
        TvLongFormInteractionMode.QualityPanel,
        TvLongFormInteractionMode.EpisodePanel,
    )
    AnimatedVisibility(
        visible = visible,
        enter = slideInHorizontally(tween(220)) { it } + fadeIn(tween(180)),
        exit = slideOutHorizontally(tween(180)) { it } + fadeOut(tween(140)),
        modifier = Modifier.fillMaxSize(),
    ) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.CenterEnd) {
            Column(
                modifier = Modifier
                    .fillMaxHeight()
                    .width(TvLongFormPanelWidth)
                    .background(AppChrome.Canvas.copy(alpha = 0.98f))
                    .padding(
                        start = 28.dp,
                        end = TvLongFormSafeHorizontal,
                        top = TvLongFormSafeVertical,
                        bottom = TvLongFormSafeVertical,
                    ),
                verticalArrangement = Arrangement.spacedBy(18.dp),
            ) {
                when (mode) {
                    TvLongFormInteractionMode.SpeedPanel -> {
                        Text("播放速度", color = AppChrome.TextPrimary, style = MaterialTheme.typography.headlineSmall)
                        TvLongFormOptionList(tvPlaybackSpeeds.map {
                            TvChromePanelOption(it.toString(), speedLabel(it), if (it == 1f) "正常速度" else "", playbackSpeed == it)
                        }) { it.id?.toFloatOrNull()?.let(onSpeed) }
                    }
                    TvLongFormInteractionMode.BookmarkPanel -> {
                        val recent = remember(dialogue) { dialogue.latest() }
                        Text("播放定位", color = AppChrome.TextPrimary, style = MaterialTheme.typography.headlineSmall)
                        TvLongFormOptionList(buildList {
                            if (currentPositionMs != null) {
                                add(TvChromePanelOption("current", "当前位置", formatTvLongFormTime(currentPositionMs), true))
                            }
                            add(TvChromePanelOption("save", "收藏此刻", "记录当前播放位置", false))
                            marks.forEachIndexed { index, time ->
                                add(TvChromePanelOption(time.toString(), formatTvLongFormTime(time), "跳至第 ${index + 1} 个时刻", false))
                            }
                            chapters.forEach { chapter ->
                                add(TvChromePanelOption("chapter:${chapter.atMs}", chapter.text,
                                    "章节  ·  ${formatTvLongFormTime(chapter.atMs)}", false))
                            }
                            recent.forEachIndexed { index, line ->
                                add(TvChromePanelOption("line:$index:${(line.atMs - 800L).coerceAtLeast(0)}", line.text,
                                    "回看对白  ·  ${formatTvLongFormTime(line.atMs)}", false))
                            }
                            if (marks.isNotEmpty()) add(TvChromePanelOption("clear", "清空本片时刻", "", false))
                        }) { it.id?.let(onBookmark) }
                    }
                    TvLongFormInteractionMode.SubtitlePanel -> TvLongFormSubtitlePanel(
                        settings = subtitleSettings,
                        offerOriginal = cloud != null && cloud.selectedId != "original" && cloud.choices.any { it.id == "original" },
                        onOriginal = { onSelectQuality("original") },
                        tracks = subtitleTracks,
                        selectedTrackId = selectedSubtitleTrackId,
                        preferenceMode = subtitlePreferenceMode,
                        onSelect = onSelectSubtitleTrack,
                    )
                    TvLongFormInteractionMode.QualityPanel -> if (cloud != null) {
                        Text("清晰度", color = Color.White, style = MaterialTheme.typography.headlineSmall)
                        TvLongFormOptionList(
                            options = cloud.choices.mapIndexed { index, option ->
                                val hint = when {
                                    option.id == "original" -> "直接播放网盘文件，需设备支持"
                                    index == 0 -> "默认最高在线画质"
                                    else -> "115 在线画质"
                                }
                                TvChromePanelOption(option.id, option.label, hint, option.id == cloud.selectedId)
                            },
                            onSelect = { option -> option.id?.let(onSelectQuality) },
                        )
                    }
                    TvLongFormInteractionMode.AudioPanel -> TvLongFormAudioPanel(
                        offerOriginal = cloud != null && cloud.selectedId != "original" && cloud.choices.any { it.id == "original" },
                        onOriginal = { onSelectQuality("original") },
                        tracks = audioTracks,
                        selectedTrackId = selectedAudioTrackId,
                        onSelect = onSelectAudioTrack,
                    )
                    TvLongFormInteractionMode.EpisodePanel -> TvLongFormEpisodePanel(
                        seasons = seasons,
                        selectedSeasonNumber = selectedSeasonNumber,
                        currentEpisodeId = currentEpisodeId,
                        onSelectSeason = onSelectSeason,
                        onSelectEpisode = onSelectEpisode,
                    )
                    else -> Unit
                }
            }
        }
    }
}

@Composable
private fun TvLongFormSubtitlePanel(
    offerOriginal: Boolean,
    onOriginal: () -> Unit,
    settings: TvSubtitleSettings,
    tracks: List<SubtitleTrackDto>,
    selectedTrackId: String?,
    preferenceMode: TvSubtitlePreferenceMode,
    onSelect: (TvSubtitlePreferenceMode, String?) -> Unit,
) {
    Text("字幕", color = Color.White, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
    if (!offerOriginal && tracks.isEmpty()) {
        Text("当前播放源未识别到可用的字幕轨道", color = Color.LightGray)
        return
    }
    val options = remember(tracks, offerOriginal, selectedTrackId, preferenceMode, settings.size, settings.lift, settings.delayMs) {
        listOf<TvChromePanelOption>(
            TvChromePanelOption(
                TvLongFormSubtitleAutoOptionId,
                "自动选择",
                "跟随视频默认字幕",
                preferenceMode == TvSubtitlePreferenceMode.AUTO,
            ),
            TvChromePanelOption(
                TvLongFormSubtitleOffOptionId,
                "关闭字幕",
                "",
                preferenceMode == TvSubtitlePreferenceMode.OFF,
            ),
        ) + listOfNotNull(
            if (offerOriginal) TvChromePanelOption("original", "切至原画查看内嵌字幕", "切换后重新打开字幕菜单选轨", false) else null,
        ) + tracks.map {
            TvChromePanelOption(
                it.id,
                subtitleTrackDisplayLabel(it),
                if (it.url.isBlank()) "当前播放源" else it.format.uppercase(),
                preferenceMode == TvSubtitlePreferenceMode.SPECIFIC && it.id == selectedTrackId,
            )
        } + listOf(
            TvChromePanelOption("size+", "放大文字", "${settings.size}%", false),
            TvChromePanelOption("size-", "缩小文字", "${settings.size}%", false),
            TvChromePanelOption("lift+", "字幕上移", "${settings.lift}%", false),
            TvChromePanelOption("lift-", "字幕下移", "${settings.lift}%", false),
            TvChromePanelOption("delay-", "提前 0.25 秒", "本集偏移 ${settings.delayMs} 毫秒", false),
            TvChromePanelOption("delay+", "延后 0.25 秒", "本集偏移 ${settings.delayMs} 毫秒", false),
            TvChromePanelOption("reset", "还原字幕设置", "", false),
        )
    }
    TvLongFormOptionList(
        options = options,
        onSelect = { option ->
            when (option.id) {
                "original" -> onOriginal()
                "size+" -> settings.adjust(scale = 10)
                "size-" -> settings.adjust(scale = -10)
                "lift+" -> settings.adjust(move = 2)
                "lift-" -> settings.adjust(move = -2)
                "delay-" -> settings.adjust(delay = -250)
                "delay+" -> settings.adjust(delay = 250)
                "reset" -> settings.adjust(100 - settings.size, -settings.lift, -settings.delayMs)
                TvLongFormSubtitleAutoOptionId -> onSelect(TvSubtitlePreferenceMode.AUTO, null)
                TvLongFormSubtitleOffOptionId -> onSelect(TvSubtitlePreferenceMode.OFF, null)
                else -> onSelect(TvSubtitlePreferenceMode.SPECIFIC, option.id)
            }
        },
    )
}

@Composable
private fun TvLongFormAudioPanel(
    offerOriginal: Boolean,
    onOriginal: () -> Unit,
    tracks: List<LongFormAudioTrack>,
    selectedTrackId: String?,
    onSelect: (String?) -> Unit,
) {
    Text("音轨", color = Color.White, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
    if (tracks.isEmpty()) Text("当前画质未识别到可播放的音轨", color = AppChrome.TextSecondary)
    val options = remember(tracks, selectedTrackId, offerOriginal) {
        buildList {
            if (tracks.isNotEmpty()) {
                val current = tracks.firstOrNull { it.selected }
                val hint = current?.let { listOf(it.label, it.detail).filter(String::isNotBlank).joinToString(" · ") }
                add(TvChromePanelOption(null, "自动选择", hint ?: "跟随视频默认音轨", selectedTrackId.isNullOrBlank()))
                tracks.forEach { add(TvChromePanelOption(it.id, it.label, it.detail, it.id == selectedTrackId)) }
            }
            if (offerOriginal) add(TvChromePanelOption("original", "切至原画查看音轨", "切换后重新打开音轨菜单", false))
        }
    }
    if (options.isNotEmpty()) TvLongFormOptionList(options = options) {
        if (it.id == "original") onOriginal() else onSelect(it.id)
    }
}

@Composable
private fun TvLongFormOptionList(
    options: List<TvChromePanelOption>,
    onSelect: (TvChromePanelOption) -> Unit,
) {
    val selectedIndex = options.indexOfFirst { it.selected }.coerceAtLeast(0)
    val initialFocusRequester = remember { FocusRequester() }
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = selectedIndex)
    LaunchedEffect(options.map { it.id }, selectedIndex) {
        delay(32L)
        initialFocusRequester.tryRequestFocus()
    }
    LazyColumn(
        state = listState,
        verticalArrangement = Arrangement.spacedBy(8.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        itemsIndexed(options, key = { _, option -> option.id ?: "auto" }) { index, option ->
            TvLongFormPanelRow(
                title = option.title,
                supporting = option.supporting,
                selected = option.selected,
                enabled = true,
                onClick = { onSelect(option) },
                modifier = if (index == selectedIndex) {
                    Modifier.focusRequester(initialFocusRequester)
                } else {
                    Modifier
                },
            )
        }
    }
}

@Composable
internal fun TvLongFormEpisodePanel(
    seasons: List<TvLongFormSeasonOption>,
    selectedSeasonNumber: Int?,
    currentEpisodeId: String?,
    onSelectSeason: (Int) -> Unit,
    onSelectEpisode: (TvLongFormEpisodeOption) -> Unit,
) {
    Text("选集", color = Color.White, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
    val seasonState = rememberLazyListState(seasons.indexOfFirst { it.number == selectedSeasonNumber }.coerceAtLeast(0))
    LazyRow(state = seasonState, horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
        items(seasons, key = { it.number }) { season ->
            val selected = season.number == selectedSeasonNumber
            var focused by remember { mutableStateOf(false) }
            Surface(
                color = if (selected) AppChrome.Accent else AppChrome.SurfaceElevated,
                contentColor = if (selected) AppChrome.Canvas else Color.White,
                shape = AppChrome.ChipShape,
                border = if (focused) BorderStroke(2.dp, Color.White) else null,
                modifier = Modifier
                    .onFocusChanged { focused = it.hasFocus }
                    .clickable { onSelectSeason(season.number) },
            ) {
                Text(
                    text = season.title.ifBlank { "第 ${season.number} 季" },
                    color = if (selected) AppChrome.Canvas else Color.White,
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 11.dp),
                    maxLines = 1,
                )
            }
        }
    }
    val episodes = seasons.firstOrNull { it.number == selectedSeasonNumber }?.episodes.orEmpty()
    val initialEpisodeIndex = episodes.indexOfFirst { it.id == currentEpisodeId || it.current }
        .takeIf { it >= 0 && episodes[it].playable }
        ?: episodes.indexOfFirst { it.playable }.coerceAtLeast(0)
    val initialFocusRequester = remember(selectedSeasonNumber) { FocusRequester() }
    val episodeListState = rememberLazyListState(initialFirstVisibleItemIndex = initialEpisodeIndex)
    LaunchedEffect(episodes, initialEpisodeIndex) {
        if (episodes.getOrNull(initialEpisodeIndex)?.playable == true) {
            episodeListState.scrollToItem(initialEpisodeIndex)
            delay(32L)
            initialFocusRequester.tryRequestFocus()
        }
    }
    LazyColumn(
        state = episodeListState,
        verticalArrangement = Arrangement.spacedBy(8.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        itemsIndexed(episodes, key = { _, episode -> episode.id }) { index, episode ->
            TvLongFormPanelRow(
                title = "第 ${episode.episodeNumber} 集  ${episode.title}".trim(),
                supporting = when {
                    episode.status.isNotBlank() -> (if (episode.current) "当前集 · " else "") + episode.status
                    !episode.playable -> "暂不可播放"
                    episode.progressPercent > 0 -> "已观看 ${episode.progressPercent.coerceIn(0, 100)}%"
                    else -> ""
                },
                selected = episode.id == currentEpisodeId || episode.current,
                enabled = episode.playable,
                onClick = { onSelectEpisode(episode) },
                progressPercent = episode.progressPercent,
                modifier = if (index == initialEpisodeIndex && episode.playable) {
                    Modifier.focusRequester(initialFocusRequester)
                } else {
                    Modifier
                },
            )
        }
    }
}

@Composable
private fun TvLongFormPanelRow(
    title: String,
    supporting: String,
    selected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
    progressPercent: Int = 0,
    modifier: Modifier = Modifier,
) {
    var focused by remember { mutableStateOf(false) }
    Surface(
        color = if (focused) AppChrome.SurfaceElevated else Color.Transparent,
        contentColor = if (enabled) Color.White else AppChrome.TextMuted,
        shape = AppChrome.SurfaceShape,
        border = if (focused) BorderStroke(2.dp, AppChrome.Accent) else null,
        modifier = modifier
            .fillMaxWidth()
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .onPreviewKeyEvent { event ->
                event.nativeKeyEvent.action == AndroidKeyEvent.ACTION_DOWN &&
                    event.nativeKeyEvent.keyCode in setOf(
                        AndroidKeyEvent.KEYCODE_DPAD_LEFT,
                        AndroidKeyEvent.KEYCODE_DPAD_RIGHT,
                    )
            }
            .clickable(enabled = enabled, onClick = onClick),
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = title,
                    color = if (enabled) Color.White else AppChrome.TextMuted,
                    style = MaterialTheme.typography.bodyLarge,
                    modifier = Modifier.weight(1f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (selected) {
                    Icon(
                        imageVector = Icons.Filled.Check,
                        contentDescription = "当前选中",
                        tint = AppChrome.Accent,
                        modifier = Modifier.size(22.dp),
                    )
                }
            }
            if (supporting.isNotBlank()) {
                Text(
                    text = supporting,
                    color = AppChrome.TextMuted,
                    style = MaterialTheme.typography.labelMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (progressPercent > 0) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(3.dp)
                        .background(Color.White.copy(alpha = 0.18f), AppChrome.PillShape),
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth(progressPercent.coerceIn(0, 100) / 100f)
                            .fillMaxHeight()
                            .background(AppChrome.Accent, AppChrome.PillShape),
                    )
                }
            }
        }
    }
}

private data class TvChromeCenterFeedback(val icon: ImageVector, val text: String, val stepSeek: Boolean)
private data class TvChromePanelOption(
    val id: String?,
    val title: String,
    val supporting: String,
    val selected: Boolean,
)

private fun TvLongFormControlAction.icon(isPlaying: Boolean): ImageVector = when (this) {
    TvLongFormControlAction.Speed -> Icons.Filled.Speed
    TvLongFormControlAction.Bookmarks -> Icons.Filled.BookmarkBorder
    TvLongFormControlAction.Rewind -> Icons.Filled.FastRewind
    TvLongFormControlAction.PlayPause -> if (isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow
    TvLongFormControlAction.Forward -> Icons.Filled.FastForward
    TvLongFormControlAction.NextEpisode -> Icons.Filled.SkipNext
    TvLongFormControlAction.Subtitles -> Icons.Filled.Subtitles
    TvLongFormControlAction.Quality -> Icons.Filled.HighQuality
    TvLongFormControlAction.AudioTracks -> Icons.Filled.Audiotrack
    TvLongFormControlAction.Episodes -> Icons.AutoMirrored.Filled.List
}

private fun TvLongFormControlAction.displayLabel(isPlaying: Boolean): String = when (this) {
    TvLongFormControlAction.Speed -> "播放速度"
    TvLongFormControlAction.Bookmarks -> "播放定位"
    TvLongFormControlAction.Rewind -> "快退"
    TvLongFormControlAction.PlayPause -> if (isPlaying) "暂停" else "播放"
    TvLongFormControlAction.Forward -> "快进"
    TvLongFormControlAction.NextEpisode -> "下一集"
    TvLongFormControlAction.Subtitles -> "字幕"
    TvLongFormControlAction.Quality -> "清晰度"
    TvLongFormControlAction.AudioTracks -> "音轨"
    TvLongFormControlAction.Episodes -> "选集"
}

internal fun formatTvLongFormTime(positionMs: Long): String {
    val totalSeconds = (positionMs.coerceAtLeast(0L) / 1_000L)
    val hours = totalSeconds / 3_600L
    val minutes = (totalSeconds % 3_600L) / 60L
    val seconds = totalSeconds % 60L
    return if (hours > 0L) {
        "%d:%02d:%02d".format(hours, minutes, seconds)
    } else {
        "%02d:%02d".format(minutes, seconds)
    }
}
