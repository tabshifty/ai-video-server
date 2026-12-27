package com.chee.videos.feature.tv

// 退出前先交给首页持有的上报任务，随后到达的暂停与销毁回调不能覆盖本次位置。
internal class TvMoviePlayback(
    val quickPlay: Boolean,
    val returnedProgress: TvWatchProgress?,
    private val submit: (TvWatchProgress) -> Unit,
    private val onExit: (progress: TvWatchProgress, showDetail: Boolean) -> Unit,
) {
    private var lastReport: TvWatchProgress? = null
    private var closed = false

    fun report(snapshot: TvMedia3PlaybackSnapshot, durationSeconds: Int, ended: Boolean) {
        if (closed) return
        val progress = tvWatchProgressForReport(snapshot, durationSeconds, ended) ?: return
        if (lastReport == progress) return
        lastReport = progress
        submit(progress)
    }

    fun exit(original: TvWatchProgress, snapshot: TvMedia3PlaybackSnapshot, ended: Boolean) {
        if (closed) return
        report(snapshot, original.durationSeconds, ended)
        closed = true
        val progress = lastReport ?: original
        onExit(progress, ended || (quickPlay && progress.offerContinueAtEnd))
    }
}
