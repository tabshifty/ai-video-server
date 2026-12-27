package com.chee.videos.feature.tv

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.chee.videos.core.ui.AppChrome
import com.chee.videos.core.ui.LaunchedTvInitialFocus
import com.chee.videos.core.ui.TvActionButton
import com.chee.videos.core.ui.TvActionButtonTone
import com.chee.videos.core.ui.tryRequestFocus
import com.chee.videos.core.util.UrlBuilder
import com.chee.videos.tv.BuildConfig
import com.chee.videos.tv.TvQrCodeEncoder
import java.util.Locale

@Composable
internal fun TvUpdateHost(
    model: TvUpdateViewModel, baseUrl: String, token: String, homeVisible: Boolean,
) {
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val currentToken by rememberUpdatedState(token)
    val session = remember(baseUrl, token) { screensaverSessionKey(baseUrl, token) }
    DisposableEffect(model, session) {
        onDispose { model.dismiss() }
    }
    LaunchedEffect(model, session, lifecycle) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            try {
                snapshotFlow { currentToken }.collect { model.foreground(baseUrl, it) }
            } finally {
                model.background()
            }
        }
    }

    // 异步结果等回到目录再提示，不能抢走播放器或远程投放的遥控焦点。
    val state by model.state.collectAsStateWithLifecycle()
    val visible = state ?: return
    if (!homeVisible) return
    if (LocalTvScreensaverController.current?.showing?.collectAsStateWithLifecycle()?.value == true) return
    TvUpdateDialog(
        visible, baseUrl,
        download = { model.download(baseUrl, token) },
        retry = { model.manualCheck(baseUrl, token) },
        dismiss = model::dismiss,
    )
}

@Composable
private fun TvUpdateDialog(
    state: TvUpdateUi, baseUrl: String, download: () -> Unit, retry: () -> Unit, dismiss: () -> Unit,
) {
    val context = LocalContext.current
    val screensaver = LocalTvScreensaverController.current
    var allowed by remember { mutableStateOf(false) }
    if (state is TvUpdateUi.Ready) {
        LifecycleResumeEffect(state.file) {
            allowed = context.canInstallTvUpdate()
            onPauseOrDispose { }
        }
    }
    val update = when (state) {
        is TvUpdateUi.Offer -> state.update
        is TvUpdateUi.Ready -> state.update
        else -> null
    }
    var manualTitle by remember(state::class) { mutableStateOf<String?>(null) }
    val close = { if (manualTitle != null) manualTitle = null else dismiss() }
    Dialog(onDismissRequest = close, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        val focus = remember { FocusRequester() }
        LaunchedTvInitialFocus(state::class, manualTitle, allowed) { focus.tryRequestFocus() }
        Column(
            Modifier.width(480.dp).background(AppChrome.CanvasRaised, AppChrome.SurfaceShape).padding(26.dp)
                .onPreviewKeyEvent {
                    screensaver?.userActivity()
                    false
                },
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            val title = manualTitle ?: when {
                state is TvUpdateUi.Offer -> "发现新版本 ${state.update.release.versionName}"
                state is TvUpdateUi.Ready -> "安装包已校验"
                state is TvUpdateUi.Downloading -> if (state.percent == 100) "正在校验安装包" else "正在下载更新  ${state.percent}%"
                else -> "检查更新"
            }
            Text(title, color = AppChrome.TextPrimary, style = MaterialTheme.typography.headlineSmall,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (manualTitle != null && update != null) {
                TvManualDownload(baseUrl, update)
                TvActionButton("返回", close, Modifier.focusRequester(focus))
                return@Column
            }
            val version = "当前版本 ${BuildConfig.VERSION_NAME}"
            val details = when (state) {
                TvUpdateUi.Checking -> "正在检查新版本…"
                is TvUpdateUi.Message -> state.text
                is TvUpdateUi.Offer -> state.update.release.releaseNotes.orEmpty().trim()
                is TvUpdateUi.Downloading -> ""
                is TvUpdateUi.Ready -> if (allowed) "选择安装更新后，请在系统安装界面确认。"
                    else "请在系统设置中允许「家用视频 TV」安装未知应用，然后返回这里继续安装。"
            }
            val metadata = if (update != null) {
                val size = String.format(Locale.ROOT, "%.1f MB", update.apk.fileSize / 1048576.0)
                "$version  →  ${update.release.versionName}   ·   $size   ·   ${update.apk.abi}"
            } else version
            Text(metadata, color = AppChrome.Accent, style = MaterialTheme.typography.bodyLarge,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (details.isNotEmpty()) {
                Text(details, color = AppChrome.TextSecondary, style = MaterialTheme.typography.bodyLarge,
                    maxLines = 5, overflow = TextOverflow.Ellipsis)
            }
            if (state is TvUpdateUi.Downloading) {
                LinearProgressIndicator(progress = { state.percent / 100f }, modifier = Modifier.fillMaxWidth())
            }
            Row(horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                val first = Modifier.focusRequester(focus)
                when {
                    state is TvUpdateUi.Offer -> TvActionButton("下载更新", download, first)
                    state is TvUpdateUi.Ready -> TvActionButton(if (allowed) "安装更新" else "去授权", {
                        try {
                            if (allowed) context.openTvInstaller(state.file) else context.openTvInstallSettings()
                        } catch (_: Exception) {
                            manualTitle = if (allowed) "无法启动安装器，请手动更新" else "无法打开授权页，请手动更新"
                        }
                    }, first)
                    state is TvUpdateUi.Message && state.retry -> TvActionButton("重试", retry, first)
                    else -> {
                        TvActionButton(if (state is TvUpdateUi.Message) "知道了" else "取消", dismiss, first)
                        return@Row
                    }
                }
                TvActionButton("稍后再说", dismiss, tone = TvActionButtonTone.Secondary)
                if (update != null) {
                    TvActionButton("手机扫码", { manualTitle = "手动更新" }, tone = TvActionButtonTone.Secondary)
                }
            }
        }
    }
}

@Composable
private fun TvManualDownload(baseUrl: String, update: TvUpdateResult.Available) {
    val url = remember(baseUrl) { UrlBuilder.tvAppDownloadPage(baseUrl) }
    val qr = remember(url) { runCatching { TvQrCodeEncoder.encodeImage(url, 320) }.getOrNull() }
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(18.dp)) {
        if (qr != null) Image(qr, "家庭下载页二维码", Modifier.size(142.dp))
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("用手机扫码登录家庭下载页，下载 ${update.release.versionName} 的 ${update.apk.abi} 安装包，再通过 U 盘等方式在电视上安装。",
                color = AppChrome.TextPrimary, style = MaterialTheme.typography.bodyLarge)
            Text(url, color = AppChrome.TextMuted, style = MaterialTheme.typography.bodySmall,
                maxLines = 3, overflow = TextOverflow.Ellipsis)
        }
    }
}
