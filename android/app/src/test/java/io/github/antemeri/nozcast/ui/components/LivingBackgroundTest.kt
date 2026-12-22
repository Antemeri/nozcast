package io.github.antemeri.nozcast.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.abs

class LivingBackgroundTest {
    private val breath = Breath()

    /** Donne [level] pendant [ms] et rend la taille du fond à chaque image. */
    private fun play(level: Float?, ms: Int) = List(ms / FRAME_MS) {
        breath.step(level)
        breath.size
    }

    /** Parle assez longtemps pour que le fond soit gonflé. */
    private fun swell() = assertEquals(1f, play(1f, DELAY_MS + 3_000).last(), 0.01f)

    @Test
    fun itWaitsForTheSoundToBeHeard() {
        assertEquals("rien pendant que le son attend dans le lecteur", 0f, play(1f, DELAY_MS).max(), 0f)
        assertTrue(play(1f, 500).last() > 0.6f)
    }

    @Test
    fun itRisesQuicklyAndFallsSlowly() {
        play(1f, DELAY_MS)
        val rise = play(1f, 3_000).indexOfFirst { it > 0.63f } * FRAME_MS
        play(0f, DELAY_MS)
        val fall = play(0f, 3_000).indexOfFirst { it < 0.37f } * FRAME_MS
        assertTrue("monte en $rise ms", rise in 150..400)
        assertTrue("descend en $fall ms", fall in 600..1_000)
    }

    /** Cinq syllabes par seconde, le rythme de la parole : le fond gonfle, sans trembler. */
    @Test
    fun syllablesDoNotShakeIt() {
        val sizes = List(20) { play(1f, 100) + play(0f, 100) }.flatten()
        val settled = sizes.takeLast(sizes.size / 2)
        assertTrue("reste gonflé : ${settled.min()}", settled.min() > 0.5f)
        assertTrue("tremble de ${settled.max() - settled.min()}", settled.max() - settled.min() < 0.1f)
    }

    /** Ni saut d'une image à l'autre, ni départ ou arrêt brusque. */
    @Test
    fun itNeverJerks() {
        val sizes = play(1f, 2_000) + play(0f, 300) + play(1f, 300) + play(0f, 2_000) + play(1f, 2_000) + play(null, 3_000)
        val steps = sizes.zipWithNext { a, b -> b - a }
        assertTrue("saut de ${steps.maxOf(::abs)}", steps.maxOf(::abs) < 0.12f)
        val changes = steps.zipWithNext { a, b -> abs(b - a) }
        assertTrue("à-coup de ${changes.max()}", changes.max() < 0.06f)
    }

    @Test
    fun aPauseBringsItBackToItsShapeThenNothingRuns() {
        swell()
        var frames = 0
        var last = breath.size
        while (breath.step(null)) {
            assertTrue("il ne regonfle pas", breath.size <= last)
            last = breath.size
            if (++frames == 500) throw AssertionError("la boucle ne s'arrête pas")
        }
        assertEquals(0f, breath.size, 0f)
        assertTrue("en ${frames * FRAME_MS} ms", frames * FRAME_MS in 1_000..4_000)
        assertFalse("au repos, plus rien à faire", breath.step(null))
    }

    @Test
    fun aPauseDoesNotWaitForTheDelay() {
        swell()
        assertTrue(play(null, DELAY_MS).last() < 0.75f)
    }

    /** Ce qui n'a pas été entendu avant la pause ne doit pas gonfler le fond à la reprise. */
    @Test
    fun aPauseForgetsWhatWasComing() {
        play(1f, DELAY_MS - 100)
        assertFalse(breath.step(null))
        assertEquals(0f, play(0f, 2 * DELAY_MS).max(), 0f)
    }

    /** Un long silence dans l'épisode : le fond est au repos mais écoute encore. */
    @Test
    fun itKeepsListeningThroughASilence() {
        play(0f, 5_000)
        assertTrue(breath.step(0f))
    }

    @Test
    fun itStaysDiscreetAndCheap() {
        assertTrue("4 % au plus", SWELL <= 0.04f)
        assertTrue("30 images par seconde au plus", 1_000f / FRAME_MS <= 30f)
    }

    @Test
    fun itOnlyMovesWhenThePhoneAllowsIt() {
        assertTrue(mayMove(animationScale = 1f, savingPower = false))
        assertTrue(mayMove(animationScale = 0.5f, savingPower = false))
        assertFalse("animations coupées", mayMove(animationScale = 0f, savingPower = false))
        assertFalse("batterie économisée", mayMove(animationScale = 1f, savingPower = true))
    }
}
