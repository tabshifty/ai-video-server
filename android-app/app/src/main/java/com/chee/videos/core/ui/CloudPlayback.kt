package com.chee.videos.core.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import com.chee.videos.core.model.CloudQuality
import com.chee.videos.core.model.cloudQualityFallback
import com.chee.videos.core.model.cloudQualityUrl

class CloudPlayback internal constructor(private val defaultUrl: String?) {
    var choices by mutableStateOf(emptyList<CloudQuality>())
        internal set
    var selection by mutableStateOf("")
        private set
    val url get() = cloudQualityUrl(defaultUrl, selection)
    val selectedId get() = selection.ifEmpty { choices.firstOrNull { it.id != "original" }?.id.orEmpty() }

    fun select(id: String) {
        if (id != selectedId && choices.any { it.id == id }) selection = id
    }

    fun fallback(): Boolean {
        val next = cloudQualityFallback(selection) ?: return false
        if (choices.none { it.id != "original" }) return false
        selection = next
        return true
    }
}

@Composable
internal fun rememberCloudPlayback(
    defaultUrl: String?,
    load: suspend () -> List<CloudQuality>,
): CloudPlayback {
    val state = remember(defaultUrl) { CloudPlayback(defaultUrl) }
    LaunchedEffect(state) {
        if (defaultUrl?.endsWith("/cloud/index.m3u8") == true) {
            state.choices = load()
        }
    }
    return state
}
