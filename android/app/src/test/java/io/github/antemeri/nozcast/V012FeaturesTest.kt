package io.github.antemeri.nozcast

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.player.applyIntroSkip
import io.github.antemeri.nozcast.player.nextStart
import io.github.antemeri.nozcast.player.shouldSkipOutro
import io.github.antemeri.nozcast.ui.screens.bookmarks.BookmarksViewModel

class V012FeaturesTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun introAndOutroSkipRules() {
        // Fresh unplayed episode skips intro.
        assertEquals(45_000L, applyIntroSkip(startMs = 0L, durationMs = 600_000L, skipIntroMs = 45_000L))
        // Resumed episode does NOT overwrite user's position.
        assertEquals(120_000L, applyIntroSkip(startMs = 120_000L, durationMs = 600_000L, skipIntroMs = 45_000L))
        // Short episode shorter than skipIntro + 5s stays at 0.
        assertEquals(0L, applyIntroSkip(startMs = 0L, durationMs = 40_000L, skipIntroMs = 45_000L))

        // Outro triggers once position reaches duration - skipOutro.
        assertFalse(shouldSkipOutro(positionMs = 560_000L, durationMs = 600_000L, skipIntroMs = 30_000L, skipOutroMs = 30_000L))
        assertTrue(shouldSkipOutro(positionMs = 570_000L, durationMs = 600_000L, skipIntroMs = 30_000L, skipOutroMs = 30_000L))
        // Short episode where intro + outro + 5s >= duration never triggers outro skip.
        assertFalse(shouldSkipOutro(positionMs = 40_000L, durationMs = 60_000L, skipIntroMs = 30_000L, skipOutroMs = 30_000L))
        // Outro disabled (0) never triggers.
        assertFalse(shouldSkipOutro(positionMs = 599_000L, durationMs = 600_000L, skipIntroMs = 0L, skipOutroMs = 0L))
    }

    @Test
    fun theNextEpisodeStillSkipsItsIntroAfterItsPositionIsReadAgain() {
        fun local(positionMs: Long, played: Boolean = false) =
            LocalProgress("s", 3, positionMs, 600_000, played, updatedAt = 1, pending = false)
        assertEquals(45_000L, nextStart(local(0), preparedMs = 45_000, durationMs = 600_000, skipIntroMs = 45_000))
        assertEquals(45_000L, nextStart(local(600_000, played = true), preparedMs = 45_000, durationMs = 600_000, skipIntroMs = 45_000))
        assertEquals(120_000L, nextStart(local(120_000), preparedMs = 45_000, durationMs = 600_000, skipIntroMs = 45_000))
        assertEquals(45_000L, nextStart(null, preparedMs = 45_000, durationMs = 600_000, skipIntroMs = 45_000))
    }

    @Test
    fun bookmarksMarkdownExportFormatsForObsidian() {
        val items = listOf(
            Bookmark(
                id = 1,
                episodeId = 42,
                podcastId = 7,
                episodeTitle = "Tempête en mer",
                podcastTitle = "L'Heure du Phare",
                positionSeconds = 135.0,
                note = "Passage mémorable",
            ),
            Bookmark(
                id = 2,
                episodeId = 42,
                podcastId = 7,
                episodeTitle = "Tempête en mer",
                podcastTitle = "L'Heure du Phare",
                positionSeconds = 3665.0,
                note = "",
            ),
        )
        val md = BookmarksViewModel.formatBookmarksMarkdown(
            heading = "Signets Nozcast",
            items = items,
            baseUrl = "https://example.com/",
        )
        assertTrue(md.contains("# Signets Nozcast"))
        assertTrue(md.contains("## L'Heure du Phare — Tempête en mer"))
        assertTrue(md.contains("- [2:15](https://example.com/episodes/42) — Passage mémorable"))
        assertTrue(md.contains("- [1:01:05](https://example.com/episodes/42)"))
    }

    @Test
    fun additiveModelsKeepBackwardCompatibility() {
        // Older server JSON without v0.12 fields still deserializes cleanly with safe defaults.
        val oldPodcast = json.decodeFromString(
            Podcast.serializer(),
            """{"id":1,"title":"Pod","cover_url":"/c","episode_count":3,"downloaded_count":2,"to_hear_count":1}""",
        )
        assertEquals(0, oldPodcast.skipIntroSeconds)
        assertEquals(0, oldPodcast.skipOutroSeconds)
        assertTrue(oldPodcast.folderIds.isEmpty())

        val newEpisode = json.decodeFromString(
            Episode.serializer(),
            """{"id":9,"podcast_id":1,"podcast_title":"Pod","title":"Ep","duration_seconds":600,"image_url":"/i","state":"downloaded","listening":"unplayed","position_seconds":0,"skip_intro_seconds":30,"skip_outro_seconds":20,"dismissed":true}""",
        )
        assertEquals(30, newEpisode.skipIntroSeconds)
        assertEquals(20, newEpisode.skipOutroSeconds)
        assertTrue(newEpisode.dismissed)

        val folder = json.decodeFromString(
            Folder.serializer(),
            """{"id":5,"name":"Tech","podcast_count":2,"podcast_ids":[1,4]}""",
        )
        assertEquals("Tech", folder.name)
        assertEquals(listOf(1L, 4L), folder.podcastIds)
    }
}
