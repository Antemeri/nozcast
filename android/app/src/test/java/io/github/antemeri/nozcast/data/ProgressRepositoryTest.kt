package io.github.antemeri.nozcast.data

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.db.ProgressDao
import io.github.antemeri.nozcast.data.db.ProgressRevision
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.epochMs
import io.github.antemeri.nozcast.data.repository.startPosition
import io.github.antemeri.nozcast.player.PatientRetryPolicy
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/** La base du téléphone, remplacée par une simple table en mémoire. */
private class MemoryProgress : ProgressDao {
    val rows = mutableMapOf<Pair<String, Long>, LocalProgress>()
    var revision: Long? = null

    override fun watch(server: String, limit: Int): Flow<List<LocalProgress>> = emptyFlow()
    override suspend fun find(server: String, episodeId: Long) = rows[server to episodeId]
    override suspend fun pending(server: String, limit: Int) =
        rows.values.filter { it.server == server && it.pending }.sortedBy { it.updatedAt }.take(limit)

    override suspend fun put(progress: LocalProgress) {
        rows[progress.server to progress.episodeId] = progress
    }

    override suspend fun revision(server: String) = revision
    override suspend fun put(revision: ProgressRevision) {
        this.revision = revision.revision
    }
}

class ProgressRepositoryTest {
    private val server = MockWebServer()
    private val dao = MemoryProgress()
    private var now = checkNotNull(epochMs("2026-12-17T22:00:00.500Z"))
    private lateinit var connection: ServerConnection
    private lateinit var progress: ProgressRepository
    private val key get() = connection.key

    @Before
    fun start() {
        server.start()
        connection = ServerConnection(server.url("/"), "noz_test")
        progress = ProgressRepository(ServerAccess(ServerClient()) { connection }, dao) { now }
    }

    @After
    fun stop() = server.close()

    private fun answer(body: String) = server.enqueue(MockResponse(code = 200, body = body))

    private fun kept(id: Long, position: Double, at: String, played: Boolean = false) =
        """{"episode_id":$id,"position_seconds":$position,"duration_seconds":100,"played":$played,"updated_at":"$at"}"""

    @Test
    fun `previent le lecteur quand l'ecoute a continue ailleurs, et seulement dans ce cas`() = runBlocking {
        fun change(position: Int, at: String) =
            """{"episode_id":1,"position_seconds":$position,"duration_seconds":100,"played":false,"updated_at":"$at"}"""
        val received = mutableListOf<Long>()
        val listening = launch(Dispatchers.Unconfined) { progress.received.collect { received += it.positionMs } }
        progress.save(key, 1, 50_000, 100_000, played = false) // 22:00:00
        answer("""{"progress":[${change(50, "2026-12-17T22:00:00Z")}]}""")
        answer("""{"revision":1,"progress":[${change(50, "2026-12-17T22:00:00Z")}]}""")
        progress.sync()
        assertEquals(emptyList<Long>(), received)

        answer("""{"revision":2,"progress":[${change(70, "2026-12-17T22:05:00Z")}]}""")
        progress.sync()
        assertEquals(listOf(70_000L), received)
        listening.cancel()
    }

    @Test
    fun `reprend ce qui a ete ecoute ailleurs, sans ecraser plus recent`() = runBlocking {
        fun change(id: Long, position: Int, at: String) =
            """{"episode_id":$id,"position_seconds":$position,"duration_seconds":100,"played":false,"updated_at":"$at"}"""
        progress.save(key, 1, 50_000, 100_000, played = false) // 22:00:00
        answer("""{"progress":[${change(1, 50, "2026-12-17T22:00:00Z")}]}""")
        answer(
            """{"revision":42,"progress":[${change(1, 10, "2026-12-17T21:00:00Z")},
            ${change(2, 20, "2026-12-17T21:00:00Z")}]}"""
        )
        progress.sync()
        assertEquals(50_000L, dao.rows[key to 1L]?.positionMs)
        assertEquals(20_000L, dao.rows[key to 2L]?.positionMs)
        assertFalse(dao.rows.getValue(key to 2L).pending)

        answer("""{"revision":42,"progress":[]}""")
        progress.sync()
        server.takeRequest()
        assertEquals("0", server.takeRequest().url.queryParameter("since"))
        assertEquals("42", server.takeRequest().url.queryParameter("since"))
    }

    @Test
    fun `sans reseau, la position reste en attente puis part plus tard`() = runBlocking {
        progress.save(key, 7, positionMs = 42_500, durationMs = 100_000, played = false)
        server.enqueue(MockResponse(code = 503))
        assertFalse(progress.tryPush())
        assertTrue(dao.find(key, 7)!!.pending)
        server.takeRequest()

        answer("""{"progress":[${kept(7, 42.5, "2026-12-17T22:00:00Z")}]}""")
        assertTrue(progress.tryPush())
        assertFalse(dao.find(key, 7)!!.pending)
        assertEquals(42_500L, dao.find(key, 7)!!.positionMs)
        assertEquals(
            """{"progress":[{"episode_id":7,"position_seconds":42.5,"duration_seconds":100.0,""" +
                """"played":false,"updated_at":"2026-12-17T22:00:00.500Z"}]}""",
            server.takeRequest().body!!.utf8(),
        )
    }

    @Test
    fun `un episode marque a la main ne passe pas pour une ecoute, meme envoye plus tard`() = runBlocking {
        progress.save(key, 7, positionMs = 100_000, durationMs = 100_000, played = true, marked = true)
        server.enqueue(MockResponse(code = 503))
        assertFalse(progress.tryPush())
        server.takeRequest()
        answer("""{"progress":[${kept(7, 100.0, "2026-12-17T22:00:00Z", played = true)}]}""")
        assertTrue(progress.tryPush())
        assertTrue(""""marked":true""" in server.takeRequest().body!!.utf8())

        // Réécouté ensuite : c'est de nouveau une vraie écoute.
        progress.save(key, 7, 5_000, 100_000, played = false)
        answer("""{"progress":[${kept(7, 5.0, "2026-12-17T22:00:01Z")}]}""")
        assertTrue(progress.tryPush())
        assertFalse("marked" in server.takeRequest().body!!.utf8())
    }

    @Test
    fun `adopte la position du serveur si elle est plus recente`() = runBlocking {
        progress.save(key, 7, 10_000, 100_000, played = false)
        answer("""{"progress":[${kept(7, 80.0, "2026-12-17T23:00:00Z")}]}""")
        progress.push()
        assertEquals(80_000L, dao.find(key, 7)!!.positionMs)

        // L'écoute suivante l'emporte, même si l'horloge du téléphone retarde d'une heure.
        progress.save(key, 7, 81_000, 100_000, played = false)
        assertTrue(dao.find(key, 7)!!.updatedAt > epochMs("2026-12-17T23:00:00Z")!!)
    }

    @Test
    fun `un episode inconnu du serveur n'est pas renvoye sans fin`() = runBlocking {
        progress.save(key, 999, 10_000, 100_000, played = false)
        answer("""{"progress":[]}""")
        progress.push()
        assertFalse(dao.find(key, 999)!!.pending)
        assertEquals(10_000L, dao.find(key, 999)!!.positionMs)
    }

    @Test
    fun `n'envoie jamais les positions d'un autre serveur`() = runBlocking {
        progress.save("https://autre.example/", 7, 10_000, 100_000, played = false)
        progress.push()
        assertEquals(0, server.requestCount)
        assertTrue(dao.find("https://autre.example/", 7)!!.pending)
    }

    @Test
    fun `demarre a la position du telephone si le serveur ne repond pas`() = runBlocking {
        progress.save(key, 7, 42_000, 100_000, played = false)
        server.enqueue(MockResponse(code = 503))
        assertEquals(42_000L, progress.startPosition(key, 7, fallbackMs = 5_000))
    }
}

class StartPositionTest {
    private fun local(positionMs: Long, at: String, played: Boolean = false) =
        LocalProgress("s", 7, positionMs, 100_000, played, epochMs(at)!!, pending = false)

    private fun remote(position: Double, at: String?, listening: String = "in_progress") =
        Episode(7, 1, "P", "E", null, 100.0, "/i", "downloaded", listening, position, at)

    @Test
    fun `la plus recente gagne`() {
        val local = local(10_000, "2026-12-17T22:00:00.700Z")
        assertEquals(10_000L, startPosition(local, remote(50.0, "2026-12-17T21:00:00Z"), 0))
        assertEquals(50_000L, startPosition(local, remote(50.0, "2026-12-17T23:00:00Z"), 0))
        // Même seconde : le serveur arrondit, la position du téléphone est la plus précise.
        assertEquals(10_000L, startPosition(local, remote(9.0, "2026-12-17T22:00:00Z"), 0))
    }

    @Test
    fun `un episode termine repart du debut`() {
        assertEquals(0L, startPosition(local(60_000, "2026-12-17T22:00:00Z", played = true), null, 0))
        assertEquals(0L, startPosition(null, remote(100.0, "2026-12-17T22:00:00Z", "played"), 0))
        assertEquals(0L, startPosition(local(99_500, "2026-12-17T22:00:00Z"), null, 0))
    }

    @Test
    fun `sans rien savoir, garde la position affichee`() {
        assertEquals(5_000L, startPosition(null, null, 5_000))
        assertEquals(0L, startPosition(null, remote(0.0, null, "unplayed"), 5_000))
        assertNull(epochMs("hier"))
    }

    @Test
    fun `insiste sur une panne, pas sur un refus`() {
        assertTrue(listOf(500, 502, 503, 408, 429).all(PatientRetryPolicy::canPass))
        assertFalse(listOf(401, 403, 404, 410, 416).any(PatientRetryPolicy::canPass))
    }
}
