package com.chee.videos.feature.tv

import java.io.Serializable

// 电影与单集共用同一套入口判断。历史完成标记可能来自上一次观看，优先使用当前位置。
internal data class TvWatchProgress(
    val watchSeconds: Int,
    val durationSeconds: Int,
    val finished: Boolean = durationSeconds > 0 && watchSeconds >= durationSeconds,
) : Serializable {
    val percent get() = when {
        finished -> 100
        durationSeconds > 0 && watchSeconds > 0 -> (watchSeconds * 100L / durationSeconds).coerceIn(1, 99).toInt()
        else -> 0
    }
    val canResume get() = !finished && watchSeconds >= TvMinimumResumeWatchSeconds
    // 旧版按整秒上报自然结束前的最后一次采样，首页不推荐只剩最后一秒的记录。
    val showOnResumeShelf get() = canResume && durationSeconds - watchSeconds > 1
    val inCompletionWindow get() = tvPlaybackHistorySnapshot(
        positionMs = watchSeconds * 1_000L,
        durationMs = durationSeconds * 1_000L,
    ).completed
    val offerContinueAtEnd get() = canResume && inCompletionWindow
    val restartByDefault get() = finished || offerContinueAtEnd

    val primaryLabel get() = when {
        restartByDefault -> "从头播放"
        canResume -> "继续观看"
        else -> "播放"
    }

    val statusText: String? get() = when {
        finished -> "已看完"
        offerContinueAtEnd -> "上次看到片尾 · 还剩 " + remainingTime(durationSeconds - watchSeconds)
        canResume -> "上次看到 " + formatTvLongFormTime(watchSeconds * 1_000L)
        else -> null
    }

    fun initialPositionMs(fromBeginning: Boolean): Long =
        if (!fromBeginning && canResume) watchSeconds * 1_000L else 0L

    fun showTailNotice(quickPlay: Boolean, fromBeginning: Boolean) =
        quickPlay && !fromBeginning && offerContinueAtEnd

    private fun remainingTime(seconds: Int) = when {
        seconds < 60 -> "$seconds 秒"
        seconds % 60 == 0 -> "${seconds / 60} 分钟"
        else -> "${seconds / 60} 分 ${seconds % 60} 秒"
    }
}

internal fun tvWatchProgressForReport(
    snapshot: TvMedia3PlaybackSnapshot,
    durationSeconds: Int,
    ended: Boolean,
): TvWatchProgress? {
    val position = (snapshot.positionMs.coerceAtLeast(0L) / 1_000L).toInt()
    val duration = durationSeconds.takeIf { it > 0 } ?: (snapshot.durationMs.coerceAtLeast(0L) / 1_000L).toInt()
    // 自然结束事件可能早于最后一帧进度采样，不能把已播完的内容重新定位到最后一秒。
    val watch = if (ended && duration > 0) duration else position
    if (watch <= 0 || (!ended && watch < TvMinimumResumeWatchSeconds)) return null
    return TvWatchProgress(watch, if (ended) watch else duration)
}
