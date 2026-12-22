package io.github.antemeri.nozcast.data

import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.api.Waveform
import io.github.antemeri.nozcast.data.repository.PageCache
import io.github.antemeri.nozcast.data.repository.WaveformRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.SocketEffect
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

/** Quand la forme du son est demandée au serveur, et quand elle ne l'est pas. */
class WaveformRepositoryTest {
    private val web = MockWebServer()
    private val pages = MemoryPages()
    private lateinit var connection: ServerConnection
    private val waveforms by lazy { WaveformRepository(ServerAccess(ServerClient()) { connection }, PageCache(pages)) }

    @Before
    fun start() {
        web.start()
        connection = ServerConnection(web.url("/"), "noz_test")
    }

    @After
    fun stop() = web.close()

    private fun answer(body: String, code: Int = 200) = web.enqueue(MockResponse(code = code, body = body))

    @Test
    fun `demandee une fois, puis relue sur le telephone meme sans serveur`() = runBlocking {
        answer("""{"levels":[0,40,100],"champ_futur":1}""")
        assertEquals(listOf(0, 40, 100), waveforms.find(7, downloaded = true)?.levels)
        assertEquals("/api/v1/episodes/7/waveform", web.takeRequest().url.encodedPath)

        web.close()
        assertEquals(listOf(0, 40, 100), waveforms.find(7, downloaded = true)?.levels)
        assertEquals("retirée du serveur depuis", listOf(0, 40, 100), waveforms.find(7, downloaded = false)?.levels)
        assertEquals(1, web.requestCount)
    }

    @Test
    fun `rien n'est demande pour un episode que le serveur n'a pas`() = runBlocking {
        assertNull(waveforms.find(7, downloaded = false))
        assertEquals(0, web.requestCount)

        answer("""{"levels":[5]}""")
        assertEquals("téléchargé depuis", listOf(5), waveforms.find(7, downloaded = true)?.levels)
    }

    @Test
    fun `un refus n'est pas redemande`() = runBlocking {
        answer("""{"error":"this episode has no waveform"}""", code = 404)
        assertNull(waveforms.find(7, downloaded = true))
        assertNull(waveforms.find(7, downloaded = true))
        assertEquals(1, web.requestCount)

        answer("""{"levels":[5]}""")
        assertEquals("un autre épisode peut en avoir une", listOf(5), waveforms.find(8, downloaded = true)?.levels)
    }

    @Test
    fun `une forme vide vaut un refus`() = runBlocking {
        answer("""{"levels":[]}""")
        assertNull(waveforms.find(7, downloaded = true))
        assertNull(waveforms.find(7, downloaded = true))
        assertEquals(1, web.requestCount)
        assertEquals(emptyMap<Pair<String, String>, String>(), pages.pages)
    }

    @Test
    fun `une panne se retente la fois suivante`() = runBlocking {
        web.enqueue(MockResponse.Builder().onRequestStart(SocketEffect.ShutdownConnection).build())
        assertNull(waveforms.find(7, downloaded = true))
        answer("Bad gateway", code = 502)
        assertNull(waveforms.find(7, downloaded = true))
        answer("<html>Wi-Fi de la gare</html>")
        assertNull(waveforms.find(7, downloaded = true))

        answer("""{"levels":[5]}""")
        assertEquals(listOf(5), waveforms.find(7, downloaded = true)?.levels)
    }

    @Test
    fun `le lecteur rattrape une panne a l'ouverture suivante, sans demande de trop`() = runBlocking {
        withTimeout(10_000) {
            val openings = MutableSharedFlow<Unit>()
            val shown = Channel<Waveform?>(Channel.UNLIMITED)
            val screen = launch { waveforms.watch(7, downloaded = true, openings).collect(shown::send) }
            suspend fun open() {
                openings.subscriptionCount.first { it > 0 } // la recherche précédente est finie
                openings.emit(Unit)
            }

            answer("Bad gateway", code = 502)
            assertNull(shown.receive())
            answer("Bad gateway", code = 502)
            open()
            assertNull(shown.receive())
            answer("""{"levels":[5]}""")
            open()
            assertEquals(listOf(5), shown.receive()?.levels)
            assertEquals(3, web.requestCount)

            open()
            assertEquals("déjà connue", listOf(5), shown.receive()?.levels)
            assertEquals(3, web.requestCount)
            screen.cancel()
        }
    }

    @Test
    fun `le meme numero sur un autre serveur est un autre episode`() = runBlocking {
        answer("""{"error":"this episode has no waveform"}""", code = 404)
        assertNull(waveforms.find(7, downloaded = true))
        answer("""{"levels":[5]}""")
        waveforms.find(8, downloaded = true)

        MockWebServer().use { other ->
            other.start()
            connection = ServerConnection(other.url("/"), "noz_autre")
            assertNull(waveforms.find(8, downloaded = false))
            other.enqueue(MockResponse(code = 200, body = """{"levels":[9]}"""))
            assertEquals(listOf(9), waveforms.find(7, downloaded = true)?.levels)
        }
    }
}
