package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.player.EpisodeEnd.Step
import org.junit.Assert.assertEquals
import org.junit.Test

class EpisodeEndTest {
    private val end = EpisodeEnd()

    /** Un épisode de 20 minutes, terminé tout seul à 95 % (19 min), regardé à [seconds]. */
    private fun at(seconds: Int, outro: Int = 0, percent: Int = 95, id: String = "1") =
        end.at(id, seconds * 1000L, 1_200_000L, skipIntroMs = 0L, skipOutroMs = outro * 1000L, autoCompletePercent = percent)

    @Test
    fun theOutroIsSkippedEvenWhenTheEpisodeIsAlreadyPlayed() {
        assertEquals(Step.Listening, at(1100, outro = 30))
        assertEquals(Step.Played, at(1141, outro = 30))
        assertEquals("1", end.played)
        assertEquals(Step.Listening, at(1150, outro = 30))
        assertEquals(Step.SkipOutro, at(1171, outro = 30))
        assertEquals("1", end.played)
    }

    @Test
    fun theOutroIsSkippedOnce() {
        assertEquals(Step.SkipOutro, at(1100, outro = 120))
        end.resumed() // le son reprend au bout de l'épisode, le temps d'y arriver
        assertEquals(Step.Played, at(1199, outro = 120))
    }

    @Test
    fun theOutroIsSkippedWithoutAutoComplete() {
        assertEquals(Step.Listening, at(1160, outro = 30, percent = 0))
        assertEquals(Step.SkipOutro, at(1170, outro = 30, percent = 0))
    }

    @Test
    fun listeningAgainStartsOver() {
        at(1100, outro = 120)
        end.restarted()
        assertEquals(null, end.played)
        assertEquals(Step.Listening, at(300, outro = 120))
        assertEquals(Step.SkipOutro, at(1100, outro = 120))
    }

    @Test
    fun theNextEpisodeHasItsOwnEnd() {
        at(1100, outro = 120)
        assertEquals(Step.SkipOutro, at(1100, outro = 120, id = "2"))
    }
}
