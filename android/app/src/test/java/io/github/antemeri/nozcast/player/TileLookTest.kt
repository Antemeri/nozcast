package io.github.antemeri.nozcast.player

import org.junit.Assert.assertEquals
import org.junit.Test

/** Ce que montre la tuile des réglages rapides. */
class TileLookTest {
    private val storm = NowPlaying("La tempête de jeudi", "L'Heure du Phare", playing = true)

    @Test
    fun itIsOnWhileTheSoundIsOn() {
        assertEquals(TileLook(on = true, title = "La tempête de jeudi"), tileLook(storm, last = null))
        assertEquals(TileLook(on = false, title = "La tempête de jeudi"), tileLook(storm.copy(playing = false), last = null))
    }

    @Test
    fun withNothingLoadedItOffersTheLastEpisode() {
        assertEquals(TileLook(on = false, title = "Brume sur la baie"), tileLook(null, last = "Brume sur la baie"))
        assertEquals("ce qui est chargé d'abord", TileLook(on = true, title = "La tempête de jeudi"), tileLook(storm, last = "Brume sur la baie"))
    }

    @Test
    fun withNothingToResumeItSaysSo() {
        assertEquals(TileLook(on = false, title = null), tileLook(null, last = null))
        assertEquals("un titre vide ne se montre pas", TileLook(on = true, title = null), tileLook(storm.copy(title = " "), last = null))
    }
}
