package io.github.antemeri.nozcast.settings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class ServerConnectionTest {
    private fun parsed(text: String) = parseServerUrl(text)?.display()

    @Test
    fun `ajoute https, ou http sur le reseau local`() {
        assertEquals("https://nozcast.example.com", parsed("nozcast.example.com"))
        assertEquals("http://10.0.0.5:8080", parsed("10.0.0.5:8080"))
        assertEquals("http://172.16.0.4", parsed("172.16.0.4"))
        assertEquals("https://172.32.0.4", parsed("172.32.0.4")) // adresse publique
    }

    @Test
    fun `respecte le protocole tape`() {
        assertEquals("https://10.0.0.5", parsed("https://10.0.0.5"))
        assertEquals("http://exemple.fr", parsed("http://exemple.fr"))
    }

    @Test
    fun `nettoie une adresse copiee du navigateur`() {
        assertEquals("https://nozcast.example.com", parsed("  https://nozcast.example.com/podcasts/3?a=b#c "))
    }

    @Test
    fun `refuse ce qui n'est pas une adresse`() {
        assertNull(parsed(""))
        assertNull(parsed("mon serveur"))
        assertNull(parsed("ftp://nozcast.example.com"))
    }

    @Test
    fun `le jeton n'apparait pas dans les journaux`() {
        val connection = ServerConnection(parseServerUrl("nozcast.example.com")!!, "noz_example")
        assertFalse("noz_example" in connection.toString())
    }
}
