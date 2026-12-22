package io.github.antemeri.nozcast.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class SeekTargetTest {
    @Test
    fun `reste dans l'episode`() {
        assertEquals(60_000L, seekTarget(60_000, durationMs = 100_000))
        assertEquals(100_000L, seekTarget(130_000, durationMs = 100_000))
        assertEquals(0L, seekTarget(-5_000, durationMs = 100_000))
    }

    @Test
    fun `une duree inconnue ne ramene pas au debut`() {
        assertEquals(60_000L, seekTarget(60_000, durationMs = 0))
        assertEquals(0L, seekTarget(-5_000, durationMs = 0))
    }
}
