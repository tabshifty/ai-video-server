package com.chee.videos.feature.tv

import android.graphics.Bitmap
import android.view.KeyEvent
import android.view.ViewConfiguration
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.*
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.test.platform.app.InstrumentationRegistry
import coil.imageLoader
import coil.memory.MemoryCache
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.tv.TvMainActivity
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalTestApi::class, ExperimentalComposeUiApi::class)
class TvAvIntroTest {
    @get:Rule val rule = createAndroidComposeRule<TvMainActivity>()
    private val actions = mutableListOf<String>()

    private fun showCard(
        compact: Boolean = false, directory: Boolean = false, legacy: Boolean = false,
        fontScale: Float = 1f, poster: String? = null, backdrop: String? = null,
    ) {
        val intro = if (legacy) "暂无简介" else "第一段简介。\n" + "这是影片的完整简介，包含多段文字。\n".repeat(20) + "最后一段。"
        var card by mutableStateOf(TvAvCard("1", "TEST-001", "演员", intro, poster, backdrop,
            "2026.12.24", 3600, "4K", if (compact) 12 else 0, if (legacy || directory) null else false, 0))
        rule.runOnUiThread {
            rule.activity.setContent {
                val input = LocalInputModeManager.current
                val focus = remember { FocusRequester() }
                LaunchedTvInitialFocus(Unit) {
                    input.requestInputMode(InputMode.Keyboard)
                    focus.requestFocus()
                }
                MaterialTheme {
                    BoxWithConstraints(Modifier.fillMaxSize()) {
                        val scale = minOf(constraints.maxWidth / 960f, constraints.maxHeight / 540f)
                        CompositionLocalProvider(LocalDensity provides Density(scale, fontScale)) {
                            AvTile(card, "", "", Modifier.size(if (compact) 210.dp else 440.dp, 200.dp)
                                .testTag("影片").focusRequester(focus), compact, directory,
                                play = { actions.add("打开") },
                                save = { actions.add("收藏"); card = card.copy(saved = card.saved != true) })
                        }
                    }
                }
            }
        }
        rule.onNodeWithTag("影片").assertIsFocused()
    }

    // 两侧色条用于检查整张图的显示范围，无需连接片库。
    private fun cover(width: Int, height: Int): String {
        val url = "http://127.0.0.1:1/$width-$height.png"
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = android.graphics.Canvas(bitmap)
        canvas.drawColor(android.graphics.Color.DKGRAY)
        val paint = android.graphics.Paint()
        paint.color = android.graphics.Color.RED
        canvas.drawRect(0f, 0f, width * .16f, height.toFloat(), paint)
        paint.color = android.graphics.Color.GREEN
        canvas.drawRect(width * .84f, 0f, width.toFloat(), height.toFloat(), paint)
        rule.activity.imageLoader.memoryCache!![MemoryCache.Key(url)] = MemoryCache.Value(bitmap)
        return url
    }

    @Test fun singleLandscapeUsesHalfTheCardAndShowsBothEdges() {
        val wide = cover(1280, 720)
        showCard(poster = wide, backdrop = wide)
        val pixels = rule.onNodeWithTag("影片").captureToImage().toPixelMap()
        assertTrue(pixels[pixels.width / 20, pixels.height / 2].red > .9f)
        assertTrue(pixels[pixels.width * 45 / 100, pixels.height / 2].green > .9f)
        confirm(long = true)
        rule.onNode(hasText("立即播放") and hasAnyAncestor(isDialog())).assertIsFocused()
        press(Key.DirectionRight)
        rule.onNodeWithText("收藏").assertIsFocused()
    }

    @Test fun portraitKeepsTheNarrowColumnWhenBothImagesExist() {
        showCard(poster = cover(600, 900), backdrop = cover(1280, 720))
        val pixels = rule.onNodeWithTag("影片").captureToImage().toPixelMap()
        assertTrue(pixels[pixels.width / 20, pixels.height / 2].red > .9f)
        assertTrue(pixels[pixels.width * 28 / 100, pixels.height / 2].green > .9f)
    }

    @Test fun failedPortraitReflowsAfterLandscapeLoads() {
        showCard(poster = "http://127.0.0.1:1/missing.png", backdrop = cover(1280, 720))
        val card = rule.onNodeWithTag("影片")
        val center = card.fetchSemanticsNode().boundsInRoot.center.x
        rule.waitUntil(5000) {
            rule.onNodeWithText("2026.12.24", useUnmergedTree = true)
                .fetchSemanticsNode().boundsInRoot.right < center
        }
        val pixels = card.captureToImage().toPixelMap()
        assertTrue(pixels[pixels.width * 45 / 100, pixels.height / 2].green > .9f)
        card.assertIsFocused()
    }

    @Test fun compactUsesFullWidthForTheLandscape() {
        showCard(compact = true, poster = cover(600, 900), backdrop = cover(1280, 720))
        val pixels = rule.onNodeWithTag("影片").captureToImage().toPixelMap()
        assertTrue(pixels[pixels.width / 10, pixels.height / 3].red > .9f)
        assertTrue(pixels[pixels.width * 9 / 10, pixels.height / 3].green > .9f)
    }

    private fun confirm(long: Boolean) {
        rule.onNodeWithTag("影片").performKeyInput {
            keyDown(Key.DirectionCenter)
            if (long) advanceEventTime(ViewConfiguration.getLongPressTimeout() + 100L)
            keyUp(Key.DirectionCenter)
        }
        rule.waitForIdle()
    }

    private fun press(key: Key) {
        rule.onNode(isDialog()).performKeyInput { pressKey(key) }
        rule.waitForIdle()
    }

    @Test fun longPressReadsToEndAndReturnsWithoutPlaying() {
        showCard()
        confirm(long = true)
        assertEquals(emptyList<String>(), actions)
        rule.onNode(hasText("立即播放") and hasAnyAncestor(isDialog())).assertIsFocused()
        rule.onNodeWithText("0%").assertIsDisplayed()
        rule.onNode(isDialog()).performKeyInput { repeat(20) { pressKey(Key.DirectionDown) } }
        rule.onNodeWithText("100%").assertIsDisplayed()
        press(Key.DirectionUp)
        rule.onNodeWithText("100%").assertDoesNotExist()
        press(Key.DirectionRight)
        rule.onNodeWithText("收藏").assertIsFocused()
        press(Key.DirectionCenter)
        rule.onNodeWithText("取消收藏").assertIsFocused()
        InstrumentationRegistry.getInstrumentation().sendKeyDownUpSync(KeyEvent.KEYCODE_BACK)
        rule.onNode(isDialog()).assertDoesNotExist()
        rule.onNodeWithTag("影片").assertIsFocused()
        assertEquals(listOf("收藏"), actions)
        confirm(long = false)
        assertEquals(listOf("收藏", "打开"), actions)
    }

    @Test fun posterCanResumeFromDialog() {
        showCard(compact = true)
        confirm(long = true)
        rule.onNodeWithText("继续播放").assertIsFocused()
        press(Key.DirectionRight)
        press(Key.DirectionLeft)
        press(Key.Enter)
        rule.onNode(isDialog()).assertDoesNotExist()
        assertEquals(listOf("打开"), actions)
    }

    @Test fun largeTextScrollsWithoutSkippingASection() {
        showCard(compact = true, fontScale = 2f)
        confirm(long = true)
        rule.onNodeWithText("最后一段。", substring = true).assertExists()
        val body = rule.onNode(hasScrollAction() and hasAnyAncestor(isDialog())).fetchSemanticsNode()
        val offset = body.config[SemanticsProperties.VerticalScrollAxisRange]
        press(Key.DirectionDown)
        rule.runOnIdle {
            check(offset.value() > 0 && offset.value() < body.boundsInRoot.height)
        }
    }

    @Test fun touchLongPressAndCloseDoNotTriggerPlayback() {
        showCard()
        rule.onNodeWithTag("影片").performTouchInput { longClick() }
        rule.onNodeWithContentDescription("向下滚动").performClick()
        rule.onNodeWithText("0%").assertDoesNotExist()
        rule.onNodeWithContentDescription("关闭简介").performClick()
        rule.onNode(isDialog()).assertDoesNotExist()
        assertEquals(emptyList<String>(), actions)
    }

    @Test fun legacyCardCanReadWithoutFavoriteAction() {
        showCard(compact = true, legacy = true)
        confirm(long = true)
        rule.onNodeWithText("暂无简介").assertIsDisplayed()
        rule.onNodeWithText("收藏").assertDoesNotExist()
        rule.onNodeWithText("0%").assertDoesNotExist()
        press(Key.DirectionDown)
        press(Key.DirectionRight)
        rule.onNodeWithText("继续播放").assertIsFocused()
        assertEquals(emptyList<String>(), actions)
    }

    @Test fun directoryStillOpensCollection() {
        showCard(compact = true, directory = true)
        confirm(long = false)
        confirm(long = true)
        rule.onNode(isDialog()).assertDoesNotExist()
        assertEquals(listOf("打开", "打开"), actions)
    }
}
