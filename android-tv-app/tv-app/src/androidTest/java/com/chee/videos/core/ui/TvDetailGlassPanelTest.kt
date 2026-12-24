package com.chee.videos.core.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import kotlin.math.abs

class TvDetailGlassPanelTest {
    @get:Rule val rule = createComposeRule()

    @Test
    fun panelKeepsTextEdgesSharp() {
        val lines = listOf("电影简介", "演员")
        rule.setContent {
            TvDetailGlassPanel(Modifier.background(Color.Black)) {
                Column(Modifier.padding(36.dp)) {
                    lines.forEach { Text(it, color = Color.White, fontSize = 20.sp) }
                }
            }
        }

        for (line in lines) {
            // 模糊不会改变语义节点，直接检查字形边缘在两个像素内是否有明显明暗变化。
            val pixels = rule.onNodeWithText(line).captureToImage().toPixelMap()
            val hasSharpEdge = (0 until pixels.height).any { y ->
                (2 until pixels.width).any { x ->
                    abs(pixels[x, y].red - pixels[x - 2, y].red) > 0.5f
                }
            }
            assertTrue("「$line」的笔画边缘被模糊", hasSharpEdge)
        }
    }
}
