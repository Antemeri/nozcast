package io.github.antemeri.nozcast.data

import kotlinx.coroutines.runBlocking
import io.github.antemeri.nozcast.data.api.NewPodcast
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.Request
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test
import java.util.concurrent.TimeUnit
import kotlin.time.Duration.Companion.milliseconds

/** Parle à un faux serveur lancé sur le PC le temps du test. */
class ServerClientTest {
    private val server = MockWebServer()
    private val other = MockWebServer()
    private val client = ServerClient()
    private lateinit var connection: ServerConnection

    @Before
    fun start() {
        server.start()
        other.start()
        connection = ServerConnection(server.url("/"), "noz_test")
    }

    @After
    fun stop() {
        server.close()
        other.close()
    }

    private fun answer(code: Int, body: String) = server.enqueue(MockResponse(code = code, body = body))

    private fun statusError(): LoadError? = runBlocking {
        var error: LoadError? = null
        loading(onError = { error = it }) { client.api(connection).status() }
        error
    }

    @Test
    fun `envoie le jeton et lit la reponse, meme avec un champ inconnu`() = runBlocking {
        answer(200, """{"version":"1","podcast_count":52,"episode_count":9,"downloaded_count":6,"nouveau":true}""")
        assertEquals(52, client.api(connection).status().podcastCount)
        val request = server.takeRequest()
        assertEquals("/api/v1/status", request.url.encodedPath)
        assertEquals("Bearer noz_test", request.headers["Authorization"])
    }

    @Test
    fun `lit tout l'etat du serveur, et reste lisible sans les details`() = runBlocking {
        answer(
            200,
            """{"version":"1.4","podcast_count":52,"paused_count":3,"episode_count":1840,"downloaded_count":6,
               "pending_count":12,"failed_count":2,"feed_error_count":1,"downloaded_bytes":3400000000,
               "free_bytes":212000000000,"downloads_error":"dossier absent"}""",
        )
        val full = client.api(connection).status()
        assertEquals(3, full.pausedCount)
        assertEquals(12, full.pendingCount)
        assertEquals(212_000_000_000L, full.freeBytes)
        assertEquals("dossier absent", full.downloadsError)

        answer(200, """{"version":"1","podcast_count":1,"episode_count":2,"downloaded_count":0}""")
        val old = client.api(connection).status()
        assertEquals(-1L, old.freeBytes)
        assertNull(old.downloadsError)
    }

    @Test
    fun `une demande refusee n'est pas un flux illisible`() {
        answer(422, """{"error":"flux illisible"}""")
        assertEquals(LoadError.BadFeed, statusError())
        answer(400, """{"error":"keep_last only applies in the automatic mode"}""")
        assertEquals(LoadError.BadRequest, statusError())
    }

    @Test
    fun `une reponse vide est un succes`() {
        server.enqueue(MockResponse(code = 204))
        var error: LoadError? = null
        val done = runBlocking { loading(onError = { error = it }) { client.api(connection).deleteBookmark(1) } }
        assertEquals(Unit, done)
        assertNull(error)
    }

    @Test
    fun `n'envoie que les filtres choisis`() = runBlocking {
        answer(200, """{"episodes":[],"total":0}""")
        client.api(connection).episodes(podcastId = 3, listening = "unplayed", limit = 60)
        assertEquals("podcast_id=3&listening=unplayed&limit=60&offset=0", server.takeRequest().url.encodedQuery)
    }

    @Test
    fun `n'envoie jamais le jeton a un autre serveur`() {
        val http = client.http { connection }
        other.enqueue(MockResponse(code = 200))
        http.newCall(Request.Builder().url(other.url("/image")).build()).execute().close()
        assertNull(other.takeRequest().headers["Authorization"])
    }

    @Test
    fun `une redirection vers un autre serveur ne reçoit pas le jeton`() {
        server.enqueue(MockResponse.Builder().code(302).setHeader("Location", other.url("/login")).build())
        other.enqueue(MockResponse(code = 200, body = "<html>"))
        assertEquals(LoadError.NotNozcast, statusError())
        assertNull(other.takeRequest().headers["Authorization"])
    }

    @Test
    fun `attend plus longtemps quand le serveur va lire une page ou tout un episode`() = runBlocking {
        val podcast = """{"id":9,"title":"P","cover_url":"/c","episode_count":0,"downloaded_count":0,"to_hear_count":0}"""
        fun late(body: String) =
            server.enqueue(MockResponse.Builder().headersDelay(900, TimeUnit.MILLISECONDS).body(body).build())
        val api = ServerClient(answerWithin = 300.milliseconds).api(connection)
        val page = NewPodcast("https://example.org/phare")

        late(podcast)
        assertEquals(9L, api.addPodcast(page).id)
        late(podcast)
        assertEquals(9L, api.previewPodcast(page).id)
        late("""{"levels":[5]}""")
        assertEquals(listOf(5), api.waveform(7).levels)
        repeat(3) {
            val names = server.takeRequest().headers.names()
            assertEquals("rien de plus n'est envoyé", emptyList<String>(), names.filter { it.contains("patience", ignoreCase = true) })
        }

        // Toutes les autres demandes gardent le délai habituel.
        late("""{"version":"1","podcast_count":1,"episode_count":2,"downloaded_count":0}""")
        var error: LoadError? = null
        loading(onError = { error = it }) { api.status() }
        assertEquals(LoadError.Timeout, error)
    }

    @Test
    fun `explique les echecs`() {
        answer(401, """{"error":"non authentifié"}""")
        assertEquals(LoadError.Unauthorized, statusError())
        answer(404, "")
        assertEquals(LoadError.NotNozcast, statusError())
        answer(503, """{"error":"base indisponible"}""")
        assertEquals(LoadError.Server, statusError())
        answer(200, "<!doctype html><title>Connexion</title>")
        assertEquals(LoadError.NotNozcast, statusError())
        server.close()
        assertEquals(LoadError.Refused, statusError())
    }
}
