package com.chee.videos.feature.tv

import java.io.DataOutputStream
import java.io.File
import java.io.RandomAccessFile
import org.junit.Assert.*
import org.junit.Test

class TvSupIndexTest {
    @Test fun generatedPgsRendersClearsAndSeeks() {
        val file = File.createTempFile("sample", ".sup")
        try {
            DataOutputStream(file.outputStream()).use { out ->
                fun segment(ms: Int, type: Int, vararg bytes: Int) {
                    out.writeShort(0x5047)
                    out.writeInt(ms * 90)
                    out.writeInt(0)
                    out.writeByte(type)
                    out.writeShort(bytes.size)
                    bytes.forEach(out::writeByte)
                }
                // 1920×1080，在 (960, 810) 显示白色像素和透明像素。
                segment(1000, 0x16, 7,128,4,56,16,0,0,128,0,0,1, 0,0,0,0,3,192,3,42)
                segment(1000, 0x17, 1,0,3,192,3,42,0,4,0,1)
                segment(1000, 0x14, 0,0,1,255,128,128,255)
                segment(1000, 0x15, 0,0,0,192,0,0,11,0,4,0,1, 0,131,1,0,1,0,0)
                segment(1000, 0x80)
                segment(3000, 0x16, 7,128,4,56,16,0,1,0,0,0,0)
                segment(3000, 0x80)
            }
            val index = TvSupIndex(file)
            RandomAccessFile(file, "r").use { input ->
                fun at(t: Long) = index.pictures(input, index.frameAt(t))
                assertTrue(at(999).isEmpty())
                assertArrayEquals(intArrayOf(-1, -1, -1, 0), at(1000).single().pixels)
                assertTrue(at(3000).isEmpty())
                assertEquals(0.5f, at(2999).single().left)
                assertEquals(0.75f, at(1234).single().top)
            }
            RandomAccessFile(file, "rw").use { it.setLength(file.length() - 1) }
            assertTrue(runCatching { TvSupIndex(file) }.isFailure)
        } finally {
            file.delete()
        }
    }
}
