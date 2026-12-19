package com.chee.videos.feature.detail

internal fun avProfileFacts(av: Map<String, String>?): Map<String, String> {
    if (av.isNullOrEmpty()) return emptyMap()
    fun value(key: String) = av[key]?.trim()?.takeIf { it.isNotEmpty() }
    return buildMap {
        value("release_date")?.let { put("发行日期", it) }
        value("distribution_date")?.let { put("上架日期", it) }
        value("runtime")?.toIntOrNull()?.takeIf { it > 0 }?.let { put("作品时长", "$it 分钟") }
        value("rating")?.let { rating ->
            val score = rating.substringBefore('/').toDoubleOrNull()
            val scale = rating.substringAfter('/', "").toDoubleOrNull()
            if (score != null && scale != null && scale.isFinite() && score > 0 && score <= scale) {
                put("评分", rating)
            }
        }
        value("studio")?.let { put("片商", it) }
        value("publisher")?.let { put("发行商", it) }
        value("series")?.let { put("系列", it) }
        value("directors")?.let { put("导演", it) }
    }
}

internal fun avProfileTags(shared: String?, local: List<String>?): List<String> =
    (local.orEmpty() + shared.orEmpty().split('、')).map { it.trim() }.filter { it.isNotEmpty() }.distinct()
