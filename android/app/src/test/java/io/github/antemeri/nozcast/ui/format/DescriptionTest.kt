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

    @Test
    fun `repere les horodatages valides dans les notes`() {
        val text = "Intro (00:00), débat à 12:34, conclusion 1:05:20 et hors durée 2:00:00 ou faux 2026:12:20."
        val found = findTimestamps(text, maxSeconds = 4000)
        assertEquals(listOf(0, 12 * 60 + 34, 3600 + 5 * 60 + 20), found.map { it.seconds })
        assertEquals(listOf("00:00", "12:34", "1:05:20"), found.map { it.label })
    }

    @Test
    fun `ignore les horodatages invalides`() {
        assertEquals(emptyList<TimestampMatch>(), findTimestamps("Version 1.2:34, 12:99, 25:00:00"))
    }
}
