package io.github.antemeri.nozcast.data

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.data.db.DownloadDao
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.repository.AudioFiles
import io.github.antemeri.nozcast.data.repository.DownloadRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.SocketEffect
import okhttp3.OkHttpClient
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private class MemoryDownloads : DownloadDao {
    val rows = linkedMapOf<Long, Download>()
    var onUpdate: () -> Unit = {}

    override fun watch(server: String): Flow<List<Download>> = emptyFlow()
    override suspend fun find(server: String, episodeId: Long) = rows[episodeId]
    override suspend fun waiting(server: String) = rows.values.filter { it.state == Download.WAITING }
    override suspend fun put(download: Download) { rows[download.episode.episodeId] = download }
    override suspend fun delete(server: String, episodeId: Long) { rows.remove(episodeId) }
    override suspend fun update(
        server: String, episodeId: Long, state: String, bytes: Long, total: Long, etag: String?,
    ): Int {
        val row = rows[episodeId] ?: return 0
        rows[episodeId] = row.copy(state = state, bytes = bytes, total = total, etag = etag)
        onUpdate()
        return 1
    }

    override suspend fun countForServer(serverKey: String, serverPrefix: String, episodeId: Long): Int =
        rows.values.count {
            it.episode.episodeId == episodeId && (it.server == serverKey || it.server.startsWith(serverPrefix))
        }
}

class DownloadRepositoryTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val web = MockWebServer()
    private val dao = MemoryDownloads()
    private val audio = ByteArray(300_000) { (it % 251).toByte() }
    private lateinit var files: AudioFiles
    private lateinit var key: String
    private lateinit var downloads: DownloadRepository

    /** Épisodes dont la copie vient d'arriver, avec le nombre de demandes déjà faites au serveur. */
    private val arrived = mutableListOf<Pair<Long, Int>>()

    @Before
    fun start() {
        web.start()
        val connection = ServerConnection(web.url("/"), "noz_test")
        key = connection.key
        files = AudioFiles(folder.root)
        downloads = DownloadRepository(
            ServerAccess(ServerClient()) { connection }, dao, files, OkHttpClient(), onAdded = {},
            onArrived = { arrived += it to web.requestCount }, now = { 0 },
        )
    }

    @After
    fun stop() = web.close()

    private suspend fun ask(id: Long = 7) = downloads.add(key, EpisodeCard(id, 1, "E", "P", null, null, 60_000))

    private fun answer(bytes: ByteArray, code: Int = 200) = MockResponse.Builder()
        .code(code)
        .setHeader("ETag", "\"abc\"")
        .setHeader("Content-Type", "audio/mpeg")
        .body(Buffer().write(bytes))

    @Test
    fun `garde le fichier entier, retrouve par son adresse`() = runBlocking {
        web.enqueue(answer(audio).build())
        ask()
        assertTrue(downloads.run())

        assertEquals(Download.DONE, dao.rows[7]?.state)
        val file = files.find(web.url("/api/v1/episodes/7/audio").toString())
        assertArrayEquals(audio, file?.readBytes())
        assertNull(files.find(web.url("/api/v1/episodes/8/audio").toString()))
        assertNull(files.find("https://other.example.com/api/v1/episodes/7/audio"))
    }

    @Test
    fun `reprend un fichier coupe la ou il en etait`() = runBlocking {
        web.enqueue(answer(audio).onResponseBody(SocketEffect.ShutdownConnection).build())
        ask()
        assertFalse(downloads.run())
        assertEquals(Download.WAITING, dao.rows[7]?.state)
        assertNull(files.find(web.url("/api/v1/episodes/7/audio").toString()))
        val have = files.partial(key, 7).length().toInt()
        assertTrue("rien n'a été gardé", have in 1 until audio.size)

        web.takeRequest()
        web.enqueue(answer(audio.copyOfRange(have, audio.size), code = 206).build())
        assertTrue(downloads.run())
        val request = web.takeRequest()
        assertEquals("bytes=$have-", request.headers["Range"])
        assertEquals("\"abc\"", request.headers["If-Range"])
        assertArrayEquals(audio, files.complete(key, 7).readBytes())
        assertEquals(audio.size.toLong(), dao.rows[7]?.total)
    }

    @Test
    fun `recommence du debut si le fichier du serveur a change`() = runBlocking {
        files.partial(key, 7).apply { parentFile?.mkdirs() }.writeBytes(ByteArray(500))
        ask()
        dao.rows[7] = dao.rows.getValue(7).copy(etag = "\"ancien\"")
        web.enqueue(answer(audio).build())
        assertTrue(downloads.run())
        assertArrayEquals(audio, files.complete(key, 7).readBytes())
    }

    @Test
    fun `retirer pendant le telechargement ne laisse rien`() = runBlocking {
        web.enqueue(answer(audio).build())
        ask()
        dao.onUpdate = { dao.rows.remove(7) }
        assertTrue(downloads.run())
        assertFalse(files.partial(key, 7).exists())
        assertFalse(files.complete(key, 7).exists())
    }

    @Test
    fun `un fichier absent du serveur est un echec definitif`() = runBlocking {
        web.enqueue(MockResponse(code = 404))
        ask()
        assertTrue(downloads.run())
        assertEquals(Download.FAILED, dao.rows[7]?.state)

        web.enqueue(answer(audio).build())
        ask() // « réessayer »
        assertTrue(downloads.run())
        assertEquals(Download.DONE, dao.rows[7]?.state)
    }

    @Test
    fun `ce qui accompagne l'audio attend que toutes les copies soient la`() = runBlocking {
        web.enqueue(answer(audio).build())
        web.enqueue(MockResponse(code = 404))
        web.enqueue(MockResponse(code = 503))
        web.enqueue(answer(audio).build())
        for (id in 7L..10L) ask(id)
        assertFalse(downloads.run())
        assertEquals("ni l'échec ni la copie remise à plus tard", listOf(7L to 4, 10L to 4), arrived)
    }

    @Test
    fun `une page web n'est pas prise pour de l'audio`() = runBlocking {
        web.enqueue(MockResponse.Builder().code(200).setHeader("Content-Type", "text/html").body("<html>").build())
        ask()
        assertFalse(downloads.run())
        assertEquals(Download.WAITING, dao.rows[7]?.state)
        assertFalse(files.complete(key, 7).exists())
    }

    @Test
    fun `retire la copie du telephone`() = runBlocking {
        web.enqueue(answer(audio).build())
        ask()
        downloads.run()
        downloads.remove(key, 7)
        assertFalse(files.complete(key, 7).exists())
        assertTrue(dao.rows.isEmpty())
        assertEquals(1, web.requestCount) // rien n'est demandé au serveur
    }
}
