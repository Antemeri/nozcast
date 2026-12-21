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

    @Test
    fun `decideSwipeIntent exige un geste franchement horizontal et ignore les diagonales de scroll`() {
        val slop = 36f
        // Sous la zone morte : indécis.
        assertEquals(SwipeIntent.Undecided, decideSwipeIntent(20f, 10f, slop))
        // Scroll vertical pur : Vertical.
        assertEquals(SwipeIntent.Vertical, decideSwipeIntent(4f, 40f, slop))
        // Diagonale de pouce (dx=40, dy=25 -> ratio 1.6 < 2.0) : Vertical (pas de faux swipe !).
        assertEquals(SwipeIntent.Vertical, decideSwipeIntent(40f, 25f, slop))
        assertEquals(SwipeIntent.Vertical, decideSwipeIntent(-45f, -30f, slop))
        // Geste franchement horizontal (dx=40, dy=15 -> ratio 2.67 >= 2.0) : Horizontal.
        assertEquals(SwipeIntent.Horizontal, decideSwipeIntent(40f, 15f, slop))
        assertEquals(SwipeIntent.Horizontal, decideSwipeIntent(-42f, 12f, slop))
    }
}
