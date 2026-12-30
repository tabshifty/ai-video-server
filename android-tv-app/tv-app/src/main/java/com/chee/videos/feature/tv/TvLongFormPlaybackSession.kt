package com.chee.videos.feature.tv

import android.view.KeyEvent as AndroidKeyEvent

internal const val TvLongFormControlsAutoHideMillis: Long = 4_000L
internal const val TvLongFormStartupFeedbackDelayMillis: Long = 300L
internal const val TvLongFormBufferingFeedbackDelayMillis: Long = 500L
internal const val TvLongFormLoadingTimeoutMillis: Long = 15_000L

internal data class TvTimedText(val atMs: Long, val text: String)

// 只保留本次播放已显示的文字。面板打开时再取快照，避免每句新字幕改变遥控焦点。
internal class TvDialogueHistory {
    private val lines = ArrayDeque<TvTimedText>()

    fun record(positionMs: Long, text: String) {
        val value = text.trim()
        if (positionMs < 0L || value.isEmpty()) return
        val last = lines.lastOrNull()
        if (last != null && last.text == value && kotlin.math.abs(last.atMs - positionMs) < 1000L) return
        lines.addLast(TvTimedText(positionMs, value))
        if (lines.size > 30) lines.removeFirst()
    }

    fun latest(): List<TvTimedText> = lines.reversed()
}

internal val tvPlaybackSpeeds = listOf(.5f, .75f, 1f, 1.25f, 1.5f, 1.75f, 2f)

internal fun tvPreviewSeekStepMs(seconds: Int, repeats: Int): Long =
    seconds.coerceAtLeast(1) * 1_000L * if (repeats >= 5) 3 else 1

internal data class TvStepSeek(val anchorMs: Long, val targetMs: Long)

internal fun nextTvStepSeek(pending: TvStepSeek?, positionMs: Long, durationMs: Long, deltaMs: Long): TvStepSeek {
    val anchor = pending?.anchorMs ?: positionMs.coerceAtLeast(0)
    val end = durationMs.takeIf { it > 0 } ?: Long.MAX_VALUE
    return TvStepSeek(anchor, ((pending?.targetMs ?: anchor) + deltaMs).coerceIn(0L, end))
}

internal enum class TvConfirmAction { FinishStep, CommitTimeline, Toggle, Skip, Consume, Pass }

// 进度条提交后焦点会移动，原按键的重复事件和抬起不能落到新按钮上。
internal class TvPlaybackConfirmKey {
    private var captured: Int? = null

    fun resolve(
        key: Int, action: Int, repeats: Int, mode: TvLongFormInteractionMode,
        pending: Boolean, stepFeedback: Boolean = false, skipSelected: Boolean = false,
    ): TvConfirmAction {
        if (key != AndroidKeyEvent.KEYCODE_DPAD_CENTER && key != AndroidKeyEvent.KEYCODE_ENTER &&
            key != AndroidKeyEvent.KEYCODE_NUMPAD_ENTER) return TvConfirmAction.Pass
        if (captured == key && (action == AndroidKeyEvent.ACTION_UP || repeats > 0)) {
            if (action == AndroidKeyEvent.ACTION_UP) captured = null
            return TvConfirmAction.Consume
        }
        if (action != AndroidKeyEvent.ACTION_DOWN) return TvConfirmAction.Pass
        val result = when {
            mode == TvLongFormInteractionMode.PrecisionSeek -> TvConfirmAction.CommitTimeline
            pending && mode == TvLongFormInteractionMode.Controls -> TvConfirmAction.FinishStep
            mode == TvLongFormInteractionMode.Hidden -> when {
                pending || stepFeedback -> TvConfirmAction.FinishStep
                skipSelected -> TvConfirmAction.Skip
                else -> TvConfirmAction.Toggle
            }
            else -> TvConfirmAction.Pass
        }
        captured = key.takeUnless { result == TvConfirmAction.Pass }
        return result
    }
}

internal fun tvRemainingPlaybackMs(duration: Long, position: Long, speed: Float): Long =
    ((duration.coerceAtLeast(0L) - position.coerceAtLeast(0L)).coerceAtLeast(0L) /
        (speed.takeIf { it in tvPlaybackSpeeds } ?: 1f).toDouble()).toLong()

internal fun tvPlaybackMarks(seconds: Collection<String>, durationMs: Long): List<Long> =
    seconds.mapNotNull { it.toLongOrNull() }
        .filter { it in 0..(Long.MAX_VALUE / 1000) }
        .map { it * 1000 }
        .filter { durationMs <= 0 || it < durationMs }
        .distinct().sorted()

internal data class TvLongFormPlaybackCapabilities(
    val subtitleTrackCount: Int = 0,
    val audioTrackCount: Int = 0,
    val hasEpisodePicker: Boolean = false,
    val hasNextEpisode: Boolean = false,
    val hasQualities: Boolean = false,
    val hasOriginal: Boolean = false,
)

internal enum class TvLongFormControlAction {
    Rewind,
    PlayPause,
    Forward,
    Bookmarks,
    Speed,
    NextEpisode,
    Subtitles,
    AudioTracks,
    Quality,
    Episodes,
}

internal enum class TvLongFormMediaPlaybackCommand {
    Play,
    Pause,
    Toggle,
}

internal fun resolveTvLongFormMediaPlaybackCommand(keyCode: Int): TvLongFormMediaPlaybackCommand? =
    when (keyCode) {
        AndroidKeyEvent.KEYCODE_MEDIA_PLAY -> TvLongFormMediaPlaybackCommand.Play
        AndroidKeyEvent.KEYCODE_MEDIA_PAUSE -> TvLongFormMediaPlaybackCommand.Pause
        AndroidKeyEvent.KEYCODE_MEDIA_PLAY_PAUSE -> TvLongFormMediaPlaybackCommand.Toggle
        else -> null
    }

internal fun buildTvLongFormVisibleActions(
    capabilities: TvLongFormPlaybackCapabilities,
): List<TvLongFormControlAction> = buildList {
    add(TvLongFormControlAction.PlayPause)
    add(TvLongFormControlAction.Rewind)
    add(TvLongFormControlAction.Forward)
    add(TvLongFormControlAction.Bookmarks)
    if (capabilities.hasNextEpisode) add(TvLongFormControlAction.NextEpisode)
    if (capabilities.hasEpisodePicker) add(TvLongFormControlAction.Episodes)
    if (capabilities.subtitleTrackCount > 0 || capabilities.hasOriginal) add(TvLongFormControlAction.Subtitles)
    if (capabilities.audioTrackCount > 1 || capabilities.hasOriginal ||
        (capabilities.hasQualities && capabilities.audioTrackCount > 0)) add(TvLongFormControlAction.AudioTracks)
    if (capabilities.hasQualities) add(TvLongFormControlAction.Quality)
    add(TvLongFormControlAction.Speed)
}

internal enum class TvLongFormInteractionMode {
    Hidden,
    Controls,
    PrecisionSeek,
    SubtitlePanel,
    AudioPanel,
    QualityPanel,
    EpisodePanel,
    SpeedPanel,
    BookmarkPanel,
    Completed,
    Error,
}

internal enum class TvLongFormBackAction {
    ClosePanel,
    CancelPrecisionSeek,
    HideControls,
    ExitPlayback,
}

internal fun resolveTvLongFormBackAction(
    mode: TvLongFormInteractionMode,
): TvLongFormBackAction = when (mode) {
    TvLongFormInteractionMode.SubtitlePanel,
    TvLongFormInteractionMode.AudioPanel,
    TvLongFormInteractionMode.QualityPanel,
    TvLongFormInteractionMode.EpisodePanel,
    TvLongFormInteractionMode.SpeedPanel,
    TvLongFormInteractionMode.BookmarkPanel,
    -> TvLongFormBackAction.ClosePanel

    TvLongFormInteractionMode.PrecisionSeek -> TvLongFormBackAction.CancelPrecisionSeek
    TvLongFormInteractionMode.Controls -> TvLongFormBackAction.HideControls
    TvLongFormInteractionMode.Hidden,
    TvLongFormInteractionMode.Completed,
    TvLongFormInteractionMode.Error,
    -> TvLongFormBackAction.ExitPlayback
}

// 首次按下收起当前层后，长按重复和抬起仍属于同一次返回，不能再穿透到下一层。
internal class TvPlaybackBackKey {
    private var captured: Int? = null

    fun handle(
        key: Int, action: Int, repeats: Int, mode: TvLongFormInteractionMode, onBack: () -> Unit,
    ): Boolean {
        if (key != AndroidKeyEvent.KEYCODE_BACK && key != AndroidKeyEvent.KEYCODE_ESCAPE) return false
        if (action == AndroidKeyEvent.ACTION_DOWN && repeats == 0) {
            captured = key.takeUnless { resolveTvLongFormBackAction(mode) == TvLongFormBackAction.ExitPlayback }
            if (captured != null) onBack()
        }
        if (captured != key) return false
        if (action == AndroidKeyEvent.ACTION_UP) captured = null
        return true
    }
}

internal fun shouldAutoHideTvLongFormControls(
    isPlaying: Boolean,
    mode: TvLongFormInteractionMode,
    idleMs: Long,
): Boolean =
    isPlaying &&
        mode == TvLongFormInteractionMode.Controls &&
        idleMs >= TvLongFormControlsAutoHideMillis

internal enum class TvLongFormPlaybackStatus {
    Idle,
    Preparing,
    Playing,
    Paused,
    Buffering,
    Ended,
    Error,
}

internal fun shouldKeepTvLongFormScreenOn(
    playIntent: Boolean,
    status: TvLongFormPlaybackStatus,
): Boolean = playIntent && status in setOf(
    TvLongFormPlaybackStatus.Preparing,
    TvLongFormPlaybackStatus.Playing,
    TvLongFormPlaybackStatus.Buffering,
)

internal enum class TvLongFormLoadingFeedback {
    Hidden,
    Startup,
    Buffering,
    TimedOut,
}

internal fun resolveTvLongFormLoadingFeedback(
    hasRenderedFirstFrame: Boolean,
    waitingMs: Long,
): TvLongFormLoadingFeedback {
    val safeWaitingMs = waitingMs.coerceAtLeast(0L)
    if (safeWaitingMs >= TvLongFormLoadingTimeoutMillis) {
        return TvLongFormLoadingFeedback.TimedOut
    }
    val threshold = if (hasRenderedFirstFrame) {
        TvLongFormBufferingFeedbackDelayMillis
    } else {
        TvLongFormStartupFeedbackDelayMillis
    }
    if (safeWaitingMs < threshold) {
        return TvLongFormLoadingFeedback.Hidden
    }
    return if (hasRenderedFirstFrame) {
        TvLongFormLoadingFeedback.Buffering
    } else {
        TvLongFormLoadingFeedback.Startup
    }
}

internal fun tvLongFormAutomaticRetryDelayMs(attempt: Int): Long? = when (attempt) {
    1 -> 1_000L
    2 -> 3_000L
    else -> null
}

internal sealed interface TvLongFormErrorAction {
    data class ScheduleRetry(
        val attempt: Int,
        val delayMs: Long,
    ) : TvLongFormErrorAction

    data object ShowFinalError : TvLongFormErrorAction
}

internal fun resolveTvLongFormErrorAction(
    retryable: Boolean,
    completedAutomaticRetries: Int,
): TvLongFormErrorAction {
    if (!retryable) {
        return TvLongFormErrorAction.ShowFinalError
    }
    val nextAttempt = completedAutomaticRetries.coerceAtLeast(0) + 1
    val delayMs = tvLongFormAutomaticRetryDelayMs(nextAttempt)
        ?: return TvLongFormErrorAction.ShowFinalError
    return TvLongFormErrorAction.ScheduleRetry(nextAttempt, delayMs)
}

internal enum class TvLongFormFocusMove {
    Left,
    Right,
}

internal fun resolveTvLongFormHorizontalFocus(
    current: TvLongFormControlAction,
    move: TvLongFormFocusMove,
    actions: List<TvLongFormControlAction>,
): TvLongFormControlAction {
    if (actions.isEmpty()) {
        return TvLongFormControlAction.PlayPause
    }
    val index = actions.indexOf(current)
    if (index < 0) {
        return TvLongFormControlAction.PlayPause.takeIf(actions::contains) ?: actions.first()
    }
    val nextIndex = when (move) {
        TvLongFormFocusMove.Left -> (index - 1).coerceAtLeast(0)
        TvLongFormFocusMove.Right -> (index + 1).coerceAtMost(actions.lastIndex)
    }
    return actions[nextIndex]
}
