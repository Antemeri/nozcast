package io.github.antemeri.nozcast.ui.components

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CoverTintTest {
    private val vivid = listOf(
        Color.Red, Color.Yellow, Color.Green, Color.Cyan, Color.Blue, Color.Magenta,
        Color(0xFFF26B21), Color(0xFF123456), Color(0xFFFFE0D0),
    )

    private fun contrast(text: Color, background: Color) =
        (text.luminance() + 0.05f) / (background.luminance() + 0.05f)

    @Test
    fun `le texte reste lisible sur toutes les teintes`() = vivid.forEach {
        val tint = checkNotNull(it.toTint())
        assertTrue("$it", contrast(NozcastColors.Text, tint) >= 7f)
        assertTrue("$it", contrast(NozcastColors.OnTintSecondary, tint) >= 4.5f)
    }

    @Test
    fun `la famille de couleur est gardee`() {
        val blue = checkNotNull(Color.Blue.toTint())
        assertTrue(blue.blue > blue.red && blue.blue > blue.green)
        val green = checkNotNull(Color(0xFF3C8C50).toTint())
        assertTrue(green.green > green.red && green.green > green.blue)
    }

    @Test
    fun `un gris ne donne pas de teinte`() {
        assertNull(Color.White.toTint())
        assertNull(Color.Black.toTint())
        assertNull(Color(0xFF808488).toTint())
    }
}
