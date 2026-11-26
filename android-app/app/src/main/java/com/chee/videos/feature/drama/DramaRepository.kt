package com.chee.videos.feature.drama

import android.content.Context
import com.chee.videos.core.model.AppException
import com.chee.videos.core.model.DramaProgress
import com.chee.videos.core.repository.VideoRepository
import com.chee.videos.core.model.dramaAccountKey
import com.google.gson.Gson
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

interface DramaStore {
    suspend fun accountKey(): String?
    suspend fun catalog(page: Int): Result<com.chee.videos.core.model.DramaCatalog>
    suspend fun detail(id: String): Result<com.chee.videos.core.model.DramaDetail>
    fun save(account: String, dramaId: String, progress: DramaProgress)
}

/** 进程级重传器；键同时隔离服务器、账号和短剧，退出页面后仍能补传。 */
@Singleton
class DramaRepository @Inject constructor(
    @ApplicationContext context: Context,
    private val videos: VideoRepository,
    private val gson: Gson,
    retrofit: retrofit2.Retrofit,
) : DramaStore {
    private val api = retrofit.create(com.chee.videos.core.network.DramaApi::class.java)
    private val pending = context.getSharedPreferences("phone_drama_progress", Context.MODE_PRIVATE)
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
        return dramaAccountKey(base, token)
    }

    override suspend fun catalog(page: Int) = videos.callWithAuth { base, bearer -> api.catalog("${com.chee.videos.core.util.UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas", bearer, page, 24) }
    override suspend fun detail(id: String): Result<com.chee.videos.core.model.DramaDetail> {
        flush()
        return videos.callWithAuth { base, bearer -> api.detail("${com.chee.videos.core.util.UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas/$id", bearer) }
    }

    override fun save(account: String, dramaId: String, progress: DramaProgress) {
        synchronized(pending) { pending.edit().putString(account + dramaId, gson.toJson(progress)).apply() }
        scope.launch { flush() }
    }

    private suspend fun flush() = mutex.withLock {
        val account = accountKey() ?: return@withLock
        for ((key, value) in pending.all) {
            if (!key.startsWith(account) || value !is String) continue
            if (accountKey() != account) return@withLock
            val progress = runCatching { gson.fromJson(value, DramaProgress::class.java) }.getOrNull() ?: continue
            val result = videos.callWithAuth { base, bearer ->
                check(dramaAccountKey(base, bearer) == account) { "账号已切换，保留原账号记录" }
                api.progress("${com.chee.videos.core.util.UrlBuilder.normalizeBaseUrl(base)}/api/v1/dramas/${key.removePrefix(account)}/progress", bearer, progress)
            }
            // 已删除的集无法再保存；其它故障保留，避免断网丢失记录。
            if (result.isSuccess || (result.exceptionOrNull() as? AppException)?.code == 404 ||
                (result.exceptionOrNull() as? retrofit2.HttpException)?.code() == 404) {
                synchronized(pending) {
                    if (pending.getString(key, null) == value) pending.edit().remove(key).apply()
                }
            }
        }
    }
}
