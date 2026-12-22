package io.github.antemeri.nozcast.data

import org.junit.Assert.assertEquals
import org.junit.Test

class CoverCacheTest {
    @Test
    fun aFailureIsNeverKept() {
        val codes = listOf(200, 206, 304, 401, 404, 429, 500, 502, 503)
        assertEquals(listOf(200, 206, 304), codes.filter(CoverCache::isKept))
    }
}
