package com.chee.videos.core.ui

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.darkColorScheme
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

object AppChrome {
    val Canvas = Color(0xFF080E19)
    val CanvasRaised = Color(0xFF0D1625)
    val Surface = Color(0xB2172131)
    val SurfaceElevated = Color(0xCC1C2939)
    val SurfaceMuted = Color(0xCC121D2C)
    val SurfaceStrong = Color(0xFF202D3D)
    val Divider = Color(0x33D4E7FA)
    val Accent = Color(0xFF60F4D0)
    val AccentSoft = Color(0x3360F4D0)
    val AccentStrong = Color(0xFF74FFCE)
    val AccentCyan = Color(0xFF47E4EC)
    val TextPrimary = Color(0xFFF7FAFF)
    val TextSecondary = Color(0xFFD7DCE5)
    val TextMuted = Color(0xFFBDC9D9)
    val TextSubtle = Color(0xFF8D96A4)
    val Error = Color(0xFFFF8A7A)

    // Brush 是不可变值对象，按 val 单例化：get() 属性会在每次读取时新建一个渐变实例，
    // 使 background(AppChrome.PageGradient) 的 modifier 相等性失效并触发不必要的重绘。
    val ActionGradient = Brush.horizontalGradient(listOf(AccentStrong, AccentCyan))

    val PageGradient: Brush = Brush.verticalGradient(
        colors = listOf(
            Color(0xFF101C2D),
            CanvasRaised,
            Canvas,
        ),
    )

    val HeroGradient: Brush = Brush.verticalGradient(
        colors = listOf(
            Color(0xFF152C3C),
            Color(0xFF101B2D),
            Canvas,
        ),
    )

    val RadiusDp: Dp = 11.dp
    val SurfaceShape: Shape = RoundedCornerShape(RadiusDp)
    val ChipRadiusDp: Dp = 8.dp
    val ChipShape: Shape = RoundedCornerShape(ChipRadiusDp)
    val PillShape: Shape = RoundedCornerShape(999.dp)
}

val AppDarkColors = darkColorScheme(
    primary = AppChrome.Accent,
    secondary = AppChrome.AccentStrong,
    tertiary = AppChrome.AccentCyan,
    background = AppChrome.Canvas,
    surface = AppChrome.Surface,
    surfaceVariant = AppChrome.SurfaceElevated,
    onPrimary = AppChrome.Canvas,
    onSecondary = AppChrome.Canvas,
    onTertiary = AppChrome.Canvas,
    onBackground = AppChrome.TextPrimary,
    onSurface = AppChrome.TextPrimary,
    onSurfaceVariant = AppChrome.TextMuted,
    error = AppChrome.Error,
    onError = AppChrome.Canvas,
)
