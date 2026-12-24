package com.chee.videos.feature.tv

import com.google.gson.Gson
import org.junit.Assert.*
import org.junit.Test
import java.net.SocketTimeoutException

class TvPlaybackErrorsTest {
    private val id = "722e73f9-12fe-44ca-96f6-17b65ce2ec94"

    @Test fun payloadDoesNotCopyUrlsOrCredentials() {
        val failure = tvFailure(id, "long", -1L, 2, "ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT",
            SocketTimeoutException("https://cdn.invalid/?token=secret Cookie: secret"))
        val payload = failure.payload("Sony TV", "0.1.161")
        val json = Gson().toJson(payload)
        assertFalse(json.contains("secret"))
        assertTrue(json.contains("SocketTimeoutException"))
        assertTrue(json.contains("\"position_ms\":0"))
        assertTrue(json.contains("\"video_id\":\"$id\""))
        assertTrue(json.contains("\"retries\":2"))
        assertEquals("未知设备", failure.payload("Authorization: Bearer secret", "0.1.161").device)
    }

    @Test fun failedAttemptsAreAttributedToTheRightSource() {
        val attempt = createTvShortPlaybackAttempt(TvShortPlaybackEntry.Local, 7L, id, "https://example.invalid/source", 3)
        assertEquals(3, attempt.retries)
        val remote = createTvShortPlaybackAttempt(TvShortPlaybackEntry.Remote, 99L, id, "https://example.invalid/source")
        assertEquals(0, remote.retries)
    }
}
