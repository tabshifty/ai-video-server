package com.chee.videos.feature.tv

import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.model.TvSkipSegment
import kotlinx.coroutines.delay
import kotlin.math.abs

internal enum class TvSkipMode(val label: String) {
    Auto("自动"), Prompt("提示"), Off("关闭");

    fun next() = entries[(ordinal + 1) % entries.size]
}

internal data class TvSkipSettings(
    val intro: TvSkipMode = TvSkipMode.Auto,
    val recap: TvSkipMode = TvSkipMode.Auto,
    val credits: TvSkipMode = TvSkipMode.Auto,
    val keepFirst: Boolean = true,
)

internal enum class TvSkipAction { Seek, Prompt, Advance }

internal data class TvSkipPlan(
    val label: String,
    val startMs: Long,
    val endMs: Long,
    val action: TvSkipAction,
)

internal const val TvSkipUndoMillis = 5_000L
private const val DurationToleranceMs = 2_000L
private val labels = mapOf("intro" to "片头", "recap" to "上集回放", "credits" to "片尾")

internal fun canRunTvSkips(
    mode: TvLongFormInteractionMode,
    status: TvLongFormPlaybackStatus,
    playing: Boolean,
    rendered: Boolean,
    blocked: Boolean,
) = !blocked && playing && rendered && status == TvLongFormPlaybackStatus.Playing &&
    mode == TvLongFormInteractionMode.Hidden

/** 与一次分集播放同寿命。切换清晰度保留已保护的区间，切集或重播重新判断。 */
internal class TvSeriesSkips(
    private val episode: TvSeriesEpisode,
    resumeMs: Long,
    private val continuous: Boolean,
) {
    private val segments = episode.skipSegments.orEmpty().filterNotNull().sortedBy { it.startMs }.takeIf { items ->
        // 与服务端校验保持一致，不按列表顺序猜测冲突区间应跳过哪段。
        items.size <= labels.size && items.distinctBy { it.kind }.size == items.size &&
            items.all { it.kind in labels && it.startMs >= 0 && it.startMs < it.endMs &&
                (it.kind != "credits" || it.startMs > 0) } &&
            items.zipWithNext().all { (a, b) -> a.kind != "credits" && a.endMs <= b.startMs }
    }.orEmpty()
    private val manualOnly = mutableSetOf<TvSkipSegment>()

    init {
        if (resumeMs > 0) protect(resumeMs, resumeMs)
    }

    fun protect(fromMs: Long, targetMs: Long) {
        for (segment in segments) {
            // 定位命令异步执行。快进保护起点和落点，回退还要保护沿途准备重看的段落。
            if (targetMs in segment.startMs until segment.endMs ||
                (fromMs < targetMs && fromMs in segment.startMs until segment.endMs) ||
                (targetMs < fromMs && segment.startMs < fromMs && segment.endMs > targetMs)) {
                manualOnly.add(segment)
            }
        }
    }

    private fun mode(segment: TvSkipSegment, settings: TvSkipSettings): TvSkipMode {
        val setting = when (segment.kind) {
            "intro" -> settings.intro
            "recap" -> settings.recap
            "credits" -> settings.credits
            else -> TvSkipMode.Off
        }
        if (setting != TvSkipMode.Auto) return setting
        if (!segment.automatic || episode.duration <= 0 || segment in manualOnly ||
            (segment.kind == "intro" && settings.keepFirst && episode.number <= 1) ||
            (segment.kind == "recap" && !continuous)) return TvSkipMode.Prompt
        return TvSkipMode.Auto
    }

    fun at(
        positionMs: Long,
        durationMs: Long,
        settings: TvSkipSettings = TvSkipSettings(),
        canAdvance: Boolean = false,
    ): TvSkipPlan? {
        if (positionMs !in 0 until durationMs ||
            (episode.duration > 0 && abs(episode.duration * 1_000L - durationMs) > DurationToleranceMs)) return null
        val current = segments.firstOrNull { positionMs in it.startMs until it.endMs } ?: return null
        val preference = mode(current, settings)
        if (preference == TvSkipMode.Off || current.endMs - durationMs > DurationToleranceMs) return null
        val terminal = durationMs - current.endMs <= DurationToleranceMs
        if (terminal && current.kind != "credits") return null
        val action = when {
            preference == TvSkipMode.Prompt -> TvSkipAction.Prompt
            !terminal -> TvSkipAction.Seek
            canAdvance -> TvSkipAction.Advance
            else -> TvSkipAction.Prompt
        }
        var label = labels.getValue(current.kind)
        var end = if (terminal) durationMs else current.endMs
        // 仅合并首尾严格相接、可自动跳过的片头与回放。哪怕只有一帧的正片也保留。
        if (action == TvSkipAction.Seek && current.kind != "credits") {
            val adjacent = segments.firstOrNull { it.startMs == end && it.kind != current.kind && it.kind != "credits" }
            if (adjacent != null && durationMs - adjacent.endMs > DurationToleranceMs &&
                mode(adjacent, settings) == TvSkipMode.Auto) {
                end = adjacent.endMs
                label += "和" + labels.getValue(adjacent.kind)
            }
        }
        return TvSkipPlan(label, current.startMs, end, action)
    }
}

internal suspend fun countDownTvCredits(onTick: (Int) -> Unit) {
    for (seconds in 5 downTo 1) {
        onTick(seconds)
        delay(1_000)
    }
}
