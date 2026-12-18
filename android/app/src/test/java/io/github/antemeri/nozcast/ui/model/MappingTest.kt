package io.github.antemeri.nozcast.ui.model

import java.util.Locale
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.repository.Catalog
import io.github.antemeri.nozcast.data.repository.epochMs
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.parseServerUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import kotlin.time.Instant

class MappingTest {
    private val server = ServerConnection(parseServerUrl("nozcast.example.com")!!, "noz_test")
    private val now = Instant.parse("2026-12-17T12:00:00Z")

    private fun podcast(id: Long, toHear: Int = 0) =
        Podcast(id, "Podcast $id", "/api/v1/podcasts/$id/cover", paused = false, 10, 5, toHear)

    private fun episode(id: Long, podcastId: Long, published: String? = null, listening: String = "unplayed") =
        Episode(
            id, podcastId, "Podcast $podcastId", "Épisode $id", published, 1433.5,
            "/api/v1/episodes/$id/image", "downloaded", listening, 6.6,
        )

    @Test
    fun `classe les podcasts en cours, puis nouveaux, puis a ecouter`() {
        val catalog = Catalog(
            server,
            podcasts = listOf(podcast(1), podcast(2, toHear = 4), podcast(3, toHear = 1), podcast(4)),
            inProgress = listOf(episode(40, podcastId = 4, listening = "in_progress")),
            latestUnplayed = listOf(
                episode(31, podcastId = 3, published = "2026-12-16T03:00:00Z"),
                episode(21, podcastId = 2, published = "2026-11-01T03:00:00Z"), // trop vieux
                episode(22, podcastId = 2), // sans date
            ),
        ).toUi(now)

        assertEquals(listOf(4L, 3L, 2L, 1L), catalog.favorites.map { it.id })
        assertEquals(listOf(1L, 2L, 3L, 4L), catalog.podcasts.map { it.id })
        assertEquals(listOf(0, 0, 1, 0), catalog.podcasts.map { it.newCount })
    }

    @Test
    fun `un episode relaye par le serveur se lit sans etre telecharge`() {
        val missing = episode(7, podcastId = 1).copy(state = "missing")
        assertEquals(false, missing.toUi(server, now).playable)
        val relayed = missing.copy(audioUrl = "/api/v1/episodes/7/audio").toUi(server, now)
        assertEquals(true to false, relayed.playable to relayed.downloaded)
    }

    @Test
    fun `garde les details du podcast pour son menu`() {
        val details = Podcast(
            3, "Podcast 3", "/c", paused = false, 10, 5, 2,
            feedUrl = "https://example.org/feed.xml", downloadedBytes = 3_400_000_000,
            lastCheckedAt = "2026-12-17T21:51:00Z", lastError = "",
        ).toUi(server).details!!
        assertEquals("https://nozcast.example.com/podcasts/3", details.webUrl)
        assertEquals("https://example.org/feed.xml", details.feedUrl)
        assertEquals(3_400_000_000, details.bytes)
        assertNull("une erreur vide n'est pas une erreur", details.lastError)
        assertNotNull(details.lastChecked)
    }

    @Test
    fun `complete les adresses des images`() {
        val cover = episode(7, podcastId = 1).toUi(server, now).cover
        assertEquals("https://nozcast.example.com/api/v1/episodes/7/image", cover.largeImage)
        assertEquals("https://nozcast.example.com/api/v1/episodes/7/image?size=small", cover.smallImage)
    }

    @Test
    fun `la position du telephone remplace celle du serveur si elle est plus recente`() {
        val shown = episode(7, podcastId = 1).copy(listenedAt = "2026-12-17T10:00:00Z").toUi(server, now)
        fun local(at: String, played: Boolean = false) =
            LocalProgress(server.key, 7, 60_000, 1_433_000, played, epochMs(at)!!, pending = true)

        assertEquals(7, shown.withLocal(local("2026-12-17T09:00:00Z")).positionSeconds)
        assertEquals(60, shown.withLocal(local("2026-12-17T10:00:00Z")).positionSeconds)
        assertEquals(Listening.InProgress, shown.withLocal(local("2026-12-17T11:00:00Z")).listening)
        assertEquals(Listening.Played, shown.withLocal(local("2026-12-17T11:00:00Z", played = true)).listening)
        assertEquals(shown, shown.withLocal(null))
    }

    @Test
    fun `n'ecrit l'annee que si elle a change`() {
        assertEquals("15 déc.", episode(1, 1, "2026-12-15T12:00:00Z").toUi(server, now, Locale.FRENCH).date)
        assertEquals("17 févr. 2025", episode(1, 1, "2025-02-17T12:00:00.5+01:00").toUi(server, now, Locale.FRENCH).date)
        assertNull(episode(1, 1, "hier").toUi(server, now, Locale.FRENCH).date)
    }

    @Test
    fun `tire deux lettres du titre`() {
        assertEquals("Lh", coverTag("L'Heure du Phare"))
        assertEquals("2h", coverTag("2 heures au large"))
        assertEquals("Tr", coverTag("Transfert"))
        assertEquals("Àb", coverTag("À bientôt de te revoir"))
        assertEquals("?", coverTag("…"))
    }
}
