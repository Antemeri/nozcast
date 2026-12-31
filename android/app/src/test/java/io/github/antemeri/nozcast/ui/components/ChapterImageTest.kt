package io.github.antemeri.nozcast.ui.components

import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.Request
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Test

class ChapterImageTest {
    @Test
    fun `les images de chapitres sont desactivees par defaut`() {
        assertFalse(AppSettings().chapterImages)
    }

    @Test
    fun `aucune adresse d'image n'est chargee quand le reglage est desactive, titre et lien restent`() {
        val chapter = Chapter(
            startSeconds = 60.0,
            title = "Le phare la nuit",
            url = "https://example.org/notes",
            imageUrl = "https://cdn.example.org/chapitre.jpg",
        )
        assertNull(chapter.displayedImageUrl(enabled = false))
        assertEquals("Le phare la nuit", chapter.title)
        assertEquals("https://example.org/notes", chapter.url)

        assertEquals("https://cdn.example.org/chapitre.jpg", chapter.displayedImageUrl(enabled = true))
        assertNull(chapter.copy(imageUrl = "file:///etc/passwd").displayedImageUrl(enabled = true))
    }

    @Test
    fun `le jeton Nozcast ne part jamais vers un site tiers lors du chargement d'une image de chapitre`() {
        val nozcastServer = MockWebServer()
        val podcastHost = MockWebServer()
        nozcastServer.start()
        podcastHost.start()
        try {
            val connection = ServerConnection(nozcastServer.url("/"), "noz_example", account = "alice")
            val http = ServerClient().http { connection }

            podcastHost.enqueue(MockResponse(code = 200, body = "img"))
            http.newCall(Request.Builder().url(podcastHost.url("/api/v1/chapter.jpg")).build()).execute().close()
            assertNull(podcastHost.takeRequest().headers["Authorization"])

            nozcastServer.enqueue(MockResponse(code = 200, body = "cover"))
            http.newCall(Request.Builder().url(nozcastServer.url("/api/v1/covers/1")).build()).execute().close()
            assertEquals("Bearer noz_example", nozcastServer.takeRequest().headers["Authorization"])
        } finally {
            nozcastServer.close()
            podcastHost.close()
        }
    }
}
