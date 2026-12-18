package io.github.antemeri.nozcast.ui.format

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DescriptionTest {
    @Test
    fun `un texte sans balises garde ses retours a la ligne`() =
        assertEquals("Un<br>Deux < trois", cleanDescription("Un\r\nDeux < trois\n"))

    @Test
    fun `les couleurs et les images de l'auteur sont retirees`() = assertEquals(
        "<p><a href=\"https://a.fr\">a</a></p>",
        cleanDescription("<p style=\"color:#000\"><img src='x.png'><a href=\"https://a.fr\" style='x'>a</a></p>"),
    )

    @Test
    fun `seules les pages web s'ouvrent`() {
        assertTrue(isWebLink("https://a.fr"))
        assertFalse(isWebLink("javascript:alert(1)"))
        assertFalse(isWebLink("intent://a.fr"))
        assertFalse(isWebLink("file:///data"))
    }
}
