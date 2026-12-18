package io.github.antemeri.nozcast.data

import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.SavedPage
import io.github.antemeri.nozcast.data.db.SavedPageDao
import io.github.antemeri.nozcast.data.repository.PageCache
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

internal class MemoryPages : SavedPageDao {
    val pages = mutableMapOf<Pair<String, String>, String>()
    override suspend fun find(server: String, name: String) = pages[server to name]
    override suspend fun put(page: SavedPage) {
        pages[page.server to page.name] = page.json
    }
    override suspend fun trim(server: String, keep: Int) = Unit
}

class PageCacheTest {
    private val server = MockWebServer()
    private val pages = MemoryPages()
    private lateinit var connection: ServerConnection
    private val repository by lazy {
        val client = ServerClient()
        PodcastRepository(ServerAccess(client) { connection }, client, PageCache(pages))
    }

    private val episode = """{"id":7,"podcast_id":3,"podcast_title":"P","title":"T","duration_seconds":60,
        "image_url":"/i","state":"downloaded","listening":"unplayed","position_seconds":0,
        "description":"<p>Bonjour</p>","champ_futur":1}"""

    @Before
    fun start() {
        server.start()
        connection = ServerConnection(server.url("/"), "noz_test")
    }

    @After
    fun stop() = server.close()

    @Test
    fun `un episode deja vu se relit sans serveur`() = runBlocking {
        assertNull(repository.savedEpisode(7))
        server.enqueue(MockResponse(code = 200, body = episode))
        repository.episode(7)
        server.close()
        assertEquals("<p>Bonjour</p>", repository.savedEpisode(7)?.second?.description)
    }

    @Test
    fun `chaque serveur et chaque filtre a sa liste`() = runBlocking {
        server.enqueue(MockResponse(code = 200, body = """{"episodes":[$episode],"total":1}"""))
        repository.episodes(3, "downloaded", null, offset = 0, limit = 60)
        assertEquals(1, repository.savedEpisodes(3, "downloaded", null)?.second?.episodes?.size)
        assertNull(repository.savedEpisodes(3, null, null))
        connection = ServerConnection("https://autre.test/".toHttpUrl(), "noz_test")
        assertNull(repository.savedEpisodes(3, "downloaded", null))
    }

    @Test
    fun `une page illisible est ignoree`() = runBlocking {
        pages.pages[connection.key to "episode/7"] = """{"id":"ancien format"}"""
        assertNull(repository.savedEpisode(7))
    }
}
