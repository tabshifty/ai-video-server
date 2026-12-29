package com.chee.videos.feature.tv

import android.view.View
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.size
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.dp
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

class TvPlaybackDrawerPositionTest {
    @get:Rule val rule = createComposeRule()

    @Test fun drawerIsOnTheRightFromItsFirstDraw() {
        val firstFrame = AtomicReference<Pair<Int, Int>>()
        rule.setContent {
            val player = LocalView.current
            TvPlaybackDrawer("选集", "共 2 集", "测试剧", "第 1 集", "", onClose = {}) {
                val drawer = LocalView.current
                // 两个窗口的局部坐标都从零开始。绘制时记录屏幕坐标，避免等界面稳定后漏掉跳位。
                Spacer(Modifier.size(1.dp).drawBehind {
                    firstFrame.compareAndSet(null, drawer.screenX() - player.screenX() to player.width)
                })
            }
        }
        rule.waitUntil(5_000) { firstFrame.get() != null }
        val (left, width) = firstFrame.get()
        assertTrue("侧栏首帧左边缘为 $left，播放器宽度为 $width", left > width / 2)
    }

    private fun View.screenX() = IntArray(2).also { getLocationOnScreen(it) }[0]
}
