package com.chee.videos.feature.tv

import androidx.compose.foundation.ExperimentalFoundationApi
import com.chee.videos.core.ui.TvFocusSafeSpec
import com.chee.videos.core.ui.TvLayoutSpec
import com.chee.videos.core.ui.TvMinimalBringIntoViewSpec
import java.nio.file.Path
import kotlin.io.path.exists
import kotlin.io.path.readText
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TvCatalogFocusLayoutSpecTest {
    @OptIn(ExperimentalFoundationApi::class)
    @Test
    fun `seven series posters can scroll to the last and back with both margins intact`() {
        // 1920 像素宽的电视一屏排六张，每张 267 像素，间隔 28 像素。
        val inset = 88f
        val viewport = 1920f - 2 * inset
        var scroll = 0f
        fun focus(index: Int): Float {
            val offset = index * (267f + 28f) - scroll
            val distance = TvMinimalBringIntoViewSpec.calculateScrollDistance(offset, 267f, viewport)
            scroll += distance
            return inset + offset - distance
        }
        for (index in 0..5) focus(index)
        assertEquals(0f, scroll, 0f)
        assertEquals(1832f, focus(6) + 267f, 0f)
        for (index in 5 downTo 1) focus(index)
        assertEquals(88f, focus(0), 0f)
        assertEquals(0f, scroll, 0f)
    }

    @Test
    fun `series shelves keep both page margins outside the scrolling content`() {
        val catalog = Path.of("src/main/java/com/chee/videos/feature/tv/TvSeriesCatalog.kt").readText()
            .substringBefore("internal fun TvSeriesDetailScreen")
        val shelf = catalog.substringAfter("LazyRow(").substringBefore("itemsIndexed(shelf.shows")

        assertTrue("电视剧横排左右页边距不能随海报滚走", shelf.contains("Modifier.padding(horizontal = inset)"))
        assertTrue(
            "横排与标题应共用 44dp 页边距",
            catalog.contains("val inset = 44.dp") && catalog.contains("Text(shelf.title, Modifier.padding(start = inset"),
        )
        assertTrue("滚动内容只保留上下间距", shelf.contains("contentPadding = PaddingValues(vertical = 12.dp)"))
    }

    @Test
    fun `home focus scroll restores clipped margins without moving fully visible cards`() {
        val spec = TvFocusInsetBringIntoViewSpec(insetPx = 16f)
        // 首页横排在屏幕两侧各留 80 像素，内部还需保留 16 像素的焦点放大空间。
        assertEquals(-11f, spec.calculateScrollDistance(5f, 261f, 1760f), 0f)
        assertEquals(11f, spec.calculateScrollDistance(1494f, 261f, 1760f), 0f)
        assertEquals(0f, spec.calculateScrollDistance(16f, 261f, 1760f), 0f)
        assertEquals(0f, spec.calculateScrollDistance(1483f, 261f, 1760f), 0f)
    }

    @Test
    fun `home shelves keep their focus padding when scrolling in either direction`() {
        val shelf = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt").readText()
            .substringAfter("private fun TvHomeShelf(").substringBefore("if (expanded)")
        assertTrue("首页横排滚动时也要保留放大空间", shelf.contains("WithTvFocusInset(edge)"))
        assertTrue("外侧留白和内部放大空间合计等于标题边距", shelf.contains("horizontal = inset - edge"))
        assertTrue(shelf.contains("horizontal = edge"))
    }

    @Test
    fun `series backdrop extends under the scrolling header while controls stay below it`() {
        val screen = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt").readText()
        val series = Path.of("src/main/java/com/chee/videos/feature/tv/TvSeriesCatalog.kt").readText()
            .substringBefore("internal fun TvSeriesDetailScreen")
        assertTrue("电视剧与首页按各自的列表位置收起导航", screen.contains("if (home) homeList else seriesList"))
        assertTrue("返回导航或切换到固定顶栏时清除偏移", screen.contains("headerList == null || menuHasFocus -> 0f"))
        assertTrue("导航叠放在大图上", screen.contains("val immersive = headerList != null"))
        assertTrue("推荐区背景应包括导航高度", series.contains("height(TvHeaderHeight + 292.dp)"))
        assertTrue("仅推荐区正文避开导航", series.substringAfter("Banner(base, featured)").contains("top = TvHeaderHeight"))
    }

    @Test
    fun `horizontal shelves keep edge and item focus safe space`() {
        assertTrue(TvCatalogFocusLayoutSpec.shelfHorizontalPaddingDp >= TvFocusSafeSpec.posterFocusSafeSpaceDp)
        assertTrue(TvCatalogFocusLayoutSpec.shelfVerticalPaddingDp >= TvFocusSafeSpec.posterFocusSafeSpaceDp)
        assertTrue(TvCatalogFocusLayoutSpec.shelfItemSpacingDp >= TvFocusSafeSpec.posterFocusSafeSpaceDp * 2)
    }

    @Test
    fun `poster shelf cards use focus safe outer containers`() {
        assertTrue(TvCatalogFocusLayoutSpec.posterCardsUseFocusSafeContainer)
    }

    @Test
    fun `poster shelf cards use scale only focus language`() {
        val sourcePath = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt")
        assertTrue("TV 首页必须存在", sourcePath.exists())

        val source = sourcePath.readText()
        assertTrue("TV 首页海报卡应导入无描边焦点修饰器", source.contains("tvFocusableScaleOnly"))
        assertTrue("TV 首页海报卡不应再用 tvFocusableGlow 包裹海报安全容器", !source.contains(".tvFocusableGlow(shape = RoundedCornerShape(16.dp), focusedScale = TvFocusSafeSpec.posterFocusedScale)"))
    }

    @Test
    fun `catalog scrollable content keeps bottom safe padding`() {
        assertTrue(TvLayoutSpec.scrollBottomSafePaddingDp >= 56f)
        assertTrue(TvCatalogFocusLayoutSpec.contentBottomPaddingDp >= TvLayoutSpec.scrollBottomSafePaddingDp)

        val sourcePath = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt")
        assertTrue("TV 首页必须存在", sourcePath.exists())

        val source = sourcePath.readText()
        assertTrue(source.contains("bottom = TvCatalogFocusLayoutSpec.contentBottomPaddingDp.dp"))
    }
}
