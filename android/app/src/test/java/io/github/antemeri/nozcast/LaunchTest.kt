package io.github.antemeri.nozcast

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/** Ce que Android ou une autre appli peut faire ouvrir : une liste fermée, et rien d'autre. */
class LaunchTest {
    private fun shared(text: String?) = (launchOf("android.intent.action.SEND", sharedText = text) as Launch.Search).text

    private fun spoken(words: String?) = launchOf("android.media.action.MEDIA_PLAY_FROM_SEARCH", spokenWords = words)

    @Test
    fun eachActionOpensOnePlace() {
        assertEquals(Launch.Player, launchOf("io.github.antemeri.nozcast.OPEN_PLAYER"))
        assertEquals(Launch.Resume, launchOf("io.github.antemeri.nozcast.RESUME"))
        assertEquals(Launch.Queue, launchOf("io.github.antemeri.nozcast.QUEUE"))
        assertEquals(Launch.Inbox, launchOf("io.github.antemeri.nozcast.INBOX"))
        assertEquals(Launch.News, launchOf("io.github.antemeri.nozcast.NEWS"))
        assertEquals(Launch.Search(""), launchOf("io.github.antemeri.nozcast.SEARCH"))
    }

    @Test
    fun anythingElseOnlyOpensTheApp() {
        assertNull(launchOf(null))
        assertNull(launchOf("android.intent.action.MAIN"))
        assertNull(launchOf("android.intent.action.VIEW", sharedText = "https://example.org", spokenWords = "phare"))
        assertNull(launchOf("android.service.quicksettings.action.QS_TILE_PREFERENCES"))
        assertNull(launchOf("settings"))
        assertNull(launchOf("io.github.antemeri.nozcast.PODCAST/12"))
        assertNull(launchOf("io.github.antemeri.nozcast.NEWS/12"))
    }

    /** Un nom mal recopié entre les deux fichiers ne se verrait qu'en touchant le raccourci. */
    @Test
    fun everyShortcutOpensItsPlace() {
        val xml = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(File("src/main/res/xml/shortcuts.xml"))
        val shortcuts = xml.getElementsByTagName("shortcut")
        val places = (0 until shortcuts.length).associate { i ->
            val shortcut = shortcuts.item(i)
            val intent = (0 until shortcut.childNodes.length).map(shortcut.childNodes::item).single { it.nodeName == "intent" }.attributes
            assertEquals("io.github.antemeri.nozcast", intent.getNamedItem("android:targetPackage").nodeValue)
            assertEquals(MainActivity::class.java.name, intent.getNamedItem("android:targetClass").nodeValue)
            shortcut.attributes.getNamedItem("android:shortcutId").nodeValue to
                launchOf(intent.getNamedItem("android:action").nodeValue)
        }
        assertEquals(
            mapOf("resume" to Launch.Resume, "queue" to Launch.Queue, "inbox" to Launch.Inbox, "search" to Launch.Search("")),
            places,
        )
    }

    @Test
    fun aSharedTextGivesItsFirstAddress() {
        assertEquals("https://podcasts.apple.com/fr/podcast/phare/id42?i=7", shared("https://podcasts.apple.com/fr/podcast/phare/id42?i=7"))
        assertEquals("https://example.org/a", shared("Écoute « La tempête » :\nhttps://example.org/a\nhttps://example.org/b"))
        assertEquals("http://example.org/feed", shared("Lien:http://example.org/feed"))
        assertEquals("HTTPS://Example.org/Feed", shared("HTTPS://Example.org/Feed"))
    }

    @Test
    fun theSentenceAroundAnAddressIsNotPartOfIt() {
        assertEquals("https://example.org/phare", shared("À écouter : https://example.org/phare."))
        assertEquals("https://example.org/phare", shared("«https://example.org/phare», dit Alice"))
        assertEquals("https://example.org/phare", shared("La tempête (https://example.org/phare)"))
        assertEquals("https://example.org/phare_(radio)", shared("Voir https://example.org/phare_(radio), puis"))
        assertEquals("https://example.org/?a=1&b=2", shared("<https://example.org/?a=1&b=2>"))
    }

    @Test
    fun aTextWithoutAddressIsSearched() {
        assertEquals("L'Heure du Phare Radio Phare", shared("  L'Heure du Phare\n\n Radio Phare "))
        assertEquals("https://", shared("https://"))
        assertEquals("", shared(null))
        assertEquals("", shared("  \n"))
    }

    @Test
    fun aLongTextIsCut() {
        val text = shared("phare ".repeat(100))
        assertTrue("${text.length}", text.length in 50..100)
        assertEquals(text.trim(), text)
    }

    @Test
    fun aSpokenRequestIsListenedTo() {
        assertEquals(Launch.Listen("L'Heure du Phare"), spoken(" L'Heure du Phare "))
        assertEquals("rien de précis : la suite", Launch.Resume, spoken(""))
        assertEquals(Launch.Resume, spoken("  "))
        assertEquals(Launch.Resume, spoken(null))
    }
}
