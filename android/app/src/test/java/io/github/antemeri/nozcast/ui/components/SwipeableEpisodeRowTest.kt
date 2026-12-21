package io.github.antemeri.nozcast.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SwipeableEpisodeRowTest {

    @Test
    fun `dampSwipe suit au pixel jusquau seuil puis amortit sans depasser le plafond`() {
        val threshold = 100f
        val extraMax = 50f

        assertEquals(0f, dampSwipe(0f, threshold, extraMax), 0.001f)
        assertEquals(60f, dampSwipe(60f, threshold, extraMax), 0.001f)
        assertEquals(-100f, dampSwipe(-100f, threshold, extraMax), 0.001f)

        val farRight = dampSwipe(1000f, threshold, extraMax)
        assertTrue(farRight > threshold)
        assertTrue(farRight < threshold + extraMax)

        val farLeft = dampSwipe(-1000f, threshold, extraMax)
        assertTrue(farLeft < -threshold)
        assertTrue(farLeft > -(threshold + extraMax))
    }

    @Test
    fun `hysteresis empeche de redeclencher autour du seuil`() {
        val threshold = 100f

        // En dessous du seuil : rien n'est armé.
        assertNull(nextArmedAction(null, 80f, threshold, canQueue = true))

        // Franchit le seuil vers la droite : arme Queue.
        assertEquals(SwipeAction.Queue, nextArmedAction(null, 100f, threshold, canQueue = true))

        // Léger recul au-dessus du seuil de désarmement (70) : reste armé sans vibrer à nouveau.
        assertEquals(SwipeAction.Queue, nextArmedAction(SwipeAction.Queue, 85f, threshold, canQueue = true))

        // Retour franc en arrière (< 70) : désarme.
        assertNull(nextArmedAction(SwipeAction.Queue, 60f, threshold, canQueue = true))

        // Même logique à gauche (Played).
        assertEquals(SwipeAction.Played, nextArmedAction(null, -105f, threshold, canQueue = true))
        assertEquals(SwipeAction.Played, nextArmedAction(SwipeAction.Played, -80f, threshold, canQueue = true))
        assertNull(nextArmedAction(SwipeAction.Played, -50f, threshold, canQueue = true))
    }

    @Test
    fun `glisser a droite ne sarme pas si lepisode ne peut pas aller en file`() {
        assertNull(nextArmedAction(null, 120f, threshold = 100f, canQueue = false))
        assertEquals(SwipeAction.Played, nextArmedAction(null, -120f, threshold = 100f, canQueue = false))
    }
}
