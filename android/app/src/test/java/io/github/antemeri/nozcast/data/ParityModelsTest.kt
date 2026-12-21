package io.github.antemeri.nozcast.data

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import io.github.antemeri.nozcast.data.api.DirectoryList
import io.github.antemeri.nozcast.data.api.ExploreResponse
import io.github.antemeri.nozcast.data.api.ListeningStats
import io.github.antemeri.nozcast.data.api.PlaylistDetail
import io.github.antemeri.nozcast.data.api.isSubscribed

class ParityModelsTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun decodesDirectorySourcesWithBackwardCompatibility() {
        val old = json.decodeFromString<DirectoryList>("""{"results":[]}""")
        assertEquals(emptyList<String>(), old.sources)

        val multi = json.decodeFromString<DirectoryList>(
            """{"results":[],"sources":["apple","fyyd","podcastindex"]}""",
        )
        assertEquals(listOf("apple", "fyyd", "podcastindex"), multi.sources)
    }

    @Test
    fun decodesExploreChartsAndPreviewFields() {
        val raw = """{
            "country":"fr","countries":["fr","us"],
            "category":"","categories":[{"id":"1487","name":"Histoire"}],
            "podcasts":[{
                "rank":1,"genres":["Histoire"],"title":"L'Heure du Phare",
                "author":"Alice","feed_url":"https://example.com/rss",
                "podcast_id":7,"subscribed":true
            }]
        }"""
        val explore = json.decodeFromString<ExploreResponse>(raw)
        assertEquals("fr", explore.country)
        assertEquals(1, explore.podcasts.size)
        assertTrue(explore.podcasts.first().isSubscribed)
        assertEquals(7L, explore.podcasts.first().podcastId)
    }

    @Test
    fun decodesPlaylistDetailAndListeningStats() {
        val playlist = json.decodeFromString<PlaylistDetail>(
            """{"id":3,"name":"Trajets","episode_count":0,"created_at":"2026-12-20T10:00:00Z","episodes":[]}""",
        )
        assertEquals("Trajets", playlist.name)

        val stats = json.decodeFromString<ListeningStats>(
            """{
                "period":"30d","listened_seconds":3600,"sessions":4,"episodes_finished":2,
                "all_time_finished":15,"active_days":3,"current_streak_days":2,"longest_streak_days":5,
                "avg_active_day_seconds":1200,"web_seconds":600,"api_seconds":3000,
                "top_podcasts":[{"podcast_id":1,"title":"L'Heure du Phare","listened_seconds":3600,"sessions":4,"completed":2}],
                "by_hour_seconds":[0,0,0,0,0,0,0,0,1800,1800,0,0,0,0,0,0,0,0,0,0,0,0,0,0],
                "by_weekday_seconds":[1200,0,2400,0,0,0,0]
            }""",
        )
        assertEquals(3600.0, stats.listenedSeconds, 0.01)
        assertEquals(1, stats.topPodcasts.size)
        assertEquals(24, stats.byHourSeconds.size)
        assertEquals(7, stats.byWeekdaySeconds.size)
    }
}
