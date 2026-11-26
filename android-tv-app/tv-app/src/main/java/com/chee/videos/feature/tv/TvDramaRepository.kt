package com.chee.videos.feature.tv

import android.content.Context
import com.chee.videos.core.model.AppException
import com.chee.videos.core.model.TvDramaProgress
import com.chee.videos.core.repository.VideoRepository
import com.chee.videos.core.model.tvDramaAccountKey
import com.google.gson.Gson
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

interface TvDramaStore {
    suspend fun accountKey(): String?
    suspend fun catalog(page: Int): Result<com.chee.videos.core.model.TvDramaCatalog>
    suspend fun detail(id: String): Result<com.chee.videos.core.model.TvDramaDetail>
    fun save(account: String, dramaId: String, progress: TvDramaProgress)
}

/** 进程级重传器；键同时隔离服务器、账号和短剧，退出页面后仍能补传。 */
@Singleton
class TvDramaRepository @Inject constructor(
    @ApplicationContext context: Context,
    private val videos: VideoRepository,
    private val gson: Gson,
) : TvDramaStore {
    private val pending = context.getSharedPreferences("tv_drama_progress", Context.MODE_PRIVATE)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val mutex = Mutex()

    init {
        scope.launch {
            while (isActive) {
                try {
                    flush()
                } catch (error: Exception) {
                    if (error is CancellationException) throw error
                    // 本地存储暂不可用时保留队列，下一轮重新读取。
                }
                delay(10_000)
            }
        }
    }

    override suspend fun accountKey(): String? {
        val base = videos.readActiveBaseUrl() ?: return null
        val token = videos.readAccessToken() ?: return null
        return tvDramaAccountKey(base, token)
    }

    override suspend fun catalog(page: Int) = videos.fetchDramas(page)
    override suspend fun detail(id: String): Result<com.chee.videos.core.model.TvDramaDetail> {
        flush()
        return videos.fetchDrama(id)
    }

    override fun save(account: String, dramaId: String, progress: TvDramaProgress) {
        synchronized(pending) { pending.edit().putString(account + dramaId, gson.toJson(progress)).apply() }
        scope.launch { flush() }
    }

    private suspend fun flush() = mutex.withLock {
        val account = accountKey() ?: return@withLock
        for ((key, value) in pending.all) {
            if (!key.startsWith(account) || value !is String) continue
            if (accountKey() != account) return@withLock
            val progress = runCatching { gson.fromJson(value, TvDramaProgress::class.java) }.getOrNull() ?: continue
            val result = videos.saveDramaProgress(key.removePrefix(account), progress, account)
            // 已删除的集无法再保存；其它故障保留，避免断网丢失记录。
            if (result.isSuccess || (result.exceptionOrNull() as? AppException)?.code == 404) {
                synchronized(pending) {
                    if (pending.getString(key, null) == value) pending.edit().remove(key).apply()
                }
            }
        }
    }
}
