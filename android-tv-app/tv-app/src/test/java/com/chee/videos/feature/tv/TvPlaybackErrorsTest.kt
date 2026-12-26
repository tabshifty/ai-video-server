package com.chee.videos.feature.tv

import com.google.gson.Gson
import com.chee.videos.core.model.TvPlaybackDiagnostics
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
        attempt.codecs.videoDecoder = "c2.vendor.avc.decoder"
        assertNull(remote.codecs.videoDecoder)
        val retry = createTvShortPlaybackAttempt(TvShortPlaybackEntry.Local, 8L, id, "https://example.invalid/source", 4)
        assertNull(retry.codecs.videoDecoder)
    }

    @Test fun diagnosticsOnlyKeepSafeCodecFields() {
        val diagnostics = TvPlaybackDiagnostics(
            videoDecoder = "c2.vendor.avc.decoder", videoMime = "video/avc",
            videoCodec = "avc1.640033", width = 2160, height = 3840, frameRate = 59.94f,
            audioDecoder = "OMX.vendor.aac", audioMime = "audio/mp4a-latm", audioCodec = "mp4a.40.2",
            sampleRate = 48000, channels = 2, failedTrack = "video", formatSupport = "exceeds", diagnosticCode = -1100,
        )
        fun report(input: TvPlaybackDiagnostics) = tvFailure(id, "short", 0, 1, "ERROR_CODE_DECODING_FAILED",
            diagnostics = input).payload("TV", "0.1.174")
        val payload = report(diagnostics)
        assertEquals(diagnostics, payload.diagnostics)
        val json = Gson().toJson(payload)
        assertTrue(json.contains("\"diagnostic_code\":-1100"))
        assertTrue(json.contains("\"video_decoder\":\"c2.vendor.avc.decoder\""))
        assertTrue(json.contains("\"sample_rate\":48000"))
        assertTrue(json.toByteArray().size < 2048)
        val invalid = diagnostics.copy(videoDecoder = "https://secret", videoCodec = "token.secret",
            audioMime = "audio/bearer", audioDecoder = "OMX.cookie", audioCodec = "Authorization",
            frameRate = Float.NaN, channels = -1, sampleRate = 999999)
        val safe = report(invalid).diagnostics!!
        assertEquals("video/avc", safe.videoMime)
        assertNull(safe.videoDecoder)
        assertNull(safe.videoCodec)
        assertNull(safe.audioDecoder)
        assertNull(safe.audioMime)
        assertNull(safe.audioCodec)
        assertNull(safe.frameRate)
        assertNull(safe.channels)
        assertNull(safe.sampleRate)
        assertNull(report(TvPlaybackDiagnostics()).diagnostics)
    }

    @Test fun decoderDiagnosticCodeDoesNotParseArbitraryExceptionMessages() {
        assertEquals(-49999, tvDecoderDiagnosticCode("androidx.media3.exoplayer.mediacodec.MediaCodecRenderer_neg_49999"))
        assertEquals(-1100, tvDecoderDiagnosticCode("android.media.MediaCodec.error_neg_1100"))
        assertEquals(1101, tvDecoderDiagnosticCode("android.media.MediaCodec.error_1101"))
        assertNull(tvDecoderDiagnosticCode("https://secret/error_1100"))
        assertNull(tvDecoderDiagnosticCode("android.media.MediaCodec.error_neg_123456789012"))
    }
}
