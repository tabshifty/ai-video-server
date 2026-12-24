package com.chee.videos.core.ui

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Tv
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp

@Composable
fun TvPageLoadingState(
    message: String,
    modifier: Modifier = Modifier,
) {
    TvStateContainer(modifier = modifier) {
        TvStatePanel {
            CircularProgressIndicator(
                modifier = Modifier.size(32.dp),
                color = AppChrome.Accent,
                strokeWidth = 2.5.dp,
            )
            Text(
                text = message,
                color = AppChrome.TextSecondary,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
fun TvInlineLoadingState(
    message: String,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier.padding(vertical = 8.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CircularProgressIndicator(
            modifier = Modifier.size(18.dp),
            color = AppChrome.Accent,
            strokeWidth = 2.dp,
        )
        Text(
            text = message,
            color = AppChrome.TextMuted,
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.padding(start = 8.dp),
        )
    }
}

@Composable
fun TvEmptyState(
    title: String,
    message: String,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    TvStateContainer(modifier = modifier) {
        TvStatePanel {
            TvStateIcon(Icons.Filled.Tv)
            TvStateTexts(title = title, message = message)
            TvStateActions(
                actionLabel = actionLabel,
                onAction = onAction,
                secondaryActionLabel = null,
                onSecondaryAction = null,
            )
        }
    }
}

@Composable
fun TvErrorState(
    title: String = "加载失败",
    message: String,
    actionLabel: String = "重试",
    onAction: () -> Unit,
    secondaryActionLabel: String? = null,
    onSecondaryAction: (() -> Unit)? = null,
    tertiaryActionLabel: String? = null,
    onTertiaryAction: (() -> Unit)? = null,
    focusActions: Boolean = false,
    modifier: Modifier = Modifier,
) {
    TvStateContainer(modifier = modifier) {
        TvStatePanel {
            TvStateIcon(Icons.Filled.Warning, tint = AppChrome.Error)
            TvStateTexts(title = title, message = message)
            TvStateActions(
                actionLabel = actionLabel,
                onAction = onAction,
                secondaryActionLabel = secondaryActionLabel,
                onSecondaryAction = onSecondaryAction,
                tertiaryActionLabel = tertiaryActionLabel,
                onTertiaryAction = onTertiaryAction,
                focusActions = focusActions,
            )
        }
    }
}

@Composable
private fun TvStateContainer(
    modifier: Modifier,
    content: @Composable () -> Unit,
) {
    Box(
        modifier = modifier.fillMaxSize(),
        contentAlignment = Alignment.Center,
    ) {
        content()
    }
}

@Composable
private fun TvStatePanel(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        color = AppChrome.SurfaceElevated,
        shape = AppChrome.SurfaceShape,
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 28.dp, vertical = 24.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp),
            content = content,
        )
    }
}

@Composable
private fun TvStateIcon(
    imageVector: ImageVector,
    tint: Color = AppChrome.TextMuted,
) {
    Icon(
        imageVector = imageVector,
        contentDescription = null,
        tint = tint,
        modifier = Modifier.size(36.dp),
    )
}

@Composable
private fun TvStateTexts(title: String, message: String) {
    Text(
        text = title,
        color = AppChrome.TextPrimary,
        style = MaterialTheme.typography.titleMedium,
        fontWeight = FontWeight.SemiBold,
        textAlign = TextAlign.Center,
    )
    Text(
        text = message,
        color = AppChrome.TextSecondary,
        style = MaterialTheme.typography.bodyMedium,
        textAlign = TextAlign.Center,
    )
}

@Composable
@OptIn(ExperimentalLayoutApi::class)
private fun TvStateActions(
    actionLabel: String?,
    onAction: (() -> Unit)?,
    secondaryActionLabel: String?,
    onSecondaryAction: (() -> Unit)?,
    tertiaryActionLabel: String? = null,
    onTertiaryAction: (() -> Unit)? = null,
    focusActions: Boolean = false,
) {
    if (actionLabel == null || onAction == null) {
        return
    }
    val hasSecondaryAction = secondaryActionLabel != null && onSecondaryAction != null
    val hasTertiaryAction = tertiaryActionLabel != null && onTertiaryAction != null
    val focus = remember { List(3) { FocusRequester() } }
    if (focusActions) {
        LaunchedTvInitialFocus(actionLabel) { focus.first().tryRequestFocus() }
    }
    val buttons = if (focusActions) focus.take(1 + listOf(hasSecondaryAction, hasTertiaryAction).count { it }) else emptyList()
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        TvStateActionButton(
            focus = buttons, index = 0,
            text = actionLabel,
            onClick = onAction,
            icon = Icons.Filled.Refresh,
            tone = TvActionButtonTone.Primary,
        )
        if (hasSecondaryAction) {
            val secondaryAction = onSecondaryAction
            if (secondaryAction != null) {
                TvStateActionButton(
                    focus = buttons, index = 1,
                    text = secondaryActionLabel.orEmpty(),
                    onClick = secondaryAction,
                    icon = Icons.Filled.Info,
                )
            }
        }
        if (hasTertiaryAction) {
            val tertiaryAction = onTertiaryAction
            if (tertiaryAction != null) {
                TvStateActionButton(
                    focus = buttons, index = if (hasSecondaryAction) 2 else 1,
                    text = tertiaryActionLabel.orEmpty(),
                    onClick = tertiaryAction,
                    icon = Icons.Filled.Tv,
                )
            }
        }
    }
}

@Composable
private fun TvStateActionButton(
    focus: List<FocusRequester>,
    index: Int,
    text: String,
    onClick: () -> Unit,
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    tone: TvActionButtonTone = TvActionButtonTone.Secondary,
) {
    var focused by remember { mutableStateOf(false) }
    var armed by remember { mutableStateOf(false) }
    val modifier = if (focus.isEmpty()) Modifier else Modifier
        .focusRequester(focus[index])
        .onFocusChanged {
            focused = it.hasFocus
            if (!focused) armed = false
        }
        .onPreviewKeyEvent { event ->
            val down = event.type == KeyEventType.KeyDown
            when {
                isTvPressKey(event.key) -> {
                    if (down) armed = true
                    else if (armed) {
                        armed = false
                        onClick()
                    }
                    true
                }
                event.key == Key.DirectionRight || event.key == Key.DirectionLeft -> {
                    val next = index + if (event.key == Key.DirectionRight) 1 else -1
                    if (down) focus.getOrNull(next)?.tryRequestFocus()
                    true
                }
                else -> false
            }
        }
        .then(if (focused) Modifier.border(2.dp, Color.White, AppChrome.PillShape) else Modifier)
    TvActionButton(text = text, onClick = onClick, icon = icon, tone = tone, modifier = modifier)
}
