package io.github.antemeri.nozcast.settings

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

/** L'adresse telle qu'on l'affiche, sans barre oblique finale. */
fun HttpUrl.display(): String = toString().trimEnd('/')
