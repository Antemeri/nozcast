package io.github.antemeri.nozcast.ui.screens.inbox

import androidx.compose.ui.graphics.Color
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import org.junit.Assert.assertEquals
import org.junit.Test

class InboxStateTest {
    private fun episode(id: Long) = EpisodeUi(
        id = id, podcastId = 1, title = "Épisode $id", podcastTitle = "Le Phare",
        cover = CoverStyle("Lp", Color.Black, Color.White), durationSeconds = 600,
    )

    private val full = InboxUiState(episodes = listOf(episode(1), episode(2), episode(3)), total = 40)
    private val sorted = full.copy(episodes = listOf(episode(1), episode(3)), total = 39)

    @Test
    fun `une carte refusee par le serveur revient a sa place`() = assertEquals(full, sorted.putBack(episode(2), index = 1))

    @Test
    fun `une carte revient a la fin si la liste a raccourci`() =
        assertEquals(listOf(1L, 2L), full.copy(episodes = listOf(episode(1))).putBack(episode(2), index = 5).episodes.map { it.id })

    @Test
    fun `une carte deja relue n'est pas doublee`() = assertEquals(full, full.putBack(episode(2), index = 1))
}
