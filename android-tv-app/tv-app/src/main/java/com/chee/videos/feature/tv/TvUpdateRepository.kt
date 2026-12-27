package com.chee.videos.feature.tv

import android.content.Context
import android.os.Build
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.TvAppReleases
import com.chee.videos.core.util.UrlBuilder
import com.chee.videos.tv.BuildConfig
import dagger.hilt.android.qualifiers.ApplicationContext
import java.io.File
import javax.inject.Inject
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import okhttp3.ResponseBody
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.Header
import retrofit2.http.Streaming
import retrofit2.http.Url

internal interface TvUpdateApi {
    @GET
    suspend fun releases(@Url url: String, @Header("Authorization") bearer: String): ApiEnvelope<TvAppReleases>

    @Streaming
    @GET
    suspend fun apk(@Url url: String, @Header("Authorization") bearer: String): ResponseBody
}

internal interface TvUpdateSource {
    suspend fun check(baseUrl: String, token: String): TvUpdateResult
    suspend fun download(
        baseUrl: String, token: String, update: TvUpdateResult.Available, progress: suspend (Int) -> Unit,
    ): File
}

internal class TvUpdateRepository(
    private val api: TvUpdateApi,
    private val supportedAbis: List<String>,
    private val cacheDirectory: () -> File,
    private val verify: (File, TvUpdateResult.Available) -> Unit,
) : TvUpdateSource {
    @Inject constructor(retrofit: Retrofit, @ApplicationContext context: Context) : this(
        retrofit.create(TvUpdateApi::class.java),
        Build.SUPPORTED_ABIS.toList(),
        { File(context.cacheDir, "tv-updates") },
        { file, update -> verifyTvUpdate(context.packageManager, file, update) },
    )

    override suspend fun check(baseUrl: String, token: String): TvUpdateResult {
        val response = api.releases("${UrlBuilder.tvAppReleases(baseUrl)}?client_type=android_tv", "Bearer $token")
        require(response.code == 0)
        return selectTvUpdate(requireNotNull(response.data?.items), BuildConfig.VERSION_CODE, supportedAbis)
    }

    override suspend fun download(
        baseUrl: String, token: String, update: TvUpdateResult.Available, progress: suspend (Int) -> Unit,
    ): File = withContext(Dispatchers.IO) {
        // 提示可能停留很久，下载前再次确认该版本和产物仍在家庭发布窗口。
        val latest = check(baseUrl, token)
        require(latest is TvUpdateResult.Available && latest.release.id == update.release.id && latest.apk == update.apk)
        ensureActive()
        val directory = cacheDirectory()
        require(directory.isDirectory || directory.mkdirs())
        directory.listFiles()?.filter { it.extension == "apk" }?.forEach { it.delete() }
        val file = File.createTempFile("update-", ".apk", directory)
        try {
            val url = "${UrlBuilder.tvAppReleases(baseUrl)}/${update.release.id}/download/${update.apk.abi}"
            api.apk(url, "Bearer $token").use { body ->
                writeTvUpdate(body, file, update.apk.fileSize) { percent ->
                    withContext(Dispatchers.Main.immediate) { progress(percent) }
                }
            }
            verify(file, update)
            ensureActive()
            file
        } catch (e: Exception) {
            file.delete()
            throw e
        }
    }
}

internal const val TvApkMimeType = "application/vnd.android.package-archive"

internal suspend fun writeTvUpdate(
    body: ResponseBody, file: File, expected: Long, progress: suspend (Int) -> Unit,
) {
    // 服务端业务错误也会使用 HTTP 200，不能把错误 JSON 当作安装包。
    require(body.contentType()?.let { "${it.type}/${it.subtype}" } == TvApkMimeType)
    require(expected > 0 && (body.contentLength() < 0 || body.contentLength() == expected))
    val input = body.byteStream()
    file.outputStream().buffered().use { output ->
        val buffer = ByteArray(64 * 1024)
        var total = 0L
        var lastPercent = 0
        while (true) {
            currentCoroutineContext().ensureActive()
            val count = input.read(buffer)
            if (count < 0) break
            total += count
            require(total <= expected)
            output.write(buffer, 0, count)
            val percent = (total * 100 / expected).toInt()
            if (percent > lastPercent) {
                lastPercent = percent
                progress(percent)
            }
        }
        require(total == expected)
    }
}
