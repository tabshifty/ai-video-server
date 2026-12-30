package com.chee.videos.feature.tv

import android.view.KeyEvent
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import com.chee.videos.core.model.TvSubtitlePreferenceMode
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

@OptIn(ExperimentalComposeUiApi::class)
class TvPlaybackBackTest {
    @get:Rule val rule = createAndroidComposeRule<ComponentActivity>()
    private var exits = 0
    private var seeks = 0

    @Test
    fun confirmThenOneBackHidesControlsWithoutExiting() {
        showPlayer()
        press(KeyEvent.KEYCODE_DPAD_CENTER)
        rule.onNodeWithContentDescription("播放").assertIsFocused()
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithContentDescription("退出播放").assertDoesNotExist()
        rule.onNodeWithText("已暂停").assertDoesNotExist()
        assertEquals(0, exits)

        press(KeyEvent.KEYCODE_BACK)
        assertEquals(1, exits)
    }

    @Test
    fun backCancelsTimelineAndClosesPanelOneLayerAtATime() {
        showPlayer()
        press(KeyEvent.KEYCODE_DPAD_DOWN)
        rule.onNodeWithContentDescription("暂停").assertIsFocused()
        press(KeyEvent.KEYCODE_DPAD_UP)
        press(KeyEvent.KEYCODE_DPAD_RIGHT)
        rule.onNodeWithText("返回取消", substring = true).assertExists()
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithContentDescription("暂停").assertIsFocused()
        assertEquals(0, seeks)
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithContentDescription("退出播放").assertDoesNotExist()

        press(KeyEvent.KEYCODE_DPAD_UP)
        rule.onNodeWithText("收藏此刻").assertExists()
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithText("收藏此刻").assertDoesNotExist()
        rule.onNodeWithContentDescription("播放定位").assertIsFocused()
        assertEquals(0, exits)
    }

    @Test
    fun higherPriorityBackHandlerStillGoesFirst() {
        showPlayer(countdown = true)
        press(KeyEvent.KEYCODE_DPAD_CENTER)
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithContentDescription("播放").assertIsFocused()
        press(KeyEvent.KEYCODE_BACK)
        rule.onNodeWithContentDescription("退出播放").assertDoesNotExist()
        assertEquals(0, exits)
    }

    private fun press(code: Int) {
        // 从 Activity 分发，覆盖 Compose 默认返回键焦点移动和系统返回回调的先后顺序。
        rule.runOnIdle {
            val down = KeyEvent(KeyEvent.ACTION_DOWN, code)
            rule.activity.dispatchKeyEvent(down)
            rule.activity.dispatchKeyEvent(KeyEvent.changeAction(down, KeyEvent.ACTION_UP))
        }
        rule.mainClock.advanceTimeBy(300)
        rule.waitForIdle()
    }

    private fun showPlayer(countdown: Boolean = false) {
        rule.setContent {
            val context = LocalContext.current
            val input = LocalInputModeManager.current
            LaunchedEffect(Unit) { input.requestInputMode(InputMode.Keyboard) }
            var playing by remember { mutableStateOf(true) }
            var countdownVisible by remember { mutableStateOf(countdown) }
            TvLongFormPlaybackChrome(
                dialogue = remember { TvDialogueHistory() }, chapters = emptyList(),
                title = "测试影片", secondaryTitle = null, playbackSpeed = 1f, marks = emptyList(),
                isPlaying = playing, positionMs = 3_000, durationMs = 60_000, tvSeekStepSeconds = 10,
                subtitleSettings = remember { TvSubtitleSettings(context) },
                subtitleTracks = emptyList(), selectedSubtitleTrackId = null,
                subtitlePreferenceMode = TvSubtitlePreferenceMode.AUTO,
                audioTracks = emptyList(), selectedAudioTrackId = null,
                seasons = emptyList(), currentEpisodeId = null,
                onSpeed = {}, onMarksChanged = {}, onTogglePlayPause = { playing = !playing },
                onSetPlaybackIntent = { playing = it }, onSeekTo = { seeks++ },
                onSelectSubtitleTrack = { _, _ -> }, onSelectAudioTrack = {},
                onSelectEpisode = {}, onPlayNextEpisode = null, onExitPlayback = { exits++ },
            )
            BackHandler(enabled = countdownVisible) { countdownVisible = false }
        }
    }
}
