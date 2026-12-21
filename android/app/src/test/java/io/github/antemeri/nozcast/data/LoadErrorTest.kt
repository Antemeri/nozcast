package io.github.antemeri.nozcast.data

import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import retrofit2.HttpException
import retrofit2.Response
import java.io.IOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import javax.net.ssl.SSLHandshakeException

/** Chaque cause réseau doit donner son propre message, pas un « injoignable » générique. */
class LoadErrorTest {
    private fun error(e: IOException) = e.toFailure().error

    @Test
    fun `nom inconnu`() = assertEquals(LoadError.DnsFailed, error(UnknownHostException("Unable to resolve host")))

    @Test
    fun `port ferme, meme enveloppe par OkHttp`() {
        val wrapped = IOException("Failed to connect to /10.0.0.5:8080", ConnectException("isConnected failed: ECONNREFUSED (Connection refused)"))
        assertEquals(LoadError.Refused, error(wrapped))
    }

    @Test
    fun `aucune route`() = assertEquals(LoadError.NoRoute, error(NoRouteToHostException("No route to host")))

    @Test
    fun `delai depasse`() = assertEquals(LoadError.Timeout, error(SocketTimeoutException("timeout")))

    @Test
    fun `certificat`() = assertEquals(LoadError.Certificate, error(SSLHandshakeException("bad cert")))

    @Test
    fun `reseau coupe`() = assertEquals(LoadError.Unreachable, error(ConnectException("Network is unreachable")))

    @Test
    fun `reconnait une destination sur le reseau local`() {
        val local = "SocketTimeoutException: failed to connect to nozcast.example.com/10.0.0.5 (port 443) from /10.0.0.85 (port 52276) after 10000ms"
        assertTrue(local.pointsToLocalNetwork())
        assertTrue("failed to connect to /10.0.0.5 (port 8080)".pointsToLocalNetwork())
        assertTrue("failed to connect to host/172.20.1.1 (port 443)".pointsToLocalNetwork())
    }

    @Test
    fun `une destination publique n'est pas le reseau local meme depuis un telephone en Wi-Fi`() {
        val publicTarget = "failed to connect to nozcast.example.com/203.0.113.7 (port 443) from /10.0.0.85 (port 52276)"
        assertTrue(!publicTarget.pointsToLocalNetwork())
        assertTrue(!"failed to connect to host/172.32.0.1".pointsToLocalNetwork())
        assertTrue(!(null as String?).pointsToLocalNetwork())
    }

    @Test
    fun `le detail nomme la vraie cause`() {
        val detail = IOException("Failed to connect", UnknownHostException("Unable to resolve host \"nozcast.example.com\"")).toFailure().detail
        assertTrue(detail!!.startsWith("UnknownHostException"))
        assertTrue("nozcast.example.com" in detail)
    }

    @Test
    fun `http 404 et 409 ont leurs propres erreurs avec le message serveur`() {
        val body409 = """{"error":"streaming only"}""".toResponseBody("application/json".toMediaType())
        val failure409 = HttpException(Response.error<Unit>(409, body409)).toFailure()
        assertEquals(LoadError.Conflict, failure409.error)
        assertTrue(failure409.detail!!.contains("streaming only"))

        val body404 = """{"error":"not found"}""".toResponseBody("application/json".toMediaType())
        val failure404 = HttpException(Response.error<Unit>(404, body404)).toFailure()
        assertEquals(LoadError.NotFound, failure404.error)
    }
}
