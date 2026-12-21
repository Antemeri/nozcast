package io.github.antemeri.nozcast.settings

import java.net.URI
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/** Serveur choisi dans les réglages. [url] n'a pas de chemin : `https://nozcast.example.com/`. */
data class ServerConnection(val url: HttpUrl, val token: String) {
    /** Range les données du téléphone par serveur. Ne contient pas le jeton. */
    val key get() = url.toString()

    // Écrit à la main pour que le jeton n'apparaisse jamais dans un journal.
    override fun toString() = "ServerConnection($url)"
}

const val DEFAULT_SERVER_URL = "https://nozcast.example.com"

private val PrivateIp = Regex("""(10|127|192\.168|172\.(1[6-9]|2\d|3[01]))\.[\d.]+(:\d+)?(/.*)?""")

/**
 * Comprend une adresse tapée à la main : `nozcast.example.com`, `10.0.0.5:8080`, ou une adresse
 * copiée depuis le navigateur. Renvoie null si elle est inutilisable.
 */
fun parseServerUrl(input: String): HttpUrl? {
    val text = input.trim()
    val full = when {
        "://" in text -> text
        PrivateIp.matches(text) -> "http://$text"
        else -> "https://$text"
    }
    val url = full.toHttpUrlOrNull() ?: return null
    return HttpUrl.Builder().scheme(url.scheme).host(url.host).port(url.port).build()
}

/**
 * Lit un QR code de connexion généré par le serveur web :
 * `nozcast://connect?url=https%3A%2F%2Fnozcast.example.com&token=noz_...`
 * Renvoie null si le QR code n'est pas valide.
 */
fun parseConnectionQr(raw: String): ServerConnection? {
    val uri = runCatching { URI(raw.trim()) }.getOrNull() ?: return null
    if (!uri.scheme.equals("nozcast", ignoreCase = true)) return null
    if (!uri.host.equals("connect", ignoreCase = true)) return null
    val query = uri.rawQuery ?: return null
    val params = query.split('&').mapNotNull { part ->
        val sep = part.indexOf('=')
        if (sep <= 0) return@mapNotNull null
        val key = URLDecoder.decode(part.substring(0, sep), StandardCharsets.UTF_8)
        val value = URLDecoder.decode(part.substring(sep + 1), StandardCharsets.UTF_8)
        key to value
    }.toMap()
    val url = parseServerUrl(params["url"] ?: return null) ?: return null
    val token = params["token"]?.trim()?.takeIf { it.isNotEmpty() && it.all { ch -> ch in '!'..'~' } } ?: return null
    return ServerConnection(url, token)
}

/** L'adresse telle qu'on l'affiche, sans barre oblique finale. */
fun HttpUrl.display(): String = toString().trimEnd('/')
