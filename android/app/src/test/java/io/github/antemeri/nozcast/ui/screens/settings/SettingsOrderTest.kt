package io.github.antemeri.nozcast.ui.screens.settings

import io.github.antemeri.nozcast.data.LoadError
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsOrderTest {
    private val details = ServerDetails("1.4.0", 52, 3, 1840, 6, 3_400_000_000L, 12, 2, 1, 212_000_000_000L, problem = null)
    private val connected = SettingsUiState(
        loaded = true, host = "nozcast.example.com", tokenSaved = true, check = ServerCheck.Ok(52, 6, details),
    )
    private val failed = connected.copy(check = ServerCheck.Failed(LoadError.Unreachable))
    private val broken = connected.copy(check = ServerCheck.Ok(52, 6, details.copy(problem = "read-only file system")))

    @Test
    fun theServerComesFirstWhenItNeedsSomething() {
        assertTrue("no server yet", SettingsUiState(loaded = true).serverFirst)
        assertTrue("the connection fails", failed.serverFirst)
        assertTrue("the server reports a problem", broken.serverFirst)
    }

    @Test
    fun theServerStaysDownWhenAllIsWell() {
        // Deux téléchargements abandonnés et un flux en erreur : à voir dans son état, pas une urgence.
        assertFalse(connected.serverFirst)
        assertFalse("an old server says nothing of itself", connected.copy(check = ServerCheck.Ok(52, 6)).serverFirst)
        assertFalse("still checking", connected.copy(check = ServerCheck.Checking).serverFirst)
    }

    @Test
    fun nothingMovesBeforeTheSettingsAreRead() = assertFalse(SettingsUiState().serverFirst)

    @Test
    fun theFormOpensWhereTheSectionIs() {
        assertFalse(connected.copy(editing = true).serverFirst)
        // La vérification échoue pendant la saisie : le formulaire ne part pas sous les doigts.
        assertFalse(failed.copy(editing = true).serverFirst)
    }

    @Test
    fun theFormHidesTheFiguresOfTheServer() {
        assertEquals(details, connected.details)
        assertNull(connected.copy(editing = true).details)
        assertNull(failed.details)
        assertNull(SettingsUiState(loaded = true).details)
    }
}
