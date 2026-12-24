package com.chee.videos.feature.tv

import java.nio.file.Path
import kotlin.io.path.readText
import org.junit.Assert.assertTrue
import org.junit.Test

class TvStateFeedbackUsageTest {
    @Test
    fun `key tv pages use shared state feedback components`() {
        val catalog = Path.of("src/main/java/com/chee/videos/feature/tv/TvCatalogScreen.kt").readText()
        val posterWall = Path.of("src/main/java/com/chee/videos/feature/tv/TvPosterWallScreen.kt").readText()
        val longFormDetail = Path.of("src/main/java/com/chee/videos/feature/tv/TvLongFormDetailScreen.kt").readText()
        val longFormPlayer = Path.of("src/main/java/com/chee/videos/feature/tv/TvLongFormPlayerScreen.kt").readText()

        assertTrue(catalog.contains("TvPageLoadingState("))
        assertTrue(catalog.contains("TvErrorState("))
        assertTrue(catalog.contains("TvEmptyState("))
        assertTrue(posterWall.contains("TvPageLoadingState("))
        assertTrue(posterWall.contains("TvInlineLoadingState("))
        assertTrue(posterWall.contains("TvErrorState("))
        assertTrue(posterWall.contains("TvEmptyState("))
        assertTrue(longFormDetail.contains("TvPageLoadingState("))
        assertTrue(longFormDetail.contains("TvErrorState("))
        assertTrue(longFormPlayer.contains("TvErrorState("))
        val detailFailure = longFormPlayer.substringAfter("if (detail == null)").substringBefore("return")
        assertTrue(detailFailure.contains("focusActions = true"))
        assertTrue(detailFailure.substringAfter("onAction = {", "").substringBefore("}").contains("viewModel.load()"))
    }
}
