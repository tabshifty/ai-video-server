package com.chee.videos.feature.tv

import androidx.activity.compose.setContent
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.nativeKeyCode
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelected
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.test.platform.app.InstrumentationRegistry
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.ui.TvMinimalBringIntoViewSpec
import com.chee.videos.tv.TvMainActivity
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalComposeUiApi::class, ExperimentalFoundationApi::class)
class TvCinemaHomeFocusTest {
    @get:Rule val rule = createAndroidComposeRule<TvMainActivity>()
    private val opened = mutableListOf<String>()

    private fun showHome() {
        val movies = (1..8).map {
            TvHomeShelfItemUiModel("m$it", "movie", "电影$it", "简介", videoId = "v$it")
        }
        val history = (1..5).map {
            TvHomeShelfItemUiModel("h$it", "movie", "续播$it", "", progressPercent = it * 15)
        }
        rule.runOnUiThread {
            rule.activity.setContent {
                val input = LocalInputModeManager.current
                val primary = remember { FocusRequester() }
                val menu = remember { TvHomeMenuItem.defaults().associateWith { FocusRequester() } }
                MaterialTheme {
                    CompositionLocalProvider(LocalBringIntoViewSpec provides TvMinimalBringIntoViewSpec) {
                        Row(Modifier.fillMaxSize()) {
                            TvHomeSideMenu(TvHomeMenuItem.Movie, menu, {}, {}, {}, { primary.tryRequestFocus() })
                            TvCinemaHome(
                                "", movies.take(5), history, movies, emptyList(), null, {}, { it }, menu.getValue(TvHomeMenuItem.Movie), primary,
                                remember { FocusRequester() }, remember { FocusRequester() }, remember { FocusRequester() },
                                onPlay = { id, _ -> opened.add("播放$id") },
                                onDetails = { id, _ -> opened.add("详情$id") },
                                onWall = { kind, _ -> opened.add("片库$kind") },
                            )
                        }
                    }
                }
                LaunchedTvInitialFocus(Unit) {
                    input.requestInputMode(InputMode.Keyboard)
                    primary.requestFocus()
                }
            }
        }
        rule.onNodeWithText("立即播放").assertIsFocused()
    }

    private fun press(key: Key) {
        InstrumentationRegistry.getInstrumentation().sendKeyDownUpSync(key.nativeKeyCode)
        rule.waitForIdle()
    }

    @Test fun remoteCanScrollBothShelvesAndReturnToHero() {
        showHome()
        press(Key.DirectionDown)
        repeat(4) { press(Key.DirectionRight) }
        rule.onNodeWithText("续播5").assertIsFocused().assertIsDisplayed()
        press(Key.DirectionDown)
        rule.onNodeWithText("最近更新").assertIsDisplayed()
        press(Key.DirectionUp)
        repeat(4) { press(Key.DirectionLeft) }
        press(Key.DirectionUp)
        rule.onNodeWithText("立即播放").assertIsFocused()
        rule.onNodeWithText("今日推荐").assertIsDisplayed()
    }

    @Test fun remoteCanReachNavigationResumeAndCurrentMovie() {
        showHome()
        press(Key.DirectionLeft)
        rule.onNode(hasText("电影") and isSelected()).assertIsFocused()
        press(Key.DirectionRight)
        press(Key.DirectionDown)
        rule.onNodeWithText("续播1").assertIsFocused()
        press(Key.DirectionCenter)
        assertEquals(listOf("播放h1"), opened)
        press(Key.DirectionUp)
        press(Key.DirectionRight)
        press(Key.DirectionCenter)
        press(Key.DirectionRight)
        rule.onNodeWithContentDescription("上一部推荐").assertIsFocused()
        press(Key.DirectionCenter)
        press(Key.DirectionLeft)
        press(Key.DirectionLeft)
        press(Key.DirectionCenter)
        assertEquals(listOf("播放h1", "详情v1", "播放v5"), opened)
    }
}
