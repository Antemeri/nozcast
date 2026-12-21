package io.github.antemeri.nozcast.data.repository

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlinx.serialization.json.Json
import io.github.antemeri.nozcast.data.api.BookmarkList
import io.github.antemeri.nozcast.data.api.Me
import io.github.antemeri.nozcast.data.api.Podcast

class AutoCompleteAndModelsTest {
    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun shouldAutoCompleteRespectsPercentAndTwoMinuteCap() {
        // 30 min episode (1,800,000 ms), 95% threshold = 1,710,000 ms (90 s remaining <= 120 s).
        assertFalse(AccountRepository.shouldAutoComplete(1_680_000L, 1_800_000L, 95))
        assertTrue(AccountRepository.shouldAutoComplete(1_710_000L, 1_800_000L, 95))

        // 2 h episode (7,200,000 ms), 95% = 360 s remaining (> 120 s cap -> must NOT finish yet).
        assertFalse(AccountRepository.shouldAutoComplete(6_900_000L, 7_200_000L, 95))
        // 100 s remaining (<= 120 s and >= 95%) -> finishes!
        assertTrue(AccountRepository.shouldAutoComplete(7_100_000L, 7_200_000L, 95))

        // Disabled (0%) never auto-completes.
        assertFalse(AccountRepository.shouldAutoComplete(1_799_000L, 1_800_000L, 0))

        // Unknown duration (0) never auto-completes.
        assertFalse(AccountRepository.shouldAutoComplete(500_000L, 0L, 95))
    }

    @Test
    fun decodesFavoriteBookmarkAndAutoCompleteFieldsWithDefaults() {
        val oldMe = json.decodeFromString<Me>("""{"name":"alice","is_admin":true}""")
        assertEquals(95, oldMe.autoCompletePercent)

        val newMe = json.decodeFromString<Me>("""{"name":"alice","is_admin":false,"auto_complete_percent":90}""")
        assertEquals(90, newMe.autoCompletePercent)

        val pod = json.decodeFromString<Podcast>(
            """{"id":1,"title":"L'Heure du Phare","cover_url":"","episode_count":10,"downloaded_count":5,"to_hear_count":2,"is_favorite":true}"""
        )
        assertTrue(pod.isFavorite)

        val bms = json.decodeFromString<BookmarkList>(
            """{"bookmarks":[{"id":7,"episode_id":42,"position_seconds":125.5,"note":"Passage clé","created_at":"2026-12-21T10:00:00Z"}]}"""
        )
        assertEquals(1, bms.bookmarks.size)
        assertEquals(125.5, bms.bookmarks[0].positionSeconds, 0.01)
        assertEquals("Passage clé", bms.bookmarks[0].note)
    }
}
