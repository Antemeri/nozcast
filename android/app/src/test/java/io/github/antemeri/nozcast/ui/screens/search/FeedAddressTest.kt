package io.github.antemeri.nozcast.ui.screens.search

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Une adresse collée s'ajoute telle quelle ; un mot se cherche. */
class FeedAddressTest {
    @Test
    fun `reconnait une adresse de flux, espaces autour ignores`() {
        assertEquals("https://example.org/phare/feed.xml", "  https://example.org/phare/feed.xml \n".asFeedAddress())
        assertEquals("http://example.org:8080/rss", "http://example.org:8080/rss".asFeedAddress())
        assertEquals("HTTPS://EXAMPLE.ORG", "HTTPS://EXAMPLE.ORG".asFeedAddress())
    }

    @Test
    fun `un mot ou une phrase n'est pas une adresse`() {
        assertNull("l'heure du phare".asFeedAddress())
        assertNull("https".asFeedAddress())
        assertNull("https://".asFeedAddress())
        assertNull("https://example.org/un flux".asFeedAddress())
        assertNull("ftp://example.org/feed".asFeedAddress())
    }

    @Test
    fun `une adresse ne lance pas de recherche`() {
        val address = SearchUiState(query = "https://example.org/feed.xml")
        assertFalse(address.active)
        assertEquals("https://example.org/feed.xml", address.feedAddress)
        assertTrue(SearchUiState(query = "phare").active)
    }
}
