package io.github.antemeri.nozcast.ui.format

import org.junit.Assert.assertEquals
import org.junit.Test

class DurationsTest {
    @Test
    fun `sous une heure, pas de chiffre des heures`() {
        assertEquals("0:00", formatClock(0))
        assertEquals("0:09", formatClock(9))
        assertEquals("41:12", formatClock(41 * 60 + 12))
        assertEquals("59:59", formatClock(3599))
    }

    @Test
    fun `a partir d'une heure, minutes sur deux chiffres`() {
        assertEquals("1:00:00", formatClock(3600))
        assertEquals("1:07:08", formatClock(3600 + 7 * 60 + 8))
    }

    @Test
    fun `un temps negatif affiche zero`() {
        assertEquals("0:00", formatClock(-5))
    }

    @Test
    fun `arrondi a la minute`() {
        assertEquals(0, roundToMinutes(0))
        assertEquals(1, roundToMinutes(5))
        assertEquals(1, roundToMinutes(89))
        assertEquals(2, roundToMinutes(90))
        assertEquals(64, roundToMinutes(3828))
    }
}
