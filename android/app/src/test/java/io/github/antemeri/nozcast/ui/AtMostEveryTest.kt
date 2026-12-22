package io.github.antemeri.nozcast.ui

import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class AtMostEveryTest {
    @Test
    fun `une rafale donne le premier et le dernier changement`() = runBlocking {
        val burst = flow {
            repeat(10) {
                emit(it)
                delay(5)
            }
        }
        assertEquals(listOf(0, 9), burst.atMostEvery(400.milliseconds).toList())
    }
}
