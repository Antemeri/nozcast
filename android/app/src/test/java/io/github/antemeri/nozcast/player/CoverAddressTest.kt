package io.github.antemeri.nozcast.player

import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Les pochettes données aux autres applications, Android Auto par exemple. */
class CoverAddressTest {
    private val server = "https://nozcast.example.com/".toHttpUrl()

    @Test
    fun aCoverIsSharedWithoutTheAddressOfTheServer() {
        val shared = "content://io.github.antemeri.nozcast.covers"
        assertEquals("$shared/api/v1/podcasts/3/cover?size=small", sharedCover("https://nozcast.example.com/api/v1/podcasts/3/cover?size=small"))
        assertEquals("$shared/api/v1/episodes/12/image?size=small", sharedCover("http://10.0.0.5:8080/api/v1/episodes/12/image?size=small"))
        assertNull(sharedCover(null))
        assertNull(sharedCover("pas une adresse"))
    }

    @Test
    fun onlyTheCoversOfTheServerAreGiven() {
        assertEquals(
            "https://nozcast.example.com/api/v1/podcasts/3/cover?size=small",
            coverAddress(server, "/api/v1/podcasts/3/cover", "size=small"),
        )
        assertEquals("https://nozcast.example.com/api/v1/episodes/12/image", coverAddress(server, "/api/v1/episodes/12/image", null))
        // Le jeton part avec la demande : une autre application ne doit rien pouvoir lire d'autre.
        for (path in listOf(
            "/api/v1/episodes/12/audio", "/api/v1/me", "/api/v1/directory/image", "/api/v1/podcasts/3/cover/../../../me",
            "//evil.example/api/v1/podcasts/3/cover", "/api/v1/podcasts/3%2Fcover", "/", "",
        )) assertNull(path, coverAddress(server, path, null))
        assertNull(coverAddress(server, null, null))
        assertNull(coverAddress(server, "/api/v1/podcasts/3/cover", "u=https://evil.example"))
    }
}
