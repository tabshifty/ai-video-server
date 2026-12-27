package com.chee.videos.core.player

import okhttp3.ResponseBody.Companion.asResponseBody
import okio.Buffer
import org.junit.Assert.*
import org.junit.Test

class CloudDirectTest {
    private val quality = "a".repeat(16)
    private fun manifest(key: String) = DirectManifest(
        "#EXTM3U\n#EXTINF:10,\n0.ts?quality=$quality\n#EXT-X-ENDLIST\n",
        listOf("https://cpats01.115.com/video.ts?key=$key"), "test", quality,
    )

    @Test fun defaultQualityCanPlayBothMuxedAndSeparateSources() {
        val muxed = DirectStreams("") { manifest("muxed") }
        assertNotNull(muxed.playlist("index.m3u8"))
        assertNotNull(muxed.part("0.ts?quality=$quality") { _, _ -> byteArrayOf(1) })
        assertNull(muxed.part("0.ts") { _, _ -> fail("固定画质不可缺省"); null })
        val separate = DirectStreams("") { query ->
            if (query.isBlank()) DirectManifest("#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO", emptyList(), "", quality)
            else manifest("a1").copy(playlist = manifest("a1").playlist.replace(quality, "$quality&track=a1"))
        }
        assertNull(separate.playlist("index.m3u8"))
        assertNotNull(separate.playlist("index.m3u8?quality=$quality&track=a1"))
        assertNotNull(separate.part("0.ts?quality=$quality&track=a1") { _, _ -> byteArrayOf(1) })
    }

    @Test fun separateStreamsUseDifferentSessionsEvenAtTheSameIndex() {
        val loads = mutableListOf<String>()
        val streams = DirectStreams(quality) { query ->
            loads += query
            val track = query.substringAfter("&track=", "")
            if (track.isEmpty()) return@DirectStreams null
            val m = manifest(track)
            m.copy(playlist = m.playlist.replace(quality, "$quality&track=$track"))
        }
        assertNull(streams.playlist("index.m3u8?quality=$quality"))
        for (track in listOf("video", "a1", "a2")) {
            assertNotNull(streams.playlist("index.m3u8?quality=$quality&track=$track"))
        }
        assertNull(streams.part("0.ts?quality=$quality&track=a1") { _, _ -> null })
        for (track in listOf("video", "a2")) {
            assertArrayEquals(byteArrayOf(1), streams.part("0.ts?quality=$quality&track=$track") { url, agent ->
                assertTrue(url.endsWith("key=$track"))
                assertEquals("test", agent)
                byteArrayOf(1)
            })
        }
        assertEquals(2, loads.count { it == "?quality=$quality&track=a1" })
        assertEquals(1, loads.count { it == "?quality=$quality&track=video" })
        assertEquals(1, loads.count { it == "?quality=$quality&track=a2" })
    }

    @Test fun cannotUseAnotherTrackOrQualityForADirectPart() {
        val streams = DirectStreams(quality) {
            val m = manifest("good")
            m.copy(playlist = m.playlist.replace(quality, "$quality&track=a1"))
        }
        assertNull(streams.playlist("index.m3u8?quality=$quality&track=a2"))
        assertNotNull(streams.playlist("index.m3u8?quality=$quality&track=a1"))
        for (bad in listOf("track=a1", "quality=$quality&track=a2", "quality=$quality&track=../", "quality=bbbbbbbbbbbbbbbb&track=a1")) {
            assertNull(streams.part("0.ts?$bad") { _, _ -> fail("错配分片不得发往直连"); null })
        }
    }

    @Test fun readsLargeAlignedPartsWithoutRelaxingTransportChecks() {
        for (size in listOf(17_327_772, 16_843_860, (32 shl 20) / 188 * 188)) {
            val input = Buffer().writeByte(0x47).write(ByteArray(size - 2)).writeByte(42)
            val bytes = checkNotNull(readDirectPart(input.asResponseBody(contentLength = size.toLong())))
            assertEquals(size, bytes.size)
            assertEquals(42, bytes.last().toInt())
        }
        val invalid = Buffer().write(ByteArray(188))
        for (size in listOf(-1L, 187L, 189L, Long.MIN_VALUE, 188L)) {
            assertNull(readDirectPart(invalid.asResponseBody(contentLength = size)))
        }
        val longer = Buffer().writeByte(0x47).write(ByteArray(188))
        assertNull(readDirectPart(longer.asResponseBody(contentLength = 188)))
        val shorter = Buffer().writeByte(0x47).write(ByteArray(186))
        assertNull(readDirectPart(shorter.asResponseBody(contentLength = 188)))
    }

    @Test fun oversizedPartDoesNotRefreshTheSignedManifestOrReadTheBody() {
        var loads = 0
        val session = DirectSession { manifest((++loads).toString()) }
        session.start("")
        val input = Buffer().writeByte(0x47)
        var attempts = 0
        assertNull(session.part(0) { _, _ ->
            attempts++
            readDirectPart(input.asResponseBody(contentLength = (32L shl 20) + 1))
        })
        assertEquals(1, attempts)
        assertEquals(1, loads)
        assertEquals(1L, input.size)
    }

    @Test fun onlyMarkedCloudPartFailuresStopMediaRetries() {
        val path = "/api/v1/videos/id/cloud/119.ts"
        val headers = mapOf("x-cloud-error" to listOf("segment_too_large"))
        assertTrue(isOversizedCloudResponse(path, 502, headers))
        assertFalse(isOversizedCloudResponse(path, 502, emptyMap()))
        assertFalse(isOversizedCloudResponse(path, 503, headers))
        assertFalse(isOversizedCloudResponse("/other/119.ts", 502, headers))
        assertFalse(isOversizedCloudResponse("/cloud/subtitles.vtt", 502, headers))
    }

    @Test fun refreshesOnlyTheSameTimelineAndQuality() {
        var loads = 0
        val session = DirectSession { id ->
            if (++loads > 1) assertEquals(quality, id)
            manifest(loads.toString())
        }
        assertNotNull(session.start(""))
        val data = session.part(0) { url, _ -> if (url.endsWith("2")) byteArrayOf(1) else null }
        assertArrayEquals(byteArrayOf(1), data)
        assertEquals(2, loads)
        assertNull(session.part(0) { _, _ -> null })
        assertNull(session.part(0) { _, _ -> fail("应保持代理"); null })
        assertEquals(3, loads)
    }

    @Test fun cancelledLoadDoesNotDisableDirectPlayback() {
        var loads = 0
        val session = DirectSession { manifest((++loads).toString()) }
        session.start("")
        try {
            session.part(0) { _, _ -> Thread.currentThread().interrupt(); null }
            fail("取消应向上传递")
        } catch (_: java.io.InterruptedIOException) {
            // 模拟播放器取消旧请求。
        } finally {
            Thread.interrupted()
        }
        assertNotNull(session.part(0) { _, _ -> byteArrayOf(1) })
        assertEquals(1, loads)
    }

    @Test fun rejectsChangedTimelineAndUntrustedCdn() {
        var first = true
        val session = DirectSession {
            val m = manifest("key")
            if (first) m else m.copy(playlist = m.playlist.replace("10,", "11,"))
        }
        session.start("")
        first = false
        var attempts = 0
        assertNull(session.part(0) { _, _ -> attempts++; null })
        assertEquals(1, attempts)
        for (url in listOf("https://cpats01.115.com.evil.org/a", "https://user@cpats01.115.com/x", "http://cpats01.115.com/x")) {
            assertNull(DirectSession { manifest("key").copy(parts = listOf(url)) }.start(""))
        }
    }
}
