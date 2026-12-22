package io.github.antemeri.nozcast.ui.screens.search

import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.matching
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SearchTest {
    private val podcasts = listOf("L'Heure du Phare", "Émotions", "2 Heures Au Large")
        .mapIndexed { index, title -> SampleData.podcast(1).copy(id = index.toLong(), title = title) }

    private fun found(query: String) = podcasts.matching(query).map { it.id }

    @Test
    fun ignoresCaseAndAccents() {
        assertEquals(listOf(1L), found("emoti"))
        assertEquals(listOf(1L), found("ÉMOTIONS"))
        assertEquals(listOf(0L, 2L), found(" heure "))
    }

    @Test
    fun phoneKeyboardApostropheMatches() = assertEquals(listOf(0L), found("l’heure"))

    @Test
    fun waitsForTwoLetters() {
        assertFalse(SearchUiState(" a ").active)
        assertTrue(SearchUiState("ab").active)
    }
}
