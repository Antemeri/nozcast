package io.github.antemeri.nozcast.data

import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.EpisodeList
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.PodcastList
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.repository.NewsRepository
import io.github.antemeri.nozcast.settings.AlertScope
import io.github.antemeri.nozcast.settings.AlertSettings
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.with
import java.io.File
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import mockwebserver3.SocketEffect
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Des passages complets, avec de vraies requêtes vers un faux serveur : ce qui est signalé, et ce qui ne l'est pas. */
class NewsRepositoryTest {
    /** [toHear] : faux pour un épisode écouté, ignoré, en file ou en playlist. */
    private data class Row(val id: Long, val podcast: Long, val toHear: Boolean = true)

    @get:Rule
    val folder = TemporaryFolder()

    private val phare = Podcast(1, "L'Heure du Phare", "/c/1", episodeCount = 1, downloadedCount = 1, toHearCount = 1, isFavorite = true)
    private val tides = Podcast(2, "Code & Marées", "/c/2", episodeCount = 1, downloadedCount = 1, toHearCount = 1)
    private var podcasts = listOf(phare, tides)
    private var rows = listOf(Row(1, 1), Row(2, 2), Row(3, 1))
    private var failure: MockResponse? = null
    private val asked = CopyOnWriteArrayList<String>()
    private var afterRequest: (Int) -> Unit = {}

    private val library = object : Dispatcher() {
        override fun dispatch(request: RecordedRequest): MockResponse {
            val url = request.url
            asked += "${url.encodedPath}?${url.query.orEmpty()}"
            failure?.let { return it }
            val body = if (url.encodedPath == "/api/v1/podcasts") {
                Json.encodeToString(PodcastList(podcasts))
            } else {
                val inbox = url.queryParameter("inbox") == "true"
                val found = rows.filter { row -> (row.toHear || !inbox) && podcasts.any { it.id == row.podcast && !it.paused } }
                Json.encodeToString(EpisodeList(found.sortedByDescending { it.id }.map(::episode), found.size))
            }
            afterRequest(asked.size)
            return MockResponse(body = body)
        }
    }

    private fun episode(row: Row) = Episode(
        row.id, row.podcast, podcasts.first { it.id == row.podcast }.title, "Épisode ${row.id}", durationSeconds = 600.0,
        imageUrl = "/i/${row.id}", state = "downloaded", listening = "unplayed", positionSeconds = 0.0,
    )

    private val web = MockWebServer().apply { dispatcher = library }
    private val otherWeb = MockWebServer().apply { dispatcher = library }
    private lateinit var connection: ServerConnection
    private lateinit var news: NewsRepository
    private val file get() = File(folder.root, "news.json")

    /** Ce que montre le téléphone, et combien de fois la notification a été touchée. */
    private var screen = emptyList<EpisodeCard>()
    private var touched = 0
    private val shown get() = screen.map { it.episodeId }

    private val all = AlertSettings(AlertScope.Subscriptions)
    private val favorites = AlertSettings(AlertScope.Favorites)

    @Before
    fun start() {
        web.start()
        otherWeb.start()
        connection = ServerConnection(web.url("/"), "noz_test")
        news = NewsRepository(
            ServerAccess(ServerClient()) { connection }, file, isShown = { screen.isNotEmpty() }, show = { screen = it; touched++ },
        )
    }

    @After
    fun stop() {
        web.close()
        otherWeb.close()
    }

    private fun pass(alerts: AlertSettings = all): LoadError? = runBlocking {
        var error: LoadError? = null
        loading(onError = { error = it }) { news.check(alerts) }
        error
    }

    private fun arrives(id: Long, podcast: Long, toHear: Boolean = true) { rows = rows + Row(id, podcast, toHear) }
    private fun leavesTheInbox(id: Long) { rows = rows.map { if (it.id == id) it.copy(toHear = false) else it } }
    private fun current() = runBlocking { news.current() }

    @Test
    fun theFirstPassOnlyRemembers() {
        assertNull(current())
        assertNull(pass())
        assertEquals("rien de tout ça n'est nouveau", 0, touched)
        assertEquals(3L, current()?.lastId)
        assertEquals(setOf(1L, 2L), current()?.podcasts)
    }

    @Test
    fun whatComesNextIsAnnounced() {
        pass()
        arrives(4, 1)
        assertNull(pass())
        val image = web.url("/i/4")
        assertEquals(
            listOf(EpisodeCard(4, 1, "Épisode 4", "L'Heure du Phare", "$image?size=small", "$image", 600_000)), screen,
        )
        assertEquals("pour l'ouvrir et l'écouter", screen, current()?.episodes)
    }

    @Test
    fun itAsksTheServerForLittle() {
        pass()
        assertEquals(
            listOf(
                "/api/v1/podcasts?",
                "/api/v1/episodes?order=newest&subscribed=true&since_days=7&limit=50&offset=0",
                "/api/v1/episodes?order=newest&inbox=true&since_days=7&limit=200&offset=0",
            ),
            asked,
        )
    }

    @Test
    fun onlyTheWaitedPodcasts() {
        pass(favorites)
        arrives(4, 2)
        pass(favorites)
        assertEquals("pas un favori", emptyList<Long>(), shown)
        arrives(5, 1)
        arrives(6, 2)
        val chosen = favorites.with(connection.key, 1, PodcastAlert.Never).with(connection.key, 2, PodcastAlert.Always)
        pass(chosen)
        assertEquals(listOf(6L), shown)
    }

    @Test
    fun aWiderSettingDoesNotBringOldEpisodes() {
        pass(favorites)
        arrives(4, 2)
        pass(favorites)
        pass(all)
        assertEquals(0, touched)
    }

    @Test
    fun aPodcastJustAddedIsSilentOnce() {
        pass()
        podcasts = podcasts + tides.copy(id = 3, title = "Le Serveur du Placard")
        arrives(4, 3)
        arrives(5, 3)
        pass()
        assertEquals("ses anciens épisodes", 0, touched)
        arrives(6, 3)
        pass()
        assertEquals(listOf(6L), shown)
    }

    @Test
    fun aNotificationStillThereFillsUp() {
        pass()
        arrives(4, 1)
        pass()
        arrives(5, 2)
        pass()
        assertEquals("le plus récent d'abord", listOf(5L, 4L), shown)
        pass()
        assertEquals("rien n'a changé : on n'y touche pas", 2, touched)
    }

    @Test
    fun oneSwipedAwayDoesNotComeBack() {
        pass()
        arrives(4, 1)
        pass()
        screen = emptyList()
        pass()
        assertEquals(1, touched)
        arrives(5, 2)
        pass()
        assertEquals(listOf(5L), shown)
    }

    @Test
    fun whatIsHeardLeaves() {
        pass()
        arrives(4, 1)
        arrives(5, 2)
        pass()
        leavesTheInbox(5)
        pass()
        assertEquals(listOf(4L), shown)
        leavesTheInbox(4)
        pass()
        assertEquals("plus rien à annoncer : elle disparaît", emptyList<Long>(), shown)
        assertEquals(3, touched)
        pass()
        assertEquals(3, touched)
    }

    @Test
    fun aPodcastNoLongerWaitedLeaves() {
        pass()
        arrives(4, 1)
        arrives(5, 2)
        pass()
        pass(favorites)
        assertEquals(listOf(4L), shown)
    }

    @Test
    fun anEpisodePutBackIsNotNew() {
        pass()
        arrives(4, 1, toHear = false) // mis en file avant le passage
        pass()
        rows = rows.map { it.copy(toHear = true) } // puis retiré de la file
        pass()
        assertEquals(0, touched)
    }

    /** Une demande après l'autre : l'épisode qui arrive entre deux est annoncé une fois, et une seule. */
    @Test
    fun anEpisodeThatArrivesDuringAPassIsNotLost() {
        for (moment in 1..3) {
            rows = listOf(Row(1, 1))
            screen = emptyList()
            touched = 0
            runBlocking { news.forget() }
            pass()
            touched = 0
            asked.clear()
            afterRequest = { if (it == moment) arrives(2, 1) }
            pass()
            afterRequest = {}
            pass()
            assertEquals("après la demande $moment", listOf(2L), shown)
            assertEquals("après la demande $moment", 1, touched)
        }
    }

    /** Bibliothèque refaite à la même adresse : ses numéros repartent de 1. */
    @Test
    fun aServerStartedAfreshIsHeardAgain() {
        rows = listOf(Row(29_000, 1))
        pass()
        rows = listOf(Row(1, 1), Row(2, 2))
        pass()
        assertEquals(0, touched)
        arrives(3, 1)
        pass()
        assertEquals(listOf(3L), shown)
    }

    @Test
    fun aFailureChangesNothing() {
        pass()
        arrives(4, 1)
        pass()
        val before = current()
        arrives(5, 1)
        val failures = mapOf(
            MockResponse(code = 503) to LoadError.Server,
            MockResponse(code = 401, body = """{"error":"unauthorized"}""") to LoadError.Unauthorized,
            MockResponse(body = "<html>Bienvenue sur ce Wi-Fi</html>") to LoadError.NotNozcast,
            MockResponse.Builder().onResponseStart(SocketEffect.CloseSocket()).build() to LoadError.Unreachable,
        )
        for ((answer, error) in failures) {
            failure = answer
            assertEquals(error, pass())
            assertEquals(before, current())
            assertEquals(1, touched)
        }
        failure = null
        assertNull(pass())
        assertEquals("rien n'est perdu", listOf(5L, 4L), shown)
    }

    @Test
    fun anotherServerStartsOver() {
        pass()
        arrives(4, 1)
        pass()
        connection = ServerConnection(otherWeb.url("/"), "noz_autre")
        assertNull("l'épisode 4 y est un autre épisode", current())
        screen = emptyList()
        arrives(5, 1)
        pass()
        assertEquals(1, touched)
        arrives(6, 1)
        pass()
        assertEquals(listOf(6L), shown)
    }

    @Test
    fun anUnreadableMemoryStartsOver() {
        pass()
        file.writeText("{oups")
        arrives(4, 1)
        pass()
        assertEquals(0, touched)
        assertEquals(4L, current()?.lastId)
    }

    @Test
    fun forgettingTakesTheNotificationAway() {
        pass()
        arrives(4, 1)
        pass()
        runBlocking { news.forget() }
        assertEquals(emptyList<Long>(), shown)
        assertNull(current())
    }
}
