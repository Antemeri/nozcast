package io.github.antemeri.nozcast.player

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ShakeDetectorTest {
    private val detector = ShakeDetector()

    /** Joue des mesures toutes les 20 ms. Renvoie vrai si une secousse est reconnue. */
    private fun play(durationMs: Int, x: (Int) -> Float): Boolean =
        (0 until durationMs step 20).map { detector.onSample(x(it), 0f, 9.81f, it.toLong()) }.any { it }

    @Test
    fun `immobile, rien`() = assertFalse(play(5_000) { 0f })

    @Test
    fun `se retourner dans le lit ne suffit pas`() = assertFalse(play(5_000) { if (it % 2_000 < 60) 20f else 2f })

    @Test
    fun `secouer une seconde suffit`() = assertTrue(play(1_000) { if (it / 100 % 2 == 0) 22f else -2f })

    @Test
    fun `une force continue n'est pas une secousse`() = assertFalse(play(5_000) { 25f })

    @Test
    fun `des a-coups espaces ne comptent pas`() = assertFalse(play(10_000) { if (it % 600 == 0) 25f else 0f })
}
