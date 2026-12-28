@file:androidx.annotation.OptIn(markerClass = [androidx.media3.common.util.UnstableApi::class])

package com.chee.videos.feature.tv

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.os.Looper
import android.text.SpannableString
import android.text.Spanned
import android.text.TextPaint
import android.text.style.CharacterStyle
import android.view.accessibility.CaptioningManager
import android.widget.Toast
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.text.Cue
import androidx.media3.common.text.CueGroup
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSourceInputStream
import androidx.media3.datasource.DataSpec
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.Renderer
import androidx.media3.exoplayer.text.TextOutput
import androidx.media3.ui.CaptionStyleCompat
import androidx.media3.ui.SubtitleView
import java.io.File
import java.io.RandomAccessFile
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.*

internal class TvSubtitleSettings(context: Context) {
    private val prefs = context.getSharedPreferences("tv_subtitles", Context.MODE_PRIVATE)
    var size by mutableIntStateOf(prefs.getInt("size", 100))
    var lift by mutableIntStateOf(prefs.getInt("lift", 0))
    // 音画偏移与片源有关，换集时清零。
    var delayMs by mutableIntStateOf(0)

    fun adjust(scale: Int = 0, move: Int = 0, delay: Int = 0) {
        size = (size + scale).coerceIn(60, 180)
        lift = (lift + move).coerceIn(-4, 36)
        delayMs = (delayMs + delay).coerceIn(-10000, 10000)
        prefs.edit().putInt("size", size).putInt("lift", lift).apply()
    }
}

internal val tvDefaultSubtitleStyle = CaptionStyleCompat(
    Color.WHITE, Color.TRANSPARENT, Color.TRANSPARENT,
    CaptionStyleCompat.EDGE_TYPE_OUTLINE, Color.BLACK, Typeface.DEFAULT_BOLD,
)

// Media3 的描边和投影互斥。只在绘制描边时加淡影，避免白字再投一次阴影。
private object TvSubtitleShadow : CharacterStyle() {
    override fun updateDrawState(paint: TextPaint) {
        if (paint.style == Paint.Style.FILL_AND_STROKE) {
            paint.setShadowLayer(paint.textSize * 0.06f, 0f, paint.textSize * 0.04f, 0x66000000)
        }
    }
}

private fun Cue.withSubtitleShadow(): Cue {
    val content = text ?: return this
    if (content.isEmpty()) return this
    val styled = SpannableString(content)
    styled.setSpan(TvSubtitleShadow, 0, styled.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
    return buildUpon().setText(styled).build()
}

internal open class TvTextRenderers(context: Context, private val offset: AtomicLong) : DefaultRenderersFactory(context) {
    private val captions = context.getSystemService(CaptioningManager::class.java)

    override fun buildTextRenderers(context: Context, output: TextOutput, outputLooper: Looper,
                                    extensionRendererMode: Int, out: ArrayList<Renderer>) {
        val start = out.size
        val styledOutput = object : TextOutput by output {
            override fun onCues(cueGroup: CueGroup) {
                if (captions?.isEnabled == true || cueGroup.cues.none { it.text != null }) {
                    output.onCues(cueGroup)
                    return
                }
                output.onCues(CueGroup(cueGroup.cues.map { it.withSubtitleShadow() }, cueGroup.presentationTimeUs))
            }
        }
        super.buildTextRenderers(context, styledOutput, outputLooper, extensionRendererMode, out)
        for (i in start until out.size) {
            val renderer = out[i]
            out[i] = object : Renderer by renderer {
                override fun render(positionUs: Long, elapsedRealtimeUs: Long) {
                    renderer.render(positionUs - offset.get(), elapsedRealtimeUs)
                }
            }
        }
    }
}

@Composable
internal fun TvSupOverlay(player: Player, track: MediaItem.SubtitleConfiguration,
                          factory: DataSource.Factory, settings: TvSubtitleSettings) {
    val context = LocalContext.current
    var cues by remember(track) { mutableStateOf(emptyList<Cue>()) }
    var ratio by remember { mutableFloatStateOf(16f / 9) }
    LaunchedEffect(player, track, factory) {
        var temp: File? = null
        try {
            val index = withContext(Dispatchers.IO) {
                val file = File.createTempFile("track-", ".sup", context.cacheDir)
                temp = file
                DataSourceInputStream(factory.createDataSource(), DataSpec(track.uri)).use { input ->
                    file.outputStream().buffered().use { out ->
                        val buffer = ByteArray(64 * 1024)
                        var total = 0
                        while (true) {
                            ensureActive()
                            val count = input.read(buffer)
                            if (count < 0) break
                            total += count
                            require(total <= 128 * 1024 * 1024)
                            out.write(buffer, 0, count)
                        }
                    }
                }
                TvSupIndex(file)
            }
            var previous = -2
            while (isActive) {
                val size = player.videoSize
                if (size.height > 0 && size.width > 0) ratio = size.width * size.pixelWidthHeightRatio / size.height
                val current = index.frameAt(player.currentPosition - settings.delayMs)
                if (current != previous) {
                    previous = current
                    cues = withContext(Dispatchers.IO) {
                        RandomAccessFile(temp, "r").use { file ->
                            index.pictures(file, current).map { p ->
                                Cue.Builder().setBitmap(Bitmap.createBitmap(p.pixels, p.width, p.height, Bitmap.Config.ARGB_8888))
                                    .setPosition(p.left).setPositionAnchor(Cue.ANCHOR_TYPE_START)
                                    .setLine(p.top, Cue.LINE_TYPE_FRACTION).setLineAnchor(Cue.ANCHOR_TYPE_START)
                                    .setSize(p.fraction).setBitmapHeight(p.heightFraction).build()
                            }
                        }
                    }
                }
                delay(60)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            cues = emptyList()
            Toast.makeText(context, "SUP 字幕无法加载，请切换字幕轨道", Toast.LENGTH_LONG).show()
        } finally {
            temp?.delete()
        }
    }
    BoxWithConstraints(Modifier.fillMaxWidth().fillMaxHeight(), contentAlignment = Alignment.Center) {
        val fit = if (maxWidth / maxHeight > ratio) Modifier.fillMaxHeight() else Modifier.fillMaxWidth()
        AndroidView(factory = { SubtitleView(it) }, modifier = fit.aspectRatio(ratio)) {
            it.setCues(cues)
            it.translationY = -it.height * settings.lift / 100f
        }
    }
}
