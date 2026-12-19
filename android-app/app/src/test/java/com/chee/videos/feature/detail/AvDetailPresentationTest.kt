package com.chee.videos.feature.detail

import com.chee.videos.core.model.UserStateDto
import com.chee.videos.core.model.VideoActorDto
import com.chee.videos.core.model.VideoDetailDto
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AvDetailPresentationTest {
    @Test
    fun avFactsKeepReleaseAndDistributionSeparate() {
        val series = "系列".repeat(100)
        val facts = avProfileFacts(mapOf(
            "studio" to "  片商甲 ", "publisher" to "发行方", "series" to series,
            "directors" to "导演甲、导演乙", "rating" to "4.6/5", "runtime" to "120",
            "release_date" to "2026-04-01", "distribution_date" to "2026-03-12",
        ))
        assertEquals("片商甲", facts["片商"])
        assertEquals("发行方", facts["发行商"])
        assertEquals(series, facts["系列"])
        assertEquals("导演甲、导演乙", facts["导演"])
        assertEquals("4.6/5", facts["评分"])
        assertEquals("120 分钟", facts["作品时长"])
        assertEquals("2026-04-01", facts["发行日期"])
        assertEquals("2026-03-12", facts["上架日期"])
    }

    @Test
    fun avFactsSkipMissingFieldsAndKeepLocalTags() {
        assertTrue(avProfileFacts(null).isEmpty())
        assertTrue(avProfileFacts(mapOf("runtime" to "0", "series" to " ", "title" to "旧标题")).isEmpty())
        assertTrue(avProfileFacts(mapOf("runtime" to "无效", "rating" to "0/5")).isEmpty())
        assertEquals(listOf("本地", "标签"), avProfileTags("本地、标签、 ", listOf(" 本地 ")))
        assertEquals(listOf("本地"), avProfileTags(null, listOf("本地")))
    }

    @Test
    fun sharedProfileKeepsPlaybackIdentity() {
        val detail = VideoDetailDto(id = "original", title = "旧标题", av = mapOf("title" to "影片标题", "code" to "ABC-123"))
        val hero = buildAvDetailHeroModel(detail)
        assertEquals("ABC-123", hero.primaryText)
        assertEquals("影片标题", hero.secondaryTitle)
        assertEquals("original", detail.id)
    }


    @Test
    fun `buildAvDetailHeroModel prefers av code and falls back actors from metadata`() {
        val model = buildAvDetailHeroModel(
            VideoDetailDto(
                id = "av-1",
                title = "SSIS-321 绯色样片",
                description = "作品简介",
                duration = 4_800,
                metadata = mapOf(
                    "av_code" to "SSIS-321",
                    "release_date" to "2026-04-01",
                    "actors" to listOf("演员甲", "演员乙"),
                ),
                userState = UserStateDto(),
            ),
        )

        assertEquals("SSIS-321", model.primaryText)
        assertEquals("SSIS-321 绯色样片", model.secondaryTitle)
        assertEquals(listOf("演员甲", "演员乙"), model.actorNames)
    }

    @Test
    fun `buildAvDetailActorModels prefers api actors and resolves relative avatar url`() {
        val models = buildAvDetailActorModels(
            baseUrl = "http://127.0.0.1:8080",
            detail = VideoDetailDto(
                id = "av-2",
                title = "IPZZ-777 夜色样片",
                actors = listOf(
                    VideoActorDto(
                        id = "actor-1",
                        name = "演员甲",
                        avatarUrl = "/api/v1/actors/actor-1/avatar",
                    ),
                ),
                metadata = mapOf("actors" to listOf("元数据演员")),
                userState = UserStateDto(),
            ),
        )

        assertEquals(1, models.size)
        assertEquals("actor-1", models[0].id)
        assertEquals("演员甲", models[0].name)
        assertEquals("http://127.0.0.1:8080/api/v1/actors/actor-1/avatar", models[0].avatarUrl)
        assertTrue(models[0].hasAvatar)
        assertTrue(models[0].canOpenDetail)
    }

    @Test
    fun `buildAvDetailActorModels falls back to metadata names without avatar`() {
        val models = buildAvDetailActorModels(
            baseUrl = "http://127.0.0.1:8080",
            detail = VideoDetailDto(
                id = "av-3",
                title = "MIDV-123 晨雾样片",
                metadata = mapOf("actors" to listOf("演员乙", "演员丙")),
                userState = UserStateDto(),
            ),
        )

        assertEquals(listOf("演员乙", "演员丙"), models.map { it.name })
        assertNull(models[0].id)
        assertNull(models[0].avatarUrl)
        assertFalse(models[0].hasAvatar)
        assertFalse(models[0].canOpenDetail)
        assertNull(models[1].id)
        assertNull(models[1].avatarUrl)
        assertFalse(models[1].hasAvatar)
        assertFalse(models[1].canOpenDetail)
    }
}
