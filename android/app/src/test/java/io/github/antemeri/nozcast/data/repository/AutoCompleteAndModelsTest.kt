package io.github.antemeri.nozcast.data.repository

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import io.github.antemeri.nozcast.data.api.BookmarkList
import io.github.antemeri.nozcast.data.api.Me
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.parseServerUrl
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class AutoCompleteAndModelsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun shouldAutoCompleteRespectsPercentAndTwoMinuteCap() {
        // 30 min episode (1,800,000 ms), 95% threshold = 1,710,000 ms (90 s remaining <= 120 s).
        assertFalse(AccountRepository.shouldAutoComplete(1_680_000L, 1_800_000L, 95))
        assertTrue(AccountRepository.shouldAutoComplete(1_710_000L, 1_800_000L, 95))

        // 2 h episode (7,200,000 ms), 95% = 360 s remaining (> 120 s cap -> must NOT finish yet).
        assertFalse(AccountRepository.shouldAutoComplete(6_900_000L, 7_200_000L, 95))
        // 100 s remaining (<= 120 s and >= 95%) -> finishes!
        assertTrue(AccountRepository.shouldAutoComplete(7_100_000L, 7_200_000L, 95))

        // Disabled (0%) never auto-completes.
        assertFalse(AccountRepository.shouldAutoComplete(1_799_000L, 1_800_000L, 0))

        // Unknown duration (0) never auto-completes.
        assertFalse(AccountRepository.shouldAutoComplete(500_000L, 0L, 95))
    }

    @Test
    fun decodesFavoriteBookmarkAndAutoCompleteFieldsWithDefaults() {
        val oldMe = json.decodeFromString<Me>("""{"name":"alice","is_admin":true}""")
        assertEquals(95, oldMe.autoCompletePercent)

        val newMe = json.decodeFromString<Me>("""{"name":"alice","is_admin":false,"auto_complete_percent":90}""")
        assertEquals(90, newMe.autoCompletePercent)

        val pod = json.decodeFromString<Podcast>(
            """{"id":1,"title":"L'Heure du Phare","cover_url":"","episode_count":10,"downloaded_count":5,"to_hear_count":2,"is_favorite":true}"""
        )
        assertTrue(pod.isFavorite)

        val bms = json.decodeFromString<BookmarkList>(
            """{"bookmarks":[{"id":7,"episode_id":42,"position_seconds":125.5,"note":"Passage clé","created_at":"2026-12-21T10:00:00Z"}]}"""
        )
        assertEquals(1, bms.bookmarks.size)
        assertEquals(125.5, bms.bookmarks[0].positionSeconds, 0.01)
        assertEquals("Passage clé", bms.bookmarks[0].note)
    }

    @Test
    fun offlineAccountClaimPreservesZeroAutoCompleteWhileRealAccountSwitchClearsIt() = runBlocking {
        // Serveur injoignable (hors ligne) : port fermé sur localhost.
        val offlineUrl = parseServerUrl("http://127.0.0.1:1")!!
        val unmigrated = ServerConnection(offlineUrl, "noz_alice", account = null, accountKnown = false)
        val claimedAlice = ServerConnection(offlineUrl, "noz_alice", account = "alice", accountKnown = true)
        val bob = ServerConnection(offlineUrl, "noz_bob", account = "bob", accountKnown = true)

        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val store = PreferenceDataStoreFactory.create(scope = scope) {
                folder.newFile("settings.preferences_pb")
            }
            store.edit {
                it[stringPreferencesKey("account_name")] = "alice"
                it[intPreferencesKey("account_auto_complete")] = 0
            }

            val states = MutableStateFlow<ConnectionState>(ConnectionState.Ready(unmigrated))
            val repo = AccountRepository(
                store = store,
                server = ServerAccess(ServerClient()) { (states.value as? ConnectionState.Ready)?.connection },
                connectionStates = states,
                scope = scope,
                networkBack = emptyFlow(),
            )
            assertEquals(0, repo.autoCompletePercent.first { it == 0 })
            assertEquals("alice", repo.userName.first { it == "alice" })

            // Rattachement hors ligne (claimAccount) : même adresse et même jeton, seuls account/accountKnown changent
            states.value = ConnectionState.Ready(claimedAlice)
            // Laisse passer le traitement DataStore éventuel
            store.data.first()
            assertEquals("Le seuil 0 ne doit pas repasser à 95", 0, repo.autoCompletePercent.value)
            assertEquals("alice", repo.userName.value)

            // Vrai changement de compte (vers Bob, toujours hors ligne) : doit effacer le nom et le seuil d'Alice
            states.value = ConnectionState.Ready(bob)
            assertEquals(
                AccountRepository.DEFAULT_AUTO_COMPLETE,
                repo.autoCompletePercent.first { it == AccountRepository.DEFAULT_AUTO_COMPLETE },
            )
            assertNull(repo.userName.first { it == null })
        } finally {
            scope.cancel()
        }
    }
}
