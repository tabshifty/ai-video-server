package com.chee.videos.feature.tv

import kotlinx.coroutines.delay

internal data class TvShortTarget(val videoId: String, val sourceUrl: String)

/** 页面主线程持有当前源和至多一个候选源。预读不改变播放位置，也不产生播放记录。 */
internal class TvShortSourceQueue<S : Any>(
    private val entry: TvShortPlaybackEntry,
    private val create: (String, TvShortPlaybackAttempt, Boolean) -> S,
    private val release: (S) -> Unit,
) {
    private data class Item<S>(val target: TvShortTarget, val attempt: TvShortPlaybackAttempt, val source: S)

    private var sequence = 0L
    private var current: Item<S>? = null
    private var next: Item<S>? = null

    private fun item(target: TvShortTarget, retries: Int, preload: Boolean): Item<S> {
        val attempt = createTvShortPlaybackAttempt(
            entry, ++sequence, target.videoId, target.sourceUrl, retries,
        )
        return Item(target, attempt, create(target.sourceUrl, attempt, preload))
    }

    fun isCurrent(attempt: TvShortPlaybackAttempt): Boolean = current?.attempt === attempt

    fun preload(target: TvShortTarget) {
        if (next?.target == target) return
        discardPreload()
        if (target != current?.target) next = item(target, retries = 0, preload = true)
    }

    fun discardPreload(failed: S? = null) {
        val pending = next ?: return
        if (failed != null && pending.source !== failed) return
        next = null
        release(pending.source)
    }

    fun switchTo(
        target: TvShortTarget,
        retries: Int = 0,
        attach: (S, TvShortPlaybackAttempt, Boolean) -> Unit,
    ) {
        val hit = next?.takeIf { retries == 0 && it.target == target }
        if (hit == null) discardPreload() else next = null
        val previous = current
        val selected = hit ?: item(target, retries, preload = false)
        current = selected
        attach(selected.source, selected.attempt, hit != null)
        // Media3 接管预读源后还会使用其中的样本队列，等下一次换源或退出再释放它。
        previous?.let { release(it.source) }
    }

    fun clear() {
        discardPreload()
        current?.let { release(it.source) }
        current = null
    }
}

internal suspend fun delayTvShortLoading(show: () -> Unit) {
    delay(180L)
    show()
}
