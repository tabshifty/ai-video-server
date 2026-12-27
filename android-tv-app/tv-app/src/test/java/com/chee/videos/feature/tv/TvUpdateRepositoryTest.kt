package com.chee.videos.feature.tv

import com.chee.videos.core.testing.MainDispatcherRule
import com.chee.videos.core.util.UrlBuilder
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.asResponseBody
import okio.Buffer
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import retrofit2.Retrofit
import retrofit2.converter.gson.GsonConverterFactory

class TvUpdateRepositoryTest {
    @get:Rule val main = MainDispatcherRule()
    @get:Rule val cache = TemporaryFolder()

    private val base = "https://server.example/home/"
    private val list = "/home/api/v1/tv-app/releases?client_type=android_tv"
    private val download = "/home/api/v1/tv-app/releases/8/download/armeabi-v7a"
    private val requests = CopyOnWriteArrayList<Pair<String, String?>>()
    private val bytes = ByteArray(180_005) { it.toByte() }
    private val release = """{"id":8,"client_type":"android_tv","package_name":"com.chee.videos.tv",
        "version_code":99999,"version_name":"0.9.99","abi_items":[{"abi":"armeabi-v7a","file_size":${bytes.size}}]}"""
    @Volatile private var listing = """{"code":0,"data":{"items":[$release]}}"""
    @Volatile private var body = bytes
    @Volatile private var mime = TvApkMimeType
    private var verified = false
    private var rejectFile = false

    private val client = OkHttpClient.Builder().addInterceptor { chain ->
        val request = chain.request()
        val path = request.url.toString().removePrefix("https://server.example")
        requests += path to request.header("Authorization")
        val content = if (path == list) listing.toByteArray() else body
        val type = if (path == list) "application/json" else mime
        Response.Builder().request(request).protocol(Protocol.HTTP_1_1).code(200).message("OK")
            .body(Buffer().write(content).asResponseBody(type.toMediaType())).build()
    }.build()

    private fun repository() = TvUpdateRepository(
        Retrofit.Builder().client(client).baseUrl(base).addConverterFactory(GsonConverterFactory.create()).build()
            .create(TvUpdateApi::class.java),
        listOf("armeabi-v7a"), { cache.root },
    ) { file, update ->
        assertEquals("armeabi-v7a", update.apk.abi)
        assertArrayEquals(bytes, file.readBytes())
        require(!rejectFile)
        verified = true
    }

    @Test
    fun authenticatedListAndStreamUseOnlyTheActiveServerAndSelectedAbi() = runBlocking {
        val repo = repository()
        val update = repo.check(base, "first") as TvUpdateResult.Available
        val progress = mutableListOf<Int>()
        val apk = repo.download(base, "new", update) { progress += it }
        assertEquals(listOf(list to "Bearer first", list to "Bearer new", download to "Bearer new"), requests)
        assertTrue(verified)
        assertTrue(apk.isFile)
        assertEquals(100, progress.last())
        assertTrue(progress.zipWithNext().all { (a, b) -> a < b })
    }

    @Test
    fun withdrawnReleaseAndExpiredLoginStopBeforeRequestingTheApk() = runBlocking {
        val repo = repository()
        val update = repo.check(base, "ok") as TvUpdateResult.Available
        listing = """{"code":0,"data":{"items":[]}}"""
        assertTrue(runCatching { repo.download(base, "ok", update) {} }.isFailure)
        listing = """{"code":401,"msg":"登录已过期","data":{}}"""
        assertTrue(runCatching { repo.check(base, "old") }.isFailure)
        assertTrue(requests.all { it.first == list })
    }

    @Test
    fun rejectsTruncatedOversizedAndJsonResponsesAndCleansUpOnCancel() = runBlocking {
        val repo = repository()
        val update = repo.check(base, "ok") as TvUpdateResult.Available
        for (size in listOf(bytes.size - 1, bytes.size + 1, bytes.size)) {
            body = bytes.copyOf(size)
            mime = if (size == bytes.size) "application/json" else TvApkMimeType
            assertTrue(runCatching { repo.download(base, "ok", update) {} }.isFailure)
            assertTrue(cache.root.listFiles()!!.isEmpty())
        }
        mime = TvApkMimeType
        val cancelled = runCatching { repo.download(base, "ok", update) { throw CancellationException() } }
        assertTrue(cancelled.exceptionOrNull() is CancellationException)
        assertTrue(cache.root.listFiles()!!.isEmpty())
        assertTrue(!verified)
    }

    @Test
    fun rejectedPackageNeverSurvivesInTheSharedDirectory() = runBlocking {
        val repo = repository()
        val update = repo.check(base, "ok") as TvUpdateResult.Available
        rejectFile = true
        assertTrue(runCatching { repo.download(base, "ok", update) {} }.isFailure)
        assertTrue(cache.root.listFiles()!!.isEmpty())
    }

    @Test
    fun familyQrDoesNotExposeCredentialsOrQueryParameters() {
        val url = UrlBuilder.tvAppDownloadPage("https://name:pass@server.example/path/?access_token=test#fragment")
        assertEquals("https://server.example/path/downloads/android-tv", url)
    }
}
