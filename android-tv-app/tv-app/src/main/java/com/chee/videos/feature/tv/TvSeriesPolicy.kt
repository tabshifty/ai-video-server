package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeries
import com.chee.videos.core.model.TvSeriesEpisode

// 旧版会把片尾也标为已看完。只要还有可看的位置，仍允许明确续看本集。
internal val TvSeriesEpisode.watchProgress: TvWatchProgress
    get() = TvWatchProgress(
        watchSeconds = seconds,
        durationSeconds = duration,
        finished = (duration > 0 && seconds >= duration) ||
            (completed && (seconds <= 0 || duration <= 0 || duration - seconds == 1)),
    )

internal val TvSeriesEpisode.watchLabel: String
    get() {
        val progress = watchProgress
        return when {
            !playable -> "缺集"
            progress.finished -> "已看完"
            progress.offerContinueAtEnd -> "看到片尾"
            progress.canResume -> "已看 ${formatTvLongFormTime(seconds * 1000L)}"
            else -> "未观看"
        }
    }

internal fun TvSeries.preferred(selected: String? = null, season: Int? = null): TvSeriesEpisode? {
    val current = episodes.find { it.id == selected }
        ?: episodes.filter { it.watchedOrder > 0 }.maxByOrNull { it.watchedOrder }
    return current?.takeIf { it.playable && (season == null || it.season == season) }
        ?: episodes.find { it.playable && it.season == (season ?: current?.season) }
        ?: episodes.find { it.playable }
}

internal fun TvSeries.next(current: TvSeriesEpisode): TvSeriesEpisode? =
    episodes.firstOrNull { ep ->
        ep.playable && !ep.videoId.isNullOrBlank() && if (current.seasonEnd) {
            ep.season == current.season + 1 && ep.number == 1
        } else {
            ep.season == current.season && ep.number == current.number + 1
        }
    }

internal fun TvSeries.playbackEpisode(video: String, expected: TvSeriesEpisode?): TvSeriesEpisode? =
    episodes.singleOrNull { it.playable && it.videoId == video && video.isNotBlank() }?.takeIf {
        expected == null || (expected.id == it.id && expected.season == it.season && expected.number == it.number)
    }

// 换绑可复用视频 ID。跨季、旧服务端或前一集已修订时，只允许手动跳回放。
internal fun TvSeries.continuesFrom(previous: TvSeriesEpisode?, current: TvSeriesEpisode): Boolean {
    if (previous == null || previous.revision <= 0 || current.revision <= 0 || previous.season != current.season) return false
    val source = episodes.firstOrNull {
        it.playable && it.id == previous.id && it.videoId == previous.videoId &&
            it.season == previous.season && it.number == previous.number && it.revision == previous.revision
    } ?: return false
    return next(source) == current
}

internal fun TvSeries.ending(current: TvSeriesEpisode): String {
    val season = if (current.seasonEnd) current.season + 1 else current.season
    val number = if (current.seasonEnd) 1 else current.number + 1
    return when {
        next(current) != null -> "本集播放结束"
        episodes.any { it.season == season && it.number >= number } -> "第 $season 季第 $number 集暂不可播"
        completed && episodes.none { it.season > current.season } -> "全剧播放结束"
        current.seasonEnd -> "本季播放结束"
        else -> "已追到最新一集"
    }
}

internal fun tvSeriesCountdown(remainingMs: Long): Int? =
    remainingMs.takeIf { it in 1..10_000 }?.let { ((it + 999L) / 1000L).toInt() }

// 每次最多移动两行，小视口留出上下文。零位移时由原有的选季、选集导航接手。
internal fun tvEpisodeDescriptionDelta(
    down: Boolean, offset: Int, end: Int, viewport: Int, lineHeight: Float,
): Float {
    if (end !in 1 until Int.MAX_VALUE || viewport <= 0) return 0f
    val step = minOf(lineHeight * 2, viewport * .8f)
    return if (down) minOf(step, (end - offset).toFloat()) else -minOf(step, offset.toFloat())
}

internal fun allowSeriesAdvance(mode: TvLongFormInteractionMode, paused: Boolean) =
    !paused && (mode == TvLongFormInteractionMode.Hidden || mode == TvLongFormInteractionMode.Controls)

/** 以正片时间为准。面板打开后消耗的正片时间不能缩短观众取消连播的窗口。 */
internal class SeriesEndTimer {
    var remainingMs: Long = 0L
        private set
    private var last: Long? = null

    fun update(mediaLeft: Long, running: Boolean): Int? {
        val left = mediaLeft.coerceAtLeast(0L)
        val delta = (last ?: left) - left
        val entered = last == null || (last ?: 0) > 10_000
        remainingMs = when {
            left > 10_000 -> 0L
            entered -> if (running) left else 10_000L
            delta !in 0..1500 -> left
            !running -> remainingMs
            else -> (remainingMs - delta).coerceAtLeast(0L)
        }
        last = left
        return tvSeriesCountdown(remainingMs)
    }
}

// 手工补集可以没有前后两集之间的空位。仅在界面补齐中间缺号，长缺口合并提示。
internal fun TvSeries.withEpisodeGaps(): TvSeries = copy(episodes = buildList {
    var previous: TvSeriesEpisode? = null
    for (ep in episodes) {
        val before = previous
        if (before != null && before.season == ep.season && ep.number > before.number + 1) {
            val first = before.number + 1
            val last = ep.number - 1
            add(TvSeriesEpisode(id = "gap-${ep.season}-$first", season = ep.season, number = first,
                title = if (first == last) "" else "至第 $last 集"))
        }
        add(ep)
        previous = ep
    }
})
