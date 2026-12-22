package com.chee.videos.core.player

import org.junit.Assert.*
import org.junit.Test

class CloudDirectTest {
    private val quality = "a".repeat(16)
    private fun manifest(key: String) = DirectManifest(
        "#EXTM3U\n#EXTINF:10,\n0.ts?quality=$quality\n#EXT-X-ENDLIST\n",
        listOf("https://cpats01.115.com/video.ts?key=$key"), "test", quality,
    )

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
