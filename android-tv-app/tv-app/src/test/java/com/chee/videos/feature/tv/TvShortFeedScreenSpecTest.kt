package com.chee.videos.feature.tv

import java.nio.file.Path
import kotlin.io.path.exists
import kotlin.io.path.readText
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvShortFeedScreenSpecTest {
    @Test
    fun multilineTitleHasRoomForEachLine() {
        val overlay = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt").readText()
            .substringAfter("private fun TvShortFeedOverlay(").substringAfter("if (title.isNotBlank())")
            .substringBefore("TextOverflow.Ellipsis")
        val size = Regex("""fontSize = (\d+).sp""").find(overlay)!!.groupValues[1].toInt()
        val height = Regex("""lineHeight = (\d+).sp""").find(overlay)!!.groupValues[1].toInt()
        assertTrue(height >= size * 1.25 && overlay.contains("maxLines = 3"))
    }

    @Test
    fun shortFeedScreenUsesRootKeyHandlingAndFixedFitPlayback() {
        val sourcePath = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt")
        assertTrue("TV 短视频页必须存在", sourcePath.exists())

        val source = sourcePath.readText()
        assertTrue("短视频页根节点必须接收遥控器焦点", source.contains(".focusable()"))
        assertTrue("短视频页根节点必须处理遥控器按键", source.contains(".onPreviewKeyEvent"))
        assertTrue("短视频页必须处理上键切上一条", source.contains("KEYCODE_DPAD_UP"))
        assertTrue("短视频页必须处理下键切下一条", source.contains("KEYCODE_DPAD_DOWN"))
        assertTrue("短视频页必须处理左键快退", source.contains("KEYCODE_DPAD_LEFT"))
        assertTrue("短视频页必须处理右键快进", source.contains("KEYCODE_DPAD_RIGHT"))
        assertTrue("短视频页必须处理确认键播放/暂停", source.contains("KEYCODE_DPAD_CENTER"))
        assertTrue("短视频页必须处理返回键退出", source.contains("KEYCODE_BACK"))
        assertTrue("短视频页首版必须固定 FIT，不提供铺满切换", source.contains("AspectRatioFrameLayout.RESIZE_MODE_FIT"))
        assertTrue("短视频页必须保留中央暂停/继续提示", source.contains("已暂停") && source.contains("继续播放"))
        assertFalse("短视频页不应再引入旧短视频右侧动作 rail", source.contains("ShortPlaybackModeToggleButton"))
        assertFalse("短视频页不应再复用旧短视频动作按钮组件", source.contains("ShortVideoOverlayActionButton"))
    }

    @Test
    fun shortFeedScreenBackUsesSharedDoublePressConfirm() {
        val sourcePath = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt")
        assertTrue("TV 短视频页必须存在", sourcePath.exists())

        val source = sourcePath.readText()
        assertTrue(
            "短视频页 BACK 必须复用长视频/电视剧双按状态机 resolveTvPlayerBackAction",
            source.contains("resolveTvPlayerBackAction"),
        )
        assertTrue(
            "短视频页必须有统一的双按返回处理函数 handlePlaybackBack",
            source.contains("fun handlePlaybackBack()"),
        )
        assertTrue(
            "短视频页顶层 BackHandler 必须接入双按状态机而非直接 onBack",
            source.contains("BackHandler(onBack = ::handlePlaybackBack)"),
        )
        assertTrue(
            "短视频页 preview 的 BACK 分支必须接入双按状态机而非直接 onBack",
            source.contains("AndroidKeyEvent.KEYCODE_BACK") && source.contains("handlePlaybackBack()"),
        )
        assertTrue(
            "短视频页必须复用既有返回确认提示组件 TvPlayerBackConfirmPrompt",
            source.contains("TvPlayerBackConfirmPrompt"),
        )
        assertFalse(
            "短视频页不应新造并行双按实现（禁止出现独立 backPressTime/lastBackPress 旧式时间戳）",
            source.contains("backPressTime") || source.contains("lastBackPress"),
        )
    }

    @Test
    fun shortFeedUsesSharedPrimarySourceAndDiagnostics() {
        val source = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt").readText()

        listOf(
            "buildTvShortPlaybackSourceUrl(normalizedBase, currentVideoId)",
            "rememberTvShortPlayback(TvShortPlaybackEntry.Local, accessToken)",
            "playback.switchTo(TvShortTarget(currentVideoId, sourceUrl), playbackRetryNonce)",
            "TvShortPreloadEffect(",
            "uiState.items.getOrNull(uiState.currentIndex + 1)?.id",
            "playback.release()",
        ).forEach { line ->
            assertTrue("TV 本地短视频页必须包含 $line", source.contains(line))
        }
    }

    @Test
    fun consecutiveEntriesWithTheSameVideoHaveSeparatePlaybackAndHistory() {
        val screen = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt").readText()
        val prepare = screen.substringAfter("LaunchedEffect(playback, uiState.currentIndex, currentVideoId,")
            .substringBefore("TvShortPreloadEffect(")
        assertTrue(screen.contains("remember(uiState.currentIndex, currentVideoId)"))
        assertTrue(prepare.contains("sharedPlayer.currentMediaItem?.mediaId"))
        assertTrue(prepare.contains("viewModel.reportHistory(previousVideoId"))
        assertTrue(prepare.indexOf("viewModel.reportHistory(previousVideoId") < prepare.indexOf("playback.switchTo("))
    }

    @Test
    fun shortFeedWaitsForTheNewSourceEvenWhenTheVideoIdRepeats() {
        val dir = Path.of("src/main/java/com/chee/videos/feature/tv")
        val screen = dir.resolve("TvShortFeedScreen.kt").readText()
        assertTrue(screen.contains("remember(playback, uiState.currentIndex, currentVideoId, baseUrl, playbackRetryNonce)"))
        assertTrue(screen.indexOf("sourceAttached = true") > screen.indexOf("playback.switchTo("))
        assertTrue(screen.contains("val hasCurrentFrame = sourceAttached && playback.renderedVideoId == currentVideoId"))
        val playback = dir.resolve("TvShortPlayback.kt").readText()
        val switch = playback.substringAfter("fun switchTo(").substringBefore("fun preload(")
        assertTrue(switch.indexOf("renderedVideoId = null") in 0 until switch.indexOf("queue.switchTo("))
        assertTrue(playback.contains("if (queue.isCurrent(attempt)) renderedVideoId = attempt.videoId"))
        assertFalse("播放器就绪不能代替首帧", playback.contains("Player.STATE_READY"))
    }

    @Test
    fun previousFrameIsMaskedEvenWithoutACoverOrWhileTheNewCoverIsLoading() {
        val screen = Path.of("src/main/java/com/chee/videos/feature/tv/TvShortFeedScreen.kt").readText()
        val player = screen.substringAfter("PlayerView(it).apply").substringBefore("if (showPlaybackLoading)")
        assertTrue(player.contains("setShutterBackgroundColor(AndroidColor.BLACK)"))
        assertTrue(player.contains("setKeepContentOnPlayerReset(false)"))
        assertTrue("换条不能复用正在淡出的上一张封面", player.contains("key(uiState.currentIndex, currentVideoId, playbackRetryNonce, coverUrl)"))
        assertTrue(player.contains("visible = !hasCurrentFrame,"))
        assertTrue(player.contains("enter = EnterTransition.None"))
        val cover = player.substringAfter("visible = !hasCurrentFrame,")
        val background = cover.indexOf("Modifier.fillMaxSize().background(Color.Black)")
        assertTrue("封面缺失或未加载时也要全屏遮住播放器", background in 0 until cover.indexOf("if (coverUrl != null"))
        assertTrue(cover.contains("contentScale = ContentScale.Fit"))
        assertTrue("模糊背景也要随封面地址重建", screen.substringBefore("PlayerView(it).apply").contains("key(coverUrl)"))
    }
}
