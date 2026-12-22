package io.github.antemeri.nozcast.data

import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.PodcastSettings
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.repository.PageCache
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test

/** Ajout d'un podcast : les vraies requêtes, vers un faux serveur. */
class FollowTest {
    private val server = MockWebServer()

    @Before
    fun start() = server.start()

    @After
    fun stop() = server.close()

    private val repository by lazy {
        val client = ServerClient()
        val connection = ServerConnection(server.url("/"), "noz_test")
        PodcastRepository(ServerAccess(client) { connection }, client, PageCache(MemoryPages()))
    }

    private fun answer(code: Int, body: String) = server.enqueue(MockResponse(code = code, body = body))

    private fun podcast(subscribed: Boolean) = """{"id":9,"title":"P","cover_url":"/c","paused":${!subscribed},
        "subscribed":$subscribed,"download_mode":"manual","max_new_per_check":5,"check_every_minutes":60,
        "episode_count":0,"downloaded_count":0,"to_hear_count":0}"""

    @Test
    fun `s'abonne a un nouveau podcast sans le reactiver`() = runBlocking {
        answer(201, podcast(subscribed = true))
        assertEquals(9L, repository.follow("https://example.com/flux?a=1&b=2").id)
        assertEquals("""{"feed_url":"https://example.com/flux?a=1&b=2"}""", server.takeRequest().body?.utf8())
        assertEquals(1, server.requestCount)
    }

    @Test
    fun `abonne un podcast connu mais sans abonnement`() = runBlocking {
        answer(200, podcast(subscribed = false))
        answer(200, podcast(subscribed = true))
        assertEquals(true, repository.follow("https://example.com/flux").isSubscribed)
        server.takeRequest()
        assertEquals("/api/v1/podcasts/9/subscribe", server.takeRequest().url.encodedPath)
    }

    @Test
    fun `un serveur plus ancien se reconnait a paused`() {
        val old = """{"id":9,"title":"P","cover_url":"/c","paused":true,
            "episode_count":0,"downloaded_count":0,"to_hear_count":0}"""
        val podcast = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }
            .decodeFromString(io.github.antemeri.nozcast.data.api.Podcast.serializer(), old)
        assertEquals(false, podcast.isSubscribed)
        assertEquals("auto", podcast.downloadMode)
    }

    @Test
    fun `n'envoie que les reglages changes`() = runBlocking {
        answer(200, podcast(subscribed = true))
        repository.updateSettings(9, PodcastSettings(downloadMode = "stream"))
        val request = server.takeRequest()
        assertEquals("PATCH", request.method)
        assertEquals("/api/v1/podcasts/9/settings", request.url.encodedPath)
        assertEquals("""{"download_mode":"stream"}""", request.body?.utf8())
    }

    @Test
    fun `tout telecharger rend le nombre d'episodes mis en file`() = runBlocking {
        answer(200, """{"queued":12}""")
        assertEquals(12, repository.downloadAll(9))
        assertEquals("/api/v1/podcasts/9/download-all", server.takeRequest().url.encodedPath)
    }

    @Test
    fun `un compte membre qui touche a la bibliotheque est refuse`() = runBlocking {
        answer(403, """{"error":"admin only"}""")
        var error: LoadError? = null
        loading(onError = { error = it }) { repository.follow("https://example.com/flux") }
        assertEquals(LoadError.Forbidden, error)
    }

    @Test
    fun `lit les groupes et filtre les episodes d'un groupe`() = runBlocking {
        answer(200, """{"groups":[{"id":4,"name":"Veilleurs","download_mode":null,"episodes":80}]}""")
        val group = repository.groups(9).groups.single()
        assertEquals("Veilleurs", group.name)
        assertEquals(null, group.downloadMode)
        answer(200, """{"episodes":[],"total":0}""")
        repository.episodes(9, null, null, 0, 20, groupId = -1)
        server.takeRequest()
        assertEquals("-1", server.takeRequest().url.queryParameter("group_id"))
    }

    @Test
    fun `une adresse de flux refusee se lit comme un flux illisible`() = runBlocking {
        answer(400, """{"error":"invalid feed URL"}""")
        var failure: LoadFailure? = null
        loadingDetailed(onError = { failure = it }) { repository.follow("https://example.com/flux") }
        assertEquals(LoadError.BadFeed, failure?.error)
        assertEquals(true, failure?.detail?.contains("invalid feed URL"))
    }

    @Test
    fun `explique un flux illisible`() = runBlocking {
        answer(422, """{"error":"unreadable feed"}""")
        var error: LoadError? = null
        loading(onError = { error = it }) { repository.follow("https://example.com/flux") }
        assertEquals(LoadError.BadFeed, error)
    }
}
