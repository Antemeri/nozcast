package io.github.antemeri.nozcast.data

import kotlinx.serialization.SerializationException
import retrofit2.HttpException
import java.io.IOException
import java.io.InterruptedIOException
import java.net.NoRouteToHostException
import java.net.UnknownHostException
import java.net.UnknownServiceException
import javax.net.ssl.SSLException

/** Raisons d'échec que l'appli sait expliquer. */
enum class LoadError {
    NotConfigured, Unauthorized,
    /** Le téléphone n'a pas de réseau, ou la connexion s'est coupée. */
    Unreachable,
    /** Le nom du serveur n'est pas résolu (DNS). */
    DnsFailed,
    /** Le serveur est joint, mais rien n'écoute sur ce port. */
    Refused,
    /** Aucun chemin vers cette adresse : pare-feu, mauvais réseau, IP fausse. */
    NoRoute,
    Timeout, Insecure, Certificate, NotNozcast, Server, BadFeed,
    /** Le jeton est bon, mais ce compte n'a pas le droit : la route est réservée aux administrateurs. */
    Forbidden,
}

/** Un échec expliqué, avec la cause technique à montrer en petit pour comprendre ce qui s'est passé. */
data class LoadFailure(val error: LoadError, val detail: String? = null)

class NotConfiguredException : Exception("Aucun serveur enregistré")

/** Exécute [block] et traduit un échec attendu. Une vraie erreur de code, elle, n'est pas cachée. */
suspend fun <T> loading(onError: (LoadError) -> Unit, block: suspend () -> T): T? =
    loadingDetailed({ onError(it.error) }, block)

/** Comme [loading], avec en plus la cause technique de l'échec. */
suspend fun <T> loadingDetailed(onError: (LoadFailure) -> Unit, block: suspend () -> T): T? = try {
    block()
} catch (e: NotConfiguredException) {
    onError(LoadFailure(LoadError.NotConfigured))
    null
} catch (e: HttpException) {
    onError(e.toFailure())
    null
} catch (e: SerializationException) {
    // Une page web à la place du JSON attendu.
    onError(LoadFailure(LoadError.NotNozcast, "Réponse qui n'est pas du JSON Nozcast"))
    null
} catch (e: IOException) {
    onError(e.toFailure())
    null
}

internal fun HttpException.toFailure() = LoadFailure(
    when (code()) {
        401 -> LoadError.Unauthorized
        403 -> LoadError.Forbidden
        400, 422 -> LoadError.BadFeed // adresse de flux invalide, ou flux illisible
        in 500..599 -> LoadError.Server
        else -> LoadError.NotNozcast
    },
    "HTTP ${code()}" + message().takeIf { it.isNotBlank() }?.let { " $it" }.orEmpty(),
)

/**
 * Cherche la cause réelle dans la chaîne d'exceptions : OkHttp enveloppe souvent l'erreur
 * du système (« Failed to connect to… » autour de « ECONNREFUSED »).
 */
internal fun IOException.toFailure(): LoadFailure {
    val chain = generateSequence<Throwable>(this) { it.cause }.take(6).toList()
    val error = when {
        chain.any { it is UnknownHostException } -> LoadError.DnsFailed
        chain.any { it is UnknownServiceException } -> LoadError.Insecure // HTTP en clair bloqué par Android
        chain.any { it is SSLException } -> LoadError.Certificate
        chain.any { it is NoRouteToHostException } -> LoadError.NoRoute
        chain.any { it.message?.contains("refused", ignoreCase = true) == true } -> LoadError.Refused
        chain.any { it is InterruptedIOException } -> LoadError.Timeout
        else -> LoadError.Unreachable
    }
    // Le dernier maillon est le plus précis ; on garde un texte court.
    val cause = chain.last()
    val message = (cause.message ?: this.message).orEmpty().take(200)
    return LoadFailure(error, "${cause.javaClass.simpleName}${if (message.isEmpty()) "" else ": $message"}")
}

private val ConnectTarget = Regex("""connect to (?:[^\s/]*/)?(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}""")

/**
 * Vrai si le détail d'un échec de connexion vise une adresse du réseau local (10.x, 192.168.x…).
 * Seule la destination compte : l'adresse du téléphone, citée à la suite, est toujours privée.
 */
fun String?.pointsToLocalNetwork(): Boolean {
    val match = ConnectTarget.find(this ?: return false) ?: return false
    val a = match.groupValues[1].toInt()
    val b = match.groupValues[2].toInt()
    return a == 10 || a == 127 || (a == 192 && b == 168) || (a == 172 && b in 16..31) || (a == 169 && b == 254)
}
