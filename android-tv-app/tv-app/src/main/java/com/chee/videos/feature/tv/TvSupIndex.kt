package com.chee.videos.feature.tv

import java.io.DataInputStream
import java.io.File
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import kotlin.math.roundToInt

// 蓝光独立 SUP 的时间单位为 90 kHz。索引保留色板和对象引用，跳转时只解码当前画面。
internal class TvSupIndex(file: File) {
    private data class Part(val offset: Long, val length: Int)
    private class Image(val width: Int, val height: Int, val parts: MutableList<Part> = mutableListOf())
    private data class Placement(val id: Int, val x: Int, val y: Int)
    private data class Frame(val time: Long, val canvasWidth: Int, val canvasHeight: Int,
                             val palette: IntArray?, val objects: List<Pair<Placement, Image>>)
    data class Picture(val pixels: IntArray, val width: Int, val height: Int,
                       val left: Float, val top: Float, val fraction: Float, val heightFraction: Float)
    private val frames = mutableListOf<Frame>()

    init {
        val palettes = mutableMapOf<Int, IntArray>()
        val images = mutableMapOf<Int, Image>()
        val placements = mutableListOf<Placement>()
        var palette = 0
        var width = 0
        var height = 0
        var pts = 0L
        var offset = 0L
        var open = false
        var parts = 0
        val buffer = ByteArray(65535)
        DataInputStream(file.inputStream().buffered()).use { input ->
            while (offset < file.length()) {
                require(++parts <= 500000 && input.readUnsignedShort() == 0x5047)
                val stamp = (input.readInt().toLong() and 0xffffffffL) / 90L
                input.readInt()
                val kind = input.readUnsignedByte()
                val size = input.readUnsignedShort()
                input.readFully(buffer, 0, size)
                val data = ByteBuffer.wrap(buffer, 0, size)
                offset += 13
                when (kind) {
                    0x16 -> {
                        require(!open)
                        open = true
                        pts = stamp
                        width = data.u16()
                        height = data.u16()
                        require(width > 0 && height > 0)
                        data.position(7)
                        if (data.u8() and 128 != 0) {
                            palettes.clear()
                            images.clear()
                        }
                        data.get()
                        palette = data.u8()
                        placements.clear()
                        val count = data.u8()
                        require(count <= 8)
                        repeat(count) {
                            val id = data.u16()
                            data.get()
                            val cropped = data.u8() and 128 != 0
                            placements.add(Placement(id, data.u16(), data.u16()))
                            if (cropped) data.position(data.position() + 8)
                        }
                    }
                    0x14 -> {
                        val id = data.u8()
                        data.get()
                        val colors = palettes[id]?.copyOf() ?: IntArray(256)
                        while (data.hasRemaining()) {
                            val index = data.u8()
                            val y = data.u8()
                            val cr = data.u8() - 128
                            val cb = data.u8() - 128
                            val a = data.u8()
                            val r = (y + 1.402 * cr).roundToInt().coerceIn(0, 255)
                            val g = (y - 0.34414 * cb - 0.71414 * cr).roundToInt().coerceIn(0, 255)
                            val b = (y + 1.772 * cb).roundToInt().coerceIn(0, 255)
                            colors[index] = (a shl 24) or (r shl 16) or (g shl 8) or b
                        }
                        palettes[id] = colors
                    }
                    0x15 -> {
                        val id = data.u16()
                        data.get()
                        if (data.u8() and 128 != 0) {
                            data.position(7)
                            val w = data.u16()
                            val h = data.u16()
                            require(w in 1..4096 && h in 1..2160)
                            images[id] = Image(w, h)
                        }
                        images.getValue(id).parts.add(Part(offset + data.position(), data.remaining()))
                    }
                    0x80 -> {
                        require(open && frames.size < 50000)
                        open = false
                        val objects = placements.map { it to images.getValue(it.id) }
                        require(objects.sumOf { it.second.width * it.second.height } <= 4096 * 2160)
                        frames.add(Frame(pts, width, height, palettes[palette], objects))
                    }
                }
                offset += size
            }
        }
        require(!open && frames.isNotEmpty())
        frames.sortBy { it.time }
    }

    fun frameAt(positionMs: Long): Int {
        val next = frames.binarySearch { if (it.time <= positionMs) -1 else 1 }
        return -next - 2
    }

    fun pictures(file: RandomAccessFile, index: Int): List<Picture> {
        val frame = frames.getOrNull(index) ?: return emptyList()
        return frame.objects.map { (pos, image) ->
            val colors = requireNotNull(frame.palette)
            val size = image.parts.sumOf { it.length }
            require(size in 1..(24 * 1024 * 1024))
            val data = ByteBuffer.allocate(size)
            for (part in image.parts) {
                file.seek(part.offset)
                file.readFully(data.array(), data.position(), part.length)
                data.position(data.position() + part.length)
            }
            data.rewind()
            val pixels = IntArray(image.width * image.height)
            var x = 0
            var y = 0
            while (data.hasRemaining() && y < image.height) {
                var color = data.u8()
                var count = 1
                var transparent = false
                if (color == 0) {
                    val flags = data.u8()
                    if (flags == 0) {
                        x = 0
                        y++
                        continue
                    }
                    count = flags and 63
                    if (flags and 64 != 0) count = count * 256 + data.u8()
                    transparent = flags and 128 == 0
                    if (!transparent) color = data.u8()
                }
                require(count > 0 && x + count <= image.width)
                val start = y * image.width + x
                if (!transparent) pixels.fill(colors[color], start, start + count)
                x += count
            }
            val w = frame.canvasWidth.toFloat()
            val h = frame.canvasHeight.toFloat()
            Picture(pixels, image.width, image.height, pos.x / w, pos.y / h, image.width / w, image.height / h)
        }
    }
}

private fun ByteBuffer.u8() = get().toInt() and 255
private fun ByteBuffer.u16() = short.toInt() and 65535
