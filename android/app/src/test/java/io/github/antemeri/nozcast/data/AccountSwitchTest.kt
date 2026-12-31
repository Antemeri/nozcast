package io.github.antemeri.nozcast.data

import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.repository.AccountMigration
import io.github.antemeri.nozcast.settings.Leftover
import io.github.antemeri.nozcast.settings.LeftoverStore
import io.github.antemeri.nozcast.settings.ServerConnection
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

internal class MemoryLeftovers : LeftoverStore {
    var saved: Leftover? = null
    override suspend fun leftover() = saved
    override suspend fun setLeftover(leftover: Leftover?) { saved = leftover }
}

/** Connexion depuis les réglages alors que les données du téléphone ne sont pas encore rattachées à un compte. */
class AccountSwitchTest {
    private val web = MockWebServer()
    private val leftovers = MemoryLeftovers()
    private val url get() = web.url("/")
    private val bare get() = url.toString()

    /** Les données du téléphone, par clé de rangement. */
    private val data = mutableMapOf<String, Set<String>>()
    private lateinit var current: ServerConnection
    private var diskFull = false

    private val migration = AccountMigration(
        client = ServerClient(),
        currentConnection = { current },
        legacyAccountName = { null },
        migrateData = { from, to ->
            if (diskFull) throw IOException("disque plein")
            data.remove(from)?.let { data[to] = data[to].orEmpty() + it }
        },
        // Comme ConnectionStore : seule une connexion pas encore rattachée peut l'être.
        claimAccount = { expectedUrl, expectedToken, account ->
            val same = current.url == expectedUrl && current.token == expectedToken && !current.accountKnown
            if (same) current = current.copy(account = account.ifBlank { null }, accountKnown = true)
            same
        },
        leftovers = leftovers,
        attemptMs = 500,
    )

    @Before
    fun start() {
        web.start()
        current = ServerConnection(url, "noz_alice", account = null, accountKnown = false)
        data[bare] = setOf("écoute d'Alice")
    }

    @After
    fun stop() = web.close()

    private fun alice() = ServerConnection(url, "noz_alice", account = "alice")
    private fun bob() = ServerConnection(url, "noz_bob", account = "bob")
    private fun answer(code: Int, body: String = "") = web.enqueue(MockResponse(code = code, body = body))

    /** L'écran des réglages enregistre, puis l'appli voit la nouvelle connexion passer. */
    private suspend fun connect(connection: ServerConnection) {
        migration.switchTo(connection) { current = it }
        migration.runFor(current)
    }

    @Test
    fun `se reconnecter au meme compte deplace ses donnees`() = runBlocking {
        connect(alice())
        assertEquals(mapOf(alice().key to setOf("écoute d'Alice")), data.toMap())
        assertEquals(alice(), current)
        assertNull(leftovers.saved)
    }

    @Test
    fun `les donnees sont deja la quand la nouvelle connexion est enregistree`() = runBlocking {
        var seen: Set<String>? = null
        migration.switchTo(alice()) { seen = data[it.key]; current = it }
        assertEquals(setOf("écoute d'Alice"), seen)
    }

    @Test
    fun `changer de compte rattache d'abord l'ancien avec son jeton`() = runBlocking {
        answer(200, """{"name":"alice","is_admin":true}""")
        connect(bob())
        assertEquals("Bearer noz_alice", web.takeRequest(1, TimeUnit.SECONDS)?.headers?.get("Authorization"))
        assertEquals(mapOf(alice().key to setOf("écoute d'Alice")), data.toMap())
        assertEquals(bob(), current)
    }

    @Test
    fun `compte quitte sans rattachement, ses donnees reviennent avec lui et jamais a un autre`() = runBlocking {
        answer(500)
        connect(bob())
        assertEquals("Rien pour Bob", mapOf(bare to setOf("écoute d'Alice")), data.toMap())
        val kept = checkNotNull(leftovers.saved)
        assertFalse("Le jeton ne doit pas être gardé en clair", "noz_alice" in kept.toString())

        // Un autre jeton : rien ne prouve que c'est la même personne.
        connect(ServerConnection(url, "noz_carole", account = "carole"))
        assertEquals(mapOf(bare to setOf("écoute d'Alice")), data.toMap())

        data[bob().key] = setOf("écoute de Bob")
        connect(alice())
        assertEquals(
            mapOf(alice().key to setOf("écoute d'Alice"), bob().key to setOf("écoute de Bob")),
            data.toMap(),
        )
        assertNull(leftovers.saved)
    }

    @Test
    fun `si le deplacement echoue, il est refait au prochain demarrage`() = runBlocking {
        diskFull = true
        connect(alice())
        assertEquals(alice(), current)
        assertEquals(setOf("écoute d'Alice"), data[bare])

        diskFull = false
        migration.runFor(current)
        assertEquals(mapOf(alice().key to setOf("écoute d'Alice")), data.toMap())
        assertNull(leftovers.saved)
    }

    @Test
    fun `un ancien serveur muet ne bloque pas le changement`() = runBlocking {
        val before = System.nanoTime() // aucune réponse en file : /me reste sans réponse
        connect(bob())
        assertTrue((System.nanoTime() - before) / 1_000_000 < 4_000)
        assertEquals(bob(), current)
        assertNotNull(leftovers.saved)
    }

    @Test
    fun `un vieux serveur sans compte garde ses donnees ou elles sont`() = runBlocking {
        connect(ServerConnection(url, "noz_alice", account = null))
        assertEquals(mapOf(bare to setOf("écoute d'Alice")), data.toMap())
        assertEquals(bare, current.key)
    }
}
