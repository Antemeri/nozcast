package io.github.antemeri.nozcast.player

import androidx.media3.common.MediaItem
import io.github.antemeri.nozcast.data.MemoryPages
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.repository.PageCache
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.plain
import kotlinx.coroutines.runBlocking
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.CopyOnWriteArrayList

/** Quel épisode lancer quand personne ne l'a touché du doigt : de vraies requêtes, vers un faux serveur. */
class EpisodeFinderTest {
    private data class Row(
        val id: Long, val podcast: Long, val title: String, val listening: String = "unplayed", val at: String? = null,
        val playable: Boolean = true, val description: String = "",
    )

    /** Du plus récent au plus ancien. */
    private var rows = listOf(
        Row(90, 1, "La tempête de jeudi", listening = "played", at = "2026-12-20T08:00:00Z"),
        Row(80, 1, "Une nuit sans lune"),
        Row(75, 2, "Un port vide", playable = false),
        Row(70, 2, "Brume sur la baie"),
        Row(60, 1, "La gardienne du phare", listening = "in_progress", at = "2026-12-01T08:00:00Z"),
        Row(50, 2, "Le vieux moteur"),
    )
    private val podcasts = mapOf(1L to "L'Heure du Phare", 2L to "Code & Marées")
    private var phone = OnPhone()

    private val asked = CopyOnWriteArrayList<String>()
    private val server = MockWebServer()
    private val finder by lazy {
        val client = ServerClient()
        val connection = ServerConnection(server.url("/"), "noz_test")
        val repository = PodcastRepository(ServerAccess(client) { connection }, client, PageCache(MemoryPages()))
        EpisodeFinder(repository) { phone }
    }

    private val library = object : Dispatcher() {
        override fun dispatch(request: RecordedRequest): MockResponse {
            val url = request.url
            asked += "${url.encodedPath}?${url.query.orEmpty()}"
            if (url.encodedPath == "/api/v1/podcasts") {
                val list = podcasts.map { (id, title) ->
                    """{"id":$id,"title":"$title","cover_url":"/c","subscribed":true,"episode_count":3,"downloaded_count":3,"to_hear_count":1}"""
                }
                return MockResponse(body = """{"podcasts":[${list.joinToString()}]}""")
            }
            val words = url.queryParameter("search")?.plain()?.split(" ").orEmpty()
            val found = rows.filter { row ->
                url.queryParameter("podcast_id").let { it == null || it.toLong() == row.podcast } &&
                    url.queryParameter("listening").let { it == null || it == row.listening } &&
                    words.all { word -> "${row.title} ${row.description}".plain().split(" ").any { it.startsWith(word) } }
            }.map { row ->
                """{"id":${row.id},"podcast_id":${row.podcast},"podcast_title":"${podcasts[row.podcast]}","title":"${row.title}",
                    "duration_seconds":600,"image_url":"/i","state":"${if (row.playable) "downloaded" else "missing"}",
                    "listening":"${row.listening}","position_seconds":${if (row.listening == "in_progress") 60 else 0}
                    ${row.at?.let { ""","listened_at":"$it"""" }.orEmpty()}}"""
            }
            return MockResponse(body = """{"episodes":[${found.joinToString()}],"total":${found.size}}""")
        }
    }

    @Before
    fun start() {
        server.dispatcher = library
        server.start()
    }

    @After
    fun stop() = server.close()

    private fun onPhone(id: Long, title: String = "Épisode $id", podcast: Long = 1): EpisodeUi = SampleData.resume[0]
        .copy(id = id, podcastId = podcast, title = title, listening = Listening.Unplayed, positionSeconds = 0)

    private fun heard(id: Long, seconds: Int = 60, played: Boolean = false, atMs: Long = System.currentTimeMillis()) =
        id to LocalProgress("s", id, seconds * 1000L, 600_000, played, atMs, pending = true)

    private fun named(words: String) = runBlocking { finder.named(words)?.id }
    private fun toResume() = runBlocking { finder.toResume()?.id }

    // --- Une phrase dite à voix haute ---

    @Test
    fun aPodcastGivesTheEpisodeAlreadyStarted() {
        assertEquals(60L, named("l'heure du phare"))
        assertTrue("aucun titre à chercher : $asked", asked.none { "search=" in it })
    }

    @Test
    fun otherwiseItsNewestEpisodeNotHeardYet() {
        assertEquals("75 n'a pas de son", 70L, named("Code et Marées"))
        rows = rows.map { if (it.id == 60L) it.copy(listening = "played") else it }
        assertEquals(80L, named("L'Heure du Phare"))
        rows = rows.map { it.copy(listening = "played") }
        assertNull("tout est écouté", named("L'Heure du Phare"))
    }

    @Test
    fun anEpisodeIsSearchedByTheServer() {
        assertEquals("même déjà écouté", 90L, named("l'épisode la tempête de jeudi"))
        assertTrue("$asked", asked.any { "search=tempete de jeudi" in it })
        assertEquals(50L, named("le vieux moteur de code et marées"))
    }

    @Test
    fun nothingFoundIsNothingPlayed() {
        phone = OnPhone(last = onPhone(80))
        assertNull(named("la cuisine moléculaire"))
    }

    @Test
    fun aVagueRequestResumes() {
        phone = OnPhone(last = onPhone(80))
        assertEquals(80L, named("un podcast"))
        asked.clear()
        assertEquals(80L, named("  "))
        assertEquals("rien à demander au serveur", emptyList<String>(), asked)
    }

    @Test
    fun whatWasHeardOnThePhoneIsNewerThanTheServer() {
        phone = OnPhone(progress = mapOf(heard(60, played = true)))
        assertEquals("60 vient d'être terminé ici", 80L, named("l'heure du phare"))
        phone = OnPhone(progress = mapOf(heard(80, seconds = 200)))
        assertEquals("80 vient d'être commencé ici", 80L, named("l'heure du phare"))
        assertEquals(200, runBlocking { finder.named("l'heure du phare")?.positionSeconds })
    }

    @Test
    fun withoutServerThePhoneAnswers() {
        named("l'heure du phare") // l'appli a déjà vu la bibliothèque
        server.close()
        assertEquals("sans copie, l'épisode commencé", 60L, named("l'heure du phare"))
        phone = OnPhone(copies = listOf(onPhone(30, "Au large"), onPhone(80, "Une nuit sans lune")))
        assertEquals("la copie la plus récente", 80L, named("l'heure du phare"))
        assertEquals(30L, named("au large"))
        assertEquals("gardé dans la liste de l'accueil", 70L, named("brume sur la baie"))
        phone = OnPhone(queue = listOf(onPhone(20, "Ceux qui réparent les bateaux", podcast = 2)))
        assertEquals(20L, named("ceux qui réparent les bateaux"))
        assertNull(named("la cuisine moléculaire"))
    }

    @Test
    fun withoutServerNorMemoryNothingIsFound() {
        server.close()
        assertNull(named("l'heure du phare"))
        assertNull(toResume())
    }

    // --- Reprendre ---

    @Test
    fun theLastEpisodeOfThePhoneIsResumedAtOnce() {
        phone = OnPhone(last = onPhone(80), progress = mapOf(heard(80, seconds = 90)))
        assertEquals(80L, toResume())
        assertEquals(80L, runBlocking { finder.last()?.id })
        assertEquals(90, runBlocking { finder.toResume()?.positionSeconds })
        assertEquals("sans rien demander au serveur", emptyList<String>(), asked)
    }

    @Test
    fun onceFinishedTheOneStartedElsewhereIsNext() {
        phone = OnPhone(last = onPhone(80), progress = mapOf(heard(80, played = true)))
        assertNull(runBlocking { finder.last() })
        assertEquals(60L, toResume())
        server.close()
        assertEquals("d'après la dernière liste reçue", 60L, toResume())
        phone = OnPhone(progress = mapOf(heard(60, played = true)))
        assertNull("terminé ici depuis", toResume())
    }

    // --- La recherche d'Android Auto ---

    private fun search(text: String) = runBlocking { finder.search(text) }.let { (podcasts, episodes) ->
        podcasts.map { it.id } to episodes.map { it.id }
    }

    @Test
    fun theCarSearchesPodcastsAndEpisodes() {
        assertEquals(listOf(1L) to listOf(60L), search("phare"))
        assertEquals("un mot en cours de frappe", listOf(2L) to emptyList<Long>(), search("maré"))
        assertEquals("sans son, il ne se lance pas", emptyList<Long>() to emptyList<Long>(), search("port vide"))
        assertEquals(emptyList<Long>() to emptyList<Long>(), search("cuisine"))
    }

    /** Le serveur cherche aussi dans les descriptions, et en voiture on ne voit que les premières lignes. */
    @Test
    fun inTheCarTheRightTitlesComeFirst() {
        rows = listOf(Row(99, 2, "Un été sans électricité", description = "Panne au phare")) + rows
        assertEquals(listOf(1L) to listOf(60L, 99L), search("Phare"))
    }

    @Test
    fun theCarSearchesThePhoneWithoutServer() {
        search("phare")
        server.close()
        phone = OnPhone(copies = listOf(onPhone(30, "Le phare éteint")))
        assertEquals(listOf(1L) to listOf(30L, 60L), search("PHARE"))
    }

    // --- Ce qu'Android Auto et l'Assistant envoient au lecteur ---

    private fun item(mediaId: String, query: String?) = MediaItem.Builder().setMediaId(mediaId)
        .setRequestMetadata(MediaItem.RequestMetadata.Builder().setSearchQuery(query).build()).build()

    @Test
    fun aSpokenRequestHasNoEpisodeNumber() {
        assertEquals("phare", item("", "phare").spokenWords)
        assertEquals("« joue Nozcast »", "", item("", null).spokenWords)
        assertNull(item("12", null).spokenWords)
        assertNull("un épisode choisi dans une liste", item("12", "phare").spokenWords)
    }
}
