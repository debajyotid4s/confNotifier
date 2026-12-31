package com.call4paper.app.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.call4paper.app.R

// One file per weight: Android 7 cannot use variable fonts. All three are under the SIL
// Open Font License.
private val Serif = FontFamily(Font(R.font.source_serif_semibold, FontWeight.SemiBold))
private val Sans = FontFamily(
    Font(R.font.inter_regular, FontWeight.Normal),
    Font(R.font.inter_medium, FontWeight.Medium),
    Font(R.font.inter_semibold, FontWeight.SemiBold)
)
private val Mono = FontFamily(Font(R.font.plex_mono_medium, FontWeight.Medium))

private fun serif(size: Int, line: Int) =
    TextStyle(fontFamily = Serif, fontWeight = FontWeight.SemiBold, fontSize = size.sp, lineHeight = line.sp, letterSpacing = (-0.2).sp)

private fun sans(size: Int, line: Int, weight: FontWeight = FontWeight.Normal) =
    TextStyle(fontFamily = Sans, fontWeight = weight, fontSize = size.sp, lineHeight = line.sp, letterSpacing = 0.sp)

private fun mono(size: Int, line: Int) =
    TextStyle(fontFamily = Mono, fontWeight = FontWeight.Medium, fontSize = size.sp, lineHeight = line.sp, letterSpacing = 0.sp)

/** Serif for titles, Inter for reading. Dates and numbers use [MonoText]. */
val AppTypography = Typography(
    headlineLarge = serif(32, 38),
    headlineMedium = serif(26, 32),
    headlineSmall = serif(22, 28),
    titleLarge = serif(20, 26),
    titleMedium = serif(18, 24),
    titleSmall = sans(15, 20, FontWeight.SemiBold),
    bodyLarge = sans(16, 24),
    bodyMedium = sans(15, 22),
    bodySmall = sans(13, 18),
    labelLarge = sans(15, 20, FontWeight.Medium),
    labelMedium = sans(13, 16, FontWeight.Medium),
    labelSmall = sans(12, 16, FontWeight.Medium)
)

object MonoText {
    /** The days left on a conference page. */
    val huge = mono(56, 60)
    /** The days left on a card. */
    val big = mono(28, 32)
    /** The next deadline on a card. */
    val date = mono(20, 26)
    val body = mono(14, 20)
    /** Section labels, written in capitals. */
    val label = mono(12, 16).copy(letterSpacing = 0.8.sp)
}
