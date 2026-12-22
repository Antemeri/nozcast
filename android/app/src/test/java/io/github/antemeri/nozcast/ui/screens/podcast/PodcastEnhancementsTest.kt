package io.github.antemeri.nozcast.ui.screens.podcast

import androidx.compose.ui.graphics.Color
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.PodcastSettings
import io.github.antemeri.nozcast.data.api.ServerStatus
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.EpisodeUi

class PodcastEnhancementsTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun podcastDefaultsPausedAndKeepFields() {
        val raw = """{
            "id": 1, "title": "L'Heure du Phare", "cover_url": "/api/v1/podcasts/1/cover",
            "episode_count": 10, "downloaded_count": 5, "to_hear_count": 2,
            "subscribed": true, "keep_last": 10, "delete_played_only": true
        }"""
        val podcast = json.decodeFromString<Podcast>(raw)
        assertFalse(podcast.paused)
        assertEquals(10, podcast.keepLast)
        assertTrue(podcast.deletePlayedOnly)
    }

    @Test
    fun serverStatusDecodesAutoDeleteWithDefaultFalse() {
        val oldServer = """{"version":"0.9.0","podcast_count":1,"episode_count":2,"downloaded_count":1}"""
        assertFalse(json.decodeFromString<ServerStatus>(oldServer).autoDelete)

        val newServer = """{"version":"0.10.0","podcast_count":1,"episode_count":2,"downloaded_count":1,"auto_delete":true}"""
        assertTrue(json.decodeFromString<ServerStatus>(newServer).autoDelete)
    }

    @Test
    fun episodeDecodesLinkForSharing() {
        val raw = """{
            "id": 42, "podcast_id": 1, "podcast_title": "L'Heure du Phare", "title": "Marée basse",
            "duration_seconds": 600, "image_url": "/api/v1/episodes/42/image",
            "state": "downloaded", "listening": "unplayed", "position_seconds": 0,
            "link": "https://example.com/episodes/42"
        }"""
        val ep = json.decodeFromString<Episode>(raw)
        assertEquals("https://example.com/episodes/42", ep.link)
    }

    @Test
    fun parsePendingDeletionExtractsPluralAndSingularCounts() {
        val settings = PodcastSettings(keepLast = 5, deletePlayedOnly = true)
        val plural = PodcastViewModel.parsePendingDeletion(
            settings,
            """this rule would delete 12 audio files (456789012 bytes) now or within a week; send "confirm_deletion": true with it to agree""",
        )
        assertEquals(12, plural.count)
        assertEquals(456789012L, plural.bytes)

        val singular = PodcastViewModel.parsePendingDeletion(
            settings,
            """this rule would delete 1 audio file (1024000 bytes) now or within a week; send "confirm_deletion": true with it to agree""",
        )
        assertEquals(1, singular.count)
        assertEquals(1024000L, singular.bytes)

        val fallback = PodcastViewModel.parsePendingDeletion(settings, "custom server message")
        assertNull(fallback.count)
        assertNull(fallback.bytes)
        assertEquals("custom server message", fallback.serverMessage)
    }

    @Test
    fun pendingDeletionPrefersTheNumbersOfTheServerToItsSentence() {
        val pending = PodcastViewModel.parsePendingDeletion(
            PodcastSettings(keepLast = 5), "cette règle supprimerait des fichiers", wouldDeleteCount = 12, wouldDeleteBytes = 456789012L,
        )
        assertEquals(12, pending.count)
        assertEquals(456789012L, pending.bytes)
    }

    @Test
    fun mergeSeasonsSortsDescendingAndIgnoresInvalidValues() {
        val cover = CoverStyle("Lp", Color.Black, Color.White)
        val eps = listOf(
            EpisodeUi(1, 1, "P", "E1", cover, 100, season = 1),
            EpisodeUi(2, 1, "P", "E2", cover, 100, season = 3),
            EpisodeUi(3, 1, "P", "E3", cover, 100, season = 0),
            EpisodeUi(4, 1, "P", "E4", cover, 100, season = null),
            EpisodeUi(5, 1, "P", "E5", cover, 100, season = 3),
        )
        assertEquals(listOf(3, 2, 1), PodcastViewModel.mergeSeasons(listOf(2), eps))
    }
}
