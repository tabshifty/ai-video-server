package com.chee.videos.feature.tv

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.currentStateAsState
import coil.imageLoader
import coil.memory.MemoryCache
import coil.request.ImageRequest
import com.chee.videos.core.util.UrlBuilder
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

internal fun tvShortPosterUrl(baseUrl: String, rawPath: String?): String? {
    val path = rawPath?.trim().orEmpty()
    if (path.isBlank()) return null
    if (path.startsWith("http://") || path.startsWith("https://")) return path
    val base = UrlBuilder.normalizeBaseUrl(baseUrl)
    if (base.isBlank()) return null
    return "$base/${path.trimStart('/')}"
}

internal fun tvShortNearbyPosters(baseUrl: String, index: Int, pathAt: (Int) -> String?): List<String> =
    listOf(1, -1, 2, -2).mapNotNull { tvShortPosterUrl(baseUrl, pathAt(index + it)) }.distinct()

/** 当前封面由页面直接加载。相邻的两张先取，后面的请求复用同一并发上限。 */
@Composable
internal fun TvShortPosterPreloadEffect(urls: List<String>) {
    val context = LocalContext.current
    val imageLoader = context.imageLoader
    val lifecycle by LocalLifecycleOwner.current.lifecycle.currentStateAsState()
    val foreground = lifecycle.isAtLeast(Lifecycle.State.RESUMED)
    val permits = remember { Semaphore(2) }
    LaunchedEffect(urls, imageLoader, foreground) {
        if (!foreground) return@LaunchedEffect
        for (url in urls) {
            launch {
                permits.withPermit {
                    if (imageLoader.memoryCache?.get(MemoryCache.Key(url)) != null) return@withPermit
                    val request = ImageRequest.Builder(context)
                        .data(url)
                        .memoryCacheKey(url)
                        .diskCacheKey(url)
                        .build()
                    imageLoader.execute(request)
                }
            }
        }
    }
}
