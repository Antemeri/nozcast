package io.github.antemeri.nozcast.ui.screens.player

import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PlayerLayoutTest {
    @Test
    fun `la pochette garde sa taille sur un telephone tenu droit`() = assertTrue(coverMaxWidth(915.dp) >= 420.dp)

    @Test
    fun `la pochette laisse la place aux commandes dans une petite fenetre`() {
        assertTrue(coverMaxWidth(640.dp) < 260.dp)
        assertTrue(coverMaxWidth(500.dp) < coverMaxWidth(640.dp))
    }

    @Test
    fun `la pochette reste visible meme sans place`() = assertEquals(coverMaxWidth(200.dp), coverMaxWidth(300.dp))
}
