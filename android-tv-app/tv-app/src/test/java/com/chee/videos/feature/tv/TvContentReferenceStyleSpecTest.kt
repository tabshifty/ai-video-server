package com.chee.videos.feature.tv

import java.nio.file.Path
import kotlin.io.path.exists
import kotlin.io.path.readText
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvContentReferenceStyleSpecTest {
    private val contentPageSources = listOf(
        "TV 首页" to Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt"),
        "海报墙" to Path.of("src/main/java/com/chee/videos/feature/tv/TvPosterWallScreen.kt"),
        "长视频详情页" to Path.of("src/main/java/com/chee/videos/feature/tv/TvLongFormDetailScreen.kt"),
        "共享操作按钮" to Path.of("src/main/java/com/chee/videos/core/ui/TvActionButton.kt"),
    )

    @Test
    fun `content pages do not keep legacy cold placeholder palette`() {
        val legacyColdColors = listOf(
            "0xFF211527",
            "0xFF0B101A",
            "0xE80B0F17",
            "0xC4111520",
            "0xAA111827",
            "0xFF1A2031",
            "0xFF111827",
            "0xE61A2031",
            "0xF0111827",
            "0xFF23314A",
            "0xFF0B0F18",
            "0xFF2D1A48",
            "0xFF3C1D2E",
            "0xFF1F3A56",
            "0xFF1C3D36",
            "0xE80A0E15",
            "0xFF20142D",
            "0xFF0C1018",
            "0x6610151F",
            "0x3310151F",
            "0xDD070A10",
            "0x66080B11",
            "0xFF23131F",
            "0xFF090C12",
            "0xFF253044",
            "0x33090C13",
        )

        contentPageSources.forEach { (label, path) ->
            assertTrue("$label 源文件必须存在", path.exists())
            val source = path.readText()
            legacyColdColors.forEach { color ->
                assertFalse("$label 不应保留旧冷色/紫蓝参考色 $color", source.contains(color))
            }
        }
    }

    @Test
    fun `content page mint controls use dark foreground instead of white`() {
        contentPageSources.forEach { (label, path) ->
            assertTrue("$label 源文件必须存在", path.exists())
            val source = path.readText()
            assertFalse("$label 不应再直接使用 Color.White 作为参考图内容页前景", source.contains("Color.White"))
        }

        val catalog = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt").readText()
        val menu = catalog.substringAfter("private fun TvHomeTopBarButton(").substringBefore("@Composable")
        assertTrue("顶栏当前页保留薄荷色指示条并单独显示遥控焦点",
            menu.contains("if (selected)") && menu.contains("AppChrome.Accent") &&
                menu.contains("tint = contentColor") && menu.contains("color = contentColor"))
        val hero = catalog.substringAfter("private fun TvFeaturedHero(").substringBefore("private fun TvFeaturedPoster(")
        assertTrue("播放与片单复用主次按钮，详情独立可达", hero.split("TvActionButton(").size == 3 &&
            hero.contains("tone = TvActionButtonTone.Secondary") && hero.contains("加入片单") && hero.contains("查看详情"))

        val detail = Path.of("src/main/java/com/chee/videos/feature/tv/TvLongFormDetailScreen.kt").readText()
        assertTrue("长视频详情页主/次操作必须委托共享 TvActionButton", detail.contains("TvActionButton("))

        val actionButton = Path.of("src/main/java/com/chee/videos/core/ui/TvActionButton.kt").readText()
        assertTrue(
            "共享 TvActionButton 主操作前景必须使用深色画布",
            actionButton.contains("tone == TvActionButtonTone.Primary -> AppChrome.Canvas"),
        )
        assertTrue(
            "共享 TvActionButton 禁用态前景必须使用弱化文字色",
            actionButton.contains("!enabled -> AppChrome.TextMuted"),
        )
    }
}
