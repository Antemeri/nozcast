package io.github.antemeri.nozcast.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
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
    /** Le serveur n'accepte pas la demande telle qu'elle est faite (HTTP 400). */
    BadRequest,
    /** Le jeton est bon, mais ce compte n'a pas le droit : la route est réservée aux administrateurs. */
    Forbidden,
    /** Ressource introuvable (HTTP 404). */
    NotFound,
    /** Action incompatible avec l'état actuel sur le serveur (HTTP 409 : streaming, non abonné, suppression à confirmer…). */
    Conflict,
    /** Impossible de chiffrer le jeton via le Keystore Android. */
    Keystore,
}

/** Un échec expliqué, avec la cause technique à montrer en petit pour comprendre ce qui s'est passé. */
data class LoadFailure(val error: LoadError, val detail: String? = null)

class NotConfiguredException : Exception("Aucun serveur enregistré")

/** Le serveur refuse l'adresse du flux qu'on lui donne. */
class BadFeedException(val refusal: HttpException) : Exception(refusal)

/** Un refus de l'API : `{"error":"..."}`, avec ce qu'une règle `keep_last` supprimerait. */
@Serializable
internal data class ApiErrorBody(
    val error: String = "",
    @SerialName("would_delete_count") val wouldDeleteCount: Int? = null,
    @SerialName("would_delete_bytes") val wouldDeleteBytes: Long? = null,
)

private val ErrorJson = Json { ignoreUnknownKeys = true }

/** Exécute [block] et traduit un échec attendu. Une vraie erreur de code, elle, n'est pas cachée. */
suspend fun <T> loading(onError: (LoadError) -> Unit, block: suspend () -> T): T? =
    loadingDetailed({ onError(it.error) }, block)

/** Comme [loading], avec en plus la cause technique de l'échec. */
suspend fun <T> loadingDetailed(onError: (LoadFailure) -> Unit, block: suspend () -> T): T? = try {
    block()
} catch (e: NotConfiguredException) {
    onError(LoadFailure(LoadError.NotConfigured))
    null
} catch (e: BadFeedException) {
    onError(e.refusal.toFailure().copy(error = LoadError.BadFeed))
    null
} catch (e: HttpException) {
    onError(e.toFailure())
    null
} catch (e: SerializationException) {
    // Une page web à la place du JSON attendu.
    onError(LoadFailure(LoadError.NotNozcast, e.message?.take(160) ?: "Invalid JSON"))
    null
} catch (e: IOException) {
    onError(e.toFailure())
    null
}

/** Lit l'erreur JSON renvoyée par l'API, ou null si elle est absente ou illisible. Ne se lit qu'une fois. */
internal fun HttpException.serverError(): ApiErrorBody? = runCatching {
    val body = response()?.errorBody()?.string().orEmpty()
    if (body.isBlank()) null else ErrorJson.decodeFromString<ApiErrorBody>(body)
}.getOrNull()

internal fun HttpException.toFailure(): LoadFailure {
    val serverText = serverError()?.error?.trim()?.takeIf { it.isNotEmpty() }
    val error = when (code()) {
        401 -> LoadError.Unauthorized
        403 -> LoadError.Forbidden
        404 -> if (serverText != null) LoadError.NotFound else LoadError.NotNozcast
        409 -> LoadError.Conflict
        400 -> LoadError.BadRequest
        422 -> LoadError.BadFeed
        in 500..599 -> LoadError.Server
        else -> LoadError.NotNozcast
    }
    val status = "HTTP ${code()}" + message().takeIf { it.isNotBlank() }?.let { " $it" }.orEmpty()
    val detail = if (serverText != null) "$status — $serverText" else status
    return LoadFailure(error, detail)
}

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
