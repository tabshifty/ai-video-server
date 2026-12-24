package com.chee.videos.feature.tv

import androidx.lifecycle.ViewModel
import com.chee.videos.core.model.TvSeriesEpisode
import com.chee.videos.core.model.TvSeriesReport
import com.chee.videos.core.repository.VideoRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger
import javax.inject.Inject
import javax.inject.Singleton

@HiltViewModel
class TvSeriesViewModel @Inject constructor(val store: TvSeriesStore) : ViewModel()

/** 退出播放页仍能补报，打开详情或片库前等候同账号的在途记录。 */
@Singleton
class TvSeriesStore @Inject constructor(private val videos: VideoRepository) {
    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private val flushLock = Mutex()
    private data class Pending(val account: String, val id: String, val report: TvSeriesReport)
    private val pending = ConcurrentHashMap<String, Pending>()

    suspend fun catalog(account: String) = runCatching {
        flush(account)
        videos.seriesCatalog(account).getOrThrow().items
    }

    suspend fun detail(account: String, id: String) = runCatching {
        flush(account)
        videos.seriesDetail(account, id).getOrThrow().withEpisodeGaps()
    }

    suspend fun favorite(account: String, id: String, value: Boolean) = videos.seriesFavorite(account, id, value)

    internal suspend fun open(account: String, id: String, ep: TvSeriesEpisode): Result<TvSeriesSession> =
        videos.seriesStart(account, id, ep).map { session ->
            TvSeriesSession(session) { report ->
                pending[session] = Pending(account, id, report)
                scope.launch {
                    flush(account)
                    if (pending[session]?.report == report) {
                        delay(5_000)
                        flush(account)
                    }
                }
            }
        }

    private suspend fun flush(account: String) = flushLock.withLock {
        pending.forEach { (session, entry) ->
            if (entry.account == account && videos.seriesProgress(account, entry.id, entry.report).isSuccess) {
                pending.remove(session, entry)
            }
        }
    }
}

internal class TvSeriesSession(private val session: String, private val submit: (TvSeriesReport) -> Unit) {
    private val sequence = AtomicInteger()
    private var closed = false
    private var latest: TvMedia3PlaybackSnapshot? = null

    fun capture(snapshot: TvMedia3PlaybackSnapshot) {
        if (!closed) latest = snapshot
    }

    fun beforeSwitch() {
        latest?.let { report(it) }
        closed = true
    }

    fun current(ep: TvSeriesEpisode): TvSeriesEpisode {
        val snapshot = latest ?: return ep
        return ep.copy(
            seconds = (snapshot.positionMs / 1000L).toInt(),
            duration = (snapshot.durationMs / 1000L).toInt().takeIf { it > 0 } ?: ep.duration,
            completed = closed,
        )
    }

    fun report(snapshot: TvMedia3PlaybackSnapshot, ended: Boolean = false) {
        if (closed) return
        latest = snapshot
        val progress = tvPlaybackHistorySnapshot(snapshot.positionMs, snapshot.durationMs)
        if (ended) closed = true
        val completed = ended || progress.completed
        if (completed || progress.watchSeconds >= TvMinimumResumeWatchSeconds) {
            submit(TvSeriesReport(session, sequence.incrementAndGet(), progress.watchSeconds,
                (snapshot.durationMs.coerceAtLeast(0L) / 1000).toInt(), completed))
        }
    }
}
