package com.call4paper.app

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import com.call4paper.app.ui.theme.AppColors
import com.call4paper.app.ui.theme.DarkColors
import com.call4paper.app.ui.theme.LightColors
import org.junit.Assert.assertTrue
import org.junit.Test

/** Every text can be read: a contrast of 4.5 or more (WCAG AA). */
class ThemeTest {
    private fun contrast(a: Color, b: Color): Float {
        val (dark, light) = listOf(a.luminance(), b.luminance()).sorted()
        return (light + 0.05f) / (dark + 0.05f)
    }

    private fun check(name: String, c: AppColors) {
        val pairs = listOf(c.paper, c.card, c.shade).flatMap { back -> listOf(c.ink, c.inkSoft, c.inkFaint).map { it to back } } +
            listOf(c.paper, c.card, c.accentSoft).map { c.accent to it } + listOf(c.accentSoft, c.warnSoft).map { c.ink to it } +
            listOf(c.good to c.goodSoft, c.warn to c.warnSoft, c.bad to c.badSoft, c.warn to c.card, c.bad to c.card, c.paper to c.ink)
        for ((text, back) in pairs) contrast(text, back).let { assertTrue("$name: $text on $back is $it", it >= 4.5f) }
    }

    @Test fun light() = check("light", LightColors)
    @Test fun dark() = check("dark", DarkColors)
}
