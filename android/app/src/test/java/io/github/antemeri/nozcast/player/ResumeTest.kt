package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.db.LocalProgress
import org.junit.Assert.assertEquals
import org.junit.Test

class ResumeTest {
    private val minute = 60_000L
    private val hour = 60 * minute
    private val day = 24 * hour

    /** Où reprend un épisode laissé à dix minutes. */
    private fun after(awayMs: Long, at: Long = 10 * minute, intro: Long = 0) = rewound(at, awayMs, intro)

    @Test
    fun aShortPauseResumesWhereItWas() {
        assertEquals(10 * minute, after(0))
        assertEquals(10 * minute, after(5 * minute - 1))
    }

    @Test
    fun theLongerThePauseTheFurtherBack() {
        assertEquals(10 * minute - 5_000, after(5 * minute))
        assertEquals(10 * minute - 10_000, after(hour))
        assertEquals(10 * minute - 20_000, after(day))
        assertEquals(10 * minute - 20_000, after(400 * day))
    }

    @Test
    fun neverBeforeTheStart() {
        assertEquals(0L, after(day, at = 8_000))
        assertEquals(0L, after(day, at = 0))
    }

    @Test
    fun neverIntoASkippedIntro() {
        assertEquals(45_000L, after(day, at = 50_000, intro = 45_000))
        assertEquals(80_000L, after(day, at = 100_000, intro = 45_000))
        // Mis en pause dans l'intro elle-même : rien à retrouver.
        assertEquals(30_000L, after(day, at = 30_000, intro = 45_000))
    }

    @Test
    fun aClockSetBackChangesNothing() {
        assertEquals(10 * minute, after(-day))
    }

    @Test
    fun aPauseIsMeasuredOnce() {
        var now = 1_000L
        val pause = LongPause { now }
        pause.started()
        now += hour
        assertEquals(hour, pause.ended())
        now += hour
        assertEquals("pas de pause depuis", 0L, pause.ended())
    }

    @Test
    fun aCallDuringAPauseDoesNotShortenIt() {
        var now = 0L
        val pause = LongPause { now }
        pause.started()
        now += hour
        pause.started()
        now += minute
        assertEquals(hour + minute, pause.ended())
    }

    @Test
    fun aPlaceChosenDuringThePauseIsKept() {
        var now = 0L
        val pause = LongPause { now }
        pause.started()
        now += day
        pause.moved()
        now += 1_000
        assertEquals(1_000L, pause.ended())
        // Un déplacement pendant la lecture n'est pas une pause.
        pause.moved()
        now += day
        assertEquals(0L, pause.ended())
    }

    @Test
    fun aListeningDoneElsewhereCountsInstead() {
        var now = 3 * day
        val pause = LongPause { now }
        pause.started()
        now += day
        pause.moved(agoMs = 2 * minute) // la suite a été écoutée sur le site
        now += minute
        assertEquals(3 * minute, pause.ended())
    }

    @Test
    fun anotherEpisodeForgetsThePause() {
        var now = 0L
        val pause = LongPause { now }
        pause.started()
        now += day
        pause.forgotten()
        assertEquals(0L, pause.ended())
    }

    @Test
    fun theNextEpisodeOfTheQueueGoesBackToo() {
        val left = LocalProgress("s", 2, positionMs = 10 * minute, durationMs = hour, played = false, updatedAt = 0, pending = false)
        assertEquals(10 * minute - 20_000, nextStart(left, preparedMs = 0, durationMs = hour, skipIntroMs = 0, awayMs = day))
        assertEquals(10 * minute, nextStart(left, preparedMs = 0, durationMs = hour, skipIntroMs = 0, awayMs = 0))
        // Jamais commencé : après l'intro, et pas avant.
        assertEquals(45_000L, nextStart(left.copy(positionMs = 0), 0, hour, skipIntroMs = 45_000, awayMs = day))
        // Déjà écouté : du début.
        assertEquals(0L, nextStart(left.copy(played = true), 0, hour, skipIntroMs = 0, awayMs = day))
        // Inconnu du téléphone : tel que préparé.
        assertEquals(7_000L, nextStart(null, preparedMs = 7_000, durationMs = hour, skipIntroMs = 0, awayMs = 0))
    }
}
