package io.github.antemeri.nozcast.ui.screens.settings

import io.github.antemeri.nozcast.settings.ServerConnection
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ServerFormTest {
    private val saved = ServerConnection("https://nozcast.example.com/".toHttpUrl(), "noz_test")

    @Test
    fun `le jeton enregistre ne part jamais vers un autre serveur`() {
        assertNull(saved.tokenFor("https://autre.example.com/".toHttpUrl()))
        assertNull(null.tokenFor("https://nozcast.example.com/".toHttpUrl()))
        assertEquals("noz_test", saved.tokenFor("https://nozcast.example.com:8443/".toHttpUrl()))
    }

    @Test
    fun `le jeton enregistre ne quitte pas une connexion chiffree`() {
        assertNull(saved.tokenFor("http://nozcast.example.com/".toHttpUrl()))
    }

    @Test
    fun `le formulaire s'ouvre sans adresse inventee`() = assertEquals("", SettingsUiState().address)
}
