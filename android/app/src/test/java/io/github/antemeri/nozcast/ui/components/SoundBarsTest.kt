package io.github.antemeri.nozcast.ui.components

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class SoundBarsTest {
    private fun bars(vararg heights: Float) = heights

    @Test
    fun neverMoreBarsThanMeasures() {
        assertArrayEquals(bars(0f, 0.25f, 1f), soundBars(listOf(0, 50, 100), room = 80), 0f)
    }

    @Test
    fun aBarIsAsTallAsTheLoudestMomentItCovers() {
        assertArrayEquals(bars(1f, 0.25f), soundBars(listOf(0, 50, 100, 10, 10, 50), room = 2), 0f)
    }

    /** Une voix ordinaire est vers 55 : à mi-hauteur, elle cacherait les génériques et les éclats de rire. */
    @Test
    fun anOrdinaryVoiceLeavesRoomForTheLoudMoments() {
        val (calm, voice, jingle) = soundBars(listOf(20, 55, 95), room = 3)
        assertTrue("calme $calm, voix $voice, générique $jingle", calm < 0.1f && voice in 0.25f..0.35f && jingle > 0.85f)
    }

    @Test
    fun noMeasureIsLostWhenTheGroupsAreUneven() {
        for (room in listOf(1, 7, 77, 80, 181, 239, 240)) {
            for (loud in 0 until 240) {
                val levels = List(240) { if (it == loud) 100 else 0 }
                val heights = soundBars(levels, room)
                assertEquals(room, heights.size)
                assertEquals("mesure $loud sur $room bâtonnets", 1, heights.count { it == 1f })
            }
        }
    }

    @Test
    fun absurdMeasuresStayInTheBar() {
        assertArrayEquals(bars(0f, 1f, 1f), soundBars(listOf(-40, 101, Int.MAX_VALUE), room = 3), 0f)
    }

    @Test
    fun nothingToDrawWithoutMeasuresOrRoom() {
        assertEquals(0, soundBars(emptyList(), room = 80).size)
        assertEquals(0, soundBars(listOf(10, 20), room = 0).size)
        assertEquals("fenêtre plus étroite que ses marges", 0, soundBars(listOf(10, 20), room = -3).size)
    }
}
