package io.github.antemeri.nozcast.data

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.db.QueueChange
import io.github.antemeri.nozcast.data.db.QueueDao
import io.github.antemeri.nozcast.data.db.QueueItem
import io.github.antemeri.nozcast.data.repository.QueueRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

private class MemoryQueue : QueueDao {
    var items = emptyList<QueueItem>()
    val changes = mutableListOf<QueueChange>()
    private var nextId = 1L

    override fun watch(server: String): Flow<List<QueueItem>> = emptyFlow()
    override suspend fun items(server: String) = items
    override suspend fun clear(server: String) { items = emptyList() }
    override suspend fun insert(items: List<QueueItem>) { this.items += items }
    override suspend fun insert(change: QueueChange) { changes += change.copy(id = nextId++) }
    override suspend fun changes(server: String) = changes.toList()
    override suspend fun forget(id: Long) { changes.removeAll { it.id == id } }
}

/** Faux serveur qui tient une vraie file, comme un vrai serveur. */
private class QueueServer : Dispatcher() {
    var queue = listOf<Long>()
    var known = setOf(1L, 2L, 3L, 4L)
    var down = false

    override fun dispatch(request: RecordedRequest): MockResponse {
        if (down) return MockResponse(code = 503)
        val numbers = Regex("\\d+").findAll(request.body?.utf8().orEmpty()).map { it.value.toLong() }.toList()
        when (request.method) {
            "POST" -> if (numbers.first() in known) queue = queue - numbers.first() + numbers.first() else return missing
            "DELETE" -> queue = queue - request.url.pathSegments.last().toLong()
            "PUT" -> if (known.containsAll(numbers)) queue = numbers else return missing
            else -> return MockResponse(
                code = 200,
                body = """{"episodes":[${queue.joinToString(",", transform = ::episode)}],"total":${queue.size}}""",
            )
        }
        return MockResponse(code = 204)
    }

    private val missing = MockResponse(code = 404, body = """{"error":"episode not found"}""")

    private fun episode(id: Long) = """{"id":$id,"podcast_id":1,"podcast_title":"P","title":"E$id","link":"",
        "duration_seconds":60,"type":"full","image_url":"/i","state":"downloaded","listening":"unplayed",
        "position_seconds":0,"queued":true}"""
}

class QueueRepositoryTest {
    private val web = MockWebServer()
    private val remote = QueueServer()
    private val dao = MemoryQueue()
    private var unsent = 0
    private lateinit var key: String
    private lateinit var queue: QueueRepository

    @Before
    fun start() {
        web.dispatcher = remote
        web.start()
        val connection = ServerConnection(web.url("/"), "noz_test")
        key = connection.key
        queue = QueueRepository(ServerAccess(ServerClient()) { connection }, dao) { unsent++ }
    }

    @After
    fun stop() = web.close()

    private fun card(id: Long) = EpisodeCard(id, 1, "E$id", "P", null, null, 60_000)
    private val local get() = dao.items.map { it.episode.episodeId }

    @Test
    fun `ajoute, deplace et retire des deux cotes`() = runBlocking {
        queue.add(key, card(1))
        queue.add(key, card(2))
        queue.add(key, card(3))
        queue.reorder(key, listOf(3, 1, 2))
        queue.remove(key, 1)

        assertEquals(listOf(3L, 2L), remote.queue)
        assertEquals(listOf(3L, 2L), local)
        assertEquals(0, unsent)
    }

    @Test
    fun `sans reseau, garde les changements puis les rejoue`() = runBlocking {
        remote.down = true
        queue.add(key, card(1))
        queue.add(key, card(2))
        queue.reorder(key, listOf(2, 1))
        assertEquals(listOf(2L, 1L), local)
        assertEquals(3, unsent)

        remote.down = false
        remote.queue = listOf(4) // ajouté entre-temps depuis l'interface web
        queue.sync()
        assertEquals(listOf(2L, 1L, 4L), remote.queue)
        assertEquals(listOf(2L, 1L, 4L), local)
        assertTrue(dao.changes.isEmpty())
    }

    @Test
    fun `un episode disparu du serveur ne bloque pas les suivants`() = runBlocking {
        remote.known = setOf(2)
        queue.add(key, card(9))
        queue.add(key, card(2))
        assertEquals(listOf(2L), remote.queue)
        assertEquals(listOf(2L), local)
    }

    @Test
    fun `ne demande rien au serveur pour un episode qui n'est pas dans la file`() = runBlocking {
        queue.remove(key, 1)
        assertEquals(0, web.requestCount)
    }
}
