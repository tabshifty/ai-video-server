package com.chee.videos.core.network

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.chee.videos.core.data.AppPreferencesStore
import com.chee.videos.core.di.AppModule
import com.chee.videos.core.model.ApiEnvelope
import com.chee.videos.core.model.TvAuthCreateEnvelope
import com.chee.videos.core.model.TvAuthSessionCreatePayload
import com.chee.videos.core.model.TvAuthSessionStatusPayload
import com.chee.videos.core.model.TvAuthStatusEnvelope
import com.chee.videos.core.repository.AuthRepository
import com.chee.videos.core.repository.TvAuthRepository
import com.google.gson.JsonParser
import java.io.File
import java.nio.file.Path
import kotlin.io.path.readText
import kotlinx.coroutines.test.runTest
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TvAuthEnvelopeSpecTest {

    @Test
    fun `pairing posts device details then polls the session and saves approved tokens`() = runTest {
        val requests = mutableListOf<Request>()
        val client = OkHttpClient.Builder().addInterceptor { chain ->
            val request = chain.request()
            requests.add(request)
            val data = if (request.method == "POST") {
                """{"session_id":"s1","pair_code":"ABC234","qr_content":"cheevideos://tv-auth?session_id=s1",
                    "expires_at":"2030-01-01T00:00:00Z","poll_interval_seconds":3}"""
            } else {
                """{"session_id":"s1","status":"approved","expires_at":"2030-01-01T00:00:00Z",
                    "access_token":"test-access","refresh_token":"test-refresh"}"""
            }
            Response.Builder()
                .request(request).protocol(Protocol.HTTP_1_1).code(200).message("OK")
                .body("""{"code":0,"data":$data}""".toResponseBody("application/json".toMediaType()))
                .build()
        }.build()
        val api = AppModule.provideApiService(AppModule.provideRetrofit(client))
        val dataStore = PreferenceDataStoreFactory.create(scope = backgroundScope) {
            File.createTempFile("tv-pairing", ".preferences_pb").apply { deleteOnExit() }
        }
        val store = AppPreferencesStore(dataStore, AppModule.provideGson())
        store.setActiveBaseUrl("https://tv.test")
        val repository = TvAuthRepository(api, store, AuthRepository(api, store))

        val session = repository.createSession(deviceId = "device-1", deviceName = "客厅电视").getOrThrow()
        assertEquals("ABC234", session.pairCode)
        assertEquals("cheevideos://tv-auth?session_id=s1", session.qrContent)
        val status = repository.fetchSession(session.sessionId).getOrThrow()
        assertEquals("approved", status.status)
        repository.saveApprovedSession(status)
        assertEquals("test-access", store.readAccessToken())
        assertEquals("test-refresh", store.readRefreshToken())

        assertEquals(listOf("POST", "GET"), requests.map { it.method })
        assertEquals("/api/v1/tv-auth/sessions", requests[0].url.encodedPath)
        val body = Buffer().also { checkNotNull(requests[0].body).writeTo(it) }
        val device = JsonParser.parseString(body.readUtf8()).asJsonObject
        assertEquals("device-1", device["device_id"].asString)
        assertEquals("客厅电视", device["device_name"].asString)
        assertEquals("/api/v1/tv-auth/sessions/s1", requests[1].url.encodedPath)
        assertNull(requests[1].body)
    }

    @Test
    fun `tv auth endpoints use concrete envelopes instead of generic ApiEnvelope`() {
        val apiSource = Path.of("src/main/java/com/chee/videos/core/network/ApiService.kt").readText()

        assertTrue(
            "创建配对会话端点必须返回具体 TvAuthCreateEnvelope，避免 Gson 泛型 data 退化为 LinkedTreeMap",
            apiSource.contains("): TvAuthCreateEnvelope"),
        )
        assertTrue(
            "读取配对会话端点必须返回具体 TvAuthStatusEnvelope，避免 Gson 泛型 data 退化为 LinkedTreeMap",
            apiSource.contains("): TvAuthStatusEnvelope"),
        )
        assertFalse(
            "createTvAuthSession 不能再返回 ApiEnvelope<TvAuthSessionCreatePayload>",
            apiSource.contains("): ApiEnvelope<TvAuthSessionCreatePayload>"),
        )
        assertFalse(
            "getTvAuthSession 不能再返回 ApiEnvelope<TvAuthSessionStatusPayload>",
            apiSource.contains("): ApiEnvelope<TvAuthSessionStatusPayload>"),
        )
    }

    @Test
    fun `tv auth concrete envelopes expose strongly typed data fields`() {
        val createDataField = TvAuthCreateEnvelope::class.java
            .getDeclaredField("data")
        val statusDataField = TvAuthStatusEnvelope::class.java
            .getDeclaredField("data")

        assertTrue(
            "TvAuthCreateEnvelope.data 必须是 TvAuthSessionCreatePayload",
            createDataField.type == TvAuthSessionCreatePayload::class.java,
        )
        assertTrue(
            "TvAuthStatusEnvelope.data 必须是 TvAuthSessionStatusPayload",
            statusDataField.type == TvAuthSessionStatusPayload::class.java,
        )
    }

    @Test
    fun `generic ApiEnvelope remains available for endpoints that do not consume tv auth payload data`() {
        val apiSource = Path.of("src/main/java/com/chee/videos/core/network/ApiService.kt").readText()

        assertTrue(
            "approve / deny 仍可使用泛型 ApiEnvelope，因为调用方不读取 data payload",
            apiSource.contains("): ApiEnvelope<Map<String, Boolean>>"),
        )
        assertTrue(ApiEnvelope(code = 0, data = mapOf("ok" to true)).data?.get("ok") == true)
    }

    @Test
    fun `release shrinker keeps tv auth gson models used through retrofit signatures`() {
        val proguardRules = Path.of("proguard-rules.pro").readText()

        assertTrue(
            "Release R8 必须保留 TV 授权模型；否则 suspend Retrofit 返回类型只在 Signature 中出现时会被 shrink，设备上退化为错误类型",
            proguardRules.contains("-keep class com.chee.videos.core.model.TvAuth* { *; }"),
        )
    }

    @Test
    fun `release shrinker keeps all gson api models used through retrofit envelopes`() {
        val proguardRules = Path.of("proguard-rules.pro").readText()

        assertTrue(
            "Release R8 必须保留 core.model 下所有 Retrofit/Gson API DTO；否则首页等 ApiEnvelope<T> data 模型会被 shrink，设备上解析后进入加载失败",
            proguardRules.contains("-keep class com.chee.videos.core.model.** { *; }"),
        )
    }
}
