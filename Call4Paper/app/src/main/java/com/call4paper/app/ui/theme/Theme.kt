package com.call4paper.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/**
 * Every colour of the app. Paper is the background and ink the text; the accent marks
 * what can still be done. Text on its background keeps a contrast of 4.5 or more, which
 * ThemeTest checks.
 */
@Immutable
data class AppColors(
    val paper: Color,
    val card: Color,
    val shade: Color,
    val ink: Color,
    val inkSoft: Color,
    val inkFaint: Color,
    val line: Color,
    val lineStrong: Color,
    val accent: Color,
    val accentSoft: Color,
    val good: Color,
    val goodSoft: Color,
    val warn: Color,
    val warnSoft: Color,
    val bad: Color,
    val badSoft: Color
)

val LightColors = AppColors(
    paper = Color(0xFFFAF9F5),
    card = Color(0xFFFFFFFF),
    shade = Color(0xFFF1F1E8),
    ink = Color(0xFF141413),
    inkSoft = Color(0xFF44443E),
    inkFaint = Color(0xFF66665F),
    line = Color(0x1F141413),
    lineStrong = Color(0x40141413),
    accent = Color(0xFF1A56C4),
    accentSoft = Color(0xFFE3EDFC),
    good = Color(0xFF1E6B3A),
    goodSoft = Color(0xFFE4F2E8),
    warn = Color(0xFF854E00),
    warnSoft = Color(0xFFFBF0DA),
    bad = Color(0xFFB22020),
    badSoft = Color(0xFFFBE9E8)
)

val DarkColors = AppColors(
    paper = Color(0xFF1A1916),
    card = Color(0xFF232019),
    shade = Color(0xFF2E2A23),
    ink = Color(0xFFF5F3EC),
    inkSoft = Color(0xFFCECABE),
    inkFaint = Color(0xFFA5A195),
    line = Color(0x24F5F3EC),
    lineStrong = Color(0x4DF5F3EC),
    accent = Color(0xFF82A9F4),
    accentSoft = Color(0xFF22304D),
    good = Color(0xFF6BCF94),
    goodSoft = Color(0xFF1D3326),
    warn = Color(0xFFF0A94A),
    warnSoft = Color(0xFF3A2C15),
    bad = Color(0xFFF29496),
    badSoft = Color(0xFF402223)
)

private val LocalColors = staticCompositionLocalOf { LightColors }

/** The colours in use. */
val colors: AppColors
    @Composable get() = LocalColors.current

/** The same colours for the Material parts: switches, fields, dialogs, the bottom bar. */
private fun AppColors.scheme(dark: Boolean) = (if (dark) darkColorScheme() else lightColorScheme()).copy(
    primary = accent,
    onPrimary = paper,
    primaryContainer = accentSoft,
    onPrimaryContainer = accent,
    secondary = inkSoft,
    onSecondary = paper,
    secondaryContainer = accentSoft,
    onSecondaryContainer = accent,
    background = paper,
    onBackground = ink,
    surface = paper,
    onSurface = ink,
    surfaceVariant = shade,
    onSurfaceVariant = inkSoft,
    surfaceTint = Color.Transparent,
    surfaceContainerLowest = card,
    surfaceContainerLow = paper,
    surfaceContainer = card,
    surfaceContainerHigh = card,
    surfaceContainerHighest = shade,
    inverseSurface = ink,
    inverseOnSurface = paper,
    inversePrimary = accentSoft,
    outline = lineStrong,
    outlineVariant = line,
    error = bad,
    onError = paper,
    errorContainer = badSoft,
    onErrorContainer = bad
)

@Composable
fun Call4PaperTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val palette = if (dark) DarkColors else LightColors
    CompositionLocalProvider(LocalColors provides palette) {
        MaterialTheme(colorScheme = palette.scheme(dark), typography = AppTypography, content = content)
    }
}
