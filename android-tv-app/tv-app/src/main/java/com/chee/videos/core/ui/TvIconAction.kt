package com.chee.videos.core.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

@Composable
fun TvIconActionButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    iconModifier: Modifier = Modifier,
    size: Dp = 42.dp,
    iconSize: Dp = 24.dp,
    shape: Shape = CircleShape,
    containerColor: Color = AppChrome.Surface.copy(alpha = 0.62f),
    contentColor: Color = AppChrome.TextPrimary,
    focusedScale: Float = 1.1f,
    enabled: Boolean = true,
) {
    var focused by remember { mutableStateOf(false) }
    Surface(
        border = if (focused) BorderStroke(2.dp, AppChrome.TextPrimary)
            else BorderStroke(1.dp, AppChrome.TextPrimary.copy(alpha = .12f)),
        color = containerColor,
        shape = shape,
        modifier = modifier
            .size(size)
            .onFocusChanged { focused = it.hasFocus }
            .tvFocusableScaleOnly(enabled = enabled, focusedScale = focusedScale, ownsFocus = false)
            .clickable(enabled = enabled, onClick = onClick),
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                imageVector = icon,
                contentDescription = contentDescription,
                tint = contentColor,
                modifier = iconModifier.size(iconSize),
            )
        }
    }
}
