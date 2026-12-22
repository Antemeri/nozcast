package io.github.antemeri.nozcast.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.luminance
import io.github.antemeri.nozcast.settings.AppTheme
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import org.junit.After
import org.junit.Assert.assertTrue
import org.junit.Test

class BackdropTest {
    @After
    fun backToDefaultTheme() = NozcastColors.applyTheme(AppTheme.Night)

    /** Contraste d'un onglet non choisi, quand [behind] passe derrière lui sous un voile d'opacité [veil]. */
    private fun tabContrast(behind: Color, veil: Float): Float {
        val background = NozcastColors.Background.copy(alpha = veil).compositeOver(behind)
        return (NozcastColors.TextTertiary.luminance() + 0.05f) / (background.luminance() + 0.05f)
    }

    /** Le pire cas : une grande pochette blanche. Le flou la ramène à [BlurCeiling]. */
    @Test
    fun `les onglets se lisent sur une pochette blanche dans tous les themes`() {
        for (theme in AppTheme.entries) {
            NozcastColors.applyTheme(theme)
            for ((behind, veil) in listOf(BlurCeiling to VeilOnBlur, Color.White to VeilAlone)) {
                val icon = tabContrast(behind, veil.atIcons)
                val label = tabContrast(behind, veil.atLabels)
                assertTrue("icône, $theme : $icon", icon >= 3f)
                assertTrue("libellé, $theme : $label", label >= 4.5f)
            }
        }
    }
}
