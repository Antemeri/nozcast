package io.github.antemeri.nozcast.alerts

import io.github.antemeri.nozcast.data.LoadError
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AlertRulesTest {
    @Test
    fun aServerThatIsDownIsAskedAgainAFewTimes() {
        assertEquals(listOf(true, true, true, false, false), (0..4).map { worthRetrying(LoadError.Server, it) })
        assertTrue(worthRetrying(LoadError.Unreachable, 0))
        assertFalse("tout s'est bien passé", worthRetrying(null, 0))
    }

    @Test
    fun aRefusedTokenWaitsForTheNextPass() {
        assertFalse(worthRetrying(LoadError.Unauthorized, 0))
        assertFalse(worthRetrying(LoadError.NotConfigured, 0))
    }

    /** Android montre sept lignes au plus, et « et 1 autre » prendrait la place de cet autre. */
    @Test
    fun theListFitsInTheNotification() {
        assertEquals(listOf(2, 6, 5, 5), listOf(2, 6, 7, 60).map(::shownLines))
    }
}
