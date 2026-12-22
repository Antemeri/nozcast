package io.github.antemeri.nozcast.settings

import java.util.Calendar
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Podcasts dont les nouveaux épisodes sont signalés. */
enum class AlertScope { None, Favorites, Subscriptions }

/** Choix fait pour un seul podcast. Il passe avant le réglage général. */
enum class PodcastAlert { Always, Never }

/** Quand signaler les nouveaux épisodes, et pour quels podcasts. */
@Serializable
data class AlertSettings(
    /** Null tant que la question n'a pas été posée : rien n'est alors vérifié ni signalé. */
    val scope: AlertScope? = null,
    /** Un seul passage par jour, à [dailyMinute], au lieu d'un toutes les trois heures au plus. */
    val daily: Boolean = false,
    /** En minutes depuis minuit, comme les heures du minuteur. */
    val dailyMinute: Int = 8 * 60,
    /** Rien entre [quietFromMinute] et [quietToMinute] : ce qui sort la nuit attend le matin. */
    val quiet: Boolean = true,
    val quietFromMinute: Int = 22 * 60,
    val quietToMinute: Int = 8 * 60,
    /** Podcasts réglés à part, rangés comme leur son : « numéro@serveur ». */
    val podcasts: Map<String, PodcastAlert> = emptyMap(),
)

/** Quelqu'un attend une notification. Sinon, rien n'est vérifié. */
val AlertSettings.wanted: Boolean
    get() = scope == AlertScope.Favorites || scope == AlertScope.Subscriptions || PodcastAlert.Always in podcasts.values

/** Rien n'a encore été choisi, ni pour tous ni pour un podcast : l'accueil pose la question. */
val AlertSettings.unanswered: Boolean get() = scope == null && podcasts.isEmpty()

/** Choix propre à ce podcast, ou null s'il suit le réglage général. */
fun AlertSettings.of(server: String?, podcastId: Long): PodcastAlert? = podcasts[alertKey(server, podcastId)]

fun AlertSettings.with(server: String, podcastId: Long, alert: PodcastAlert?): AlertSettings {
    val key = alertKey(server, podcastId)
    return copy(podcasts = if (alert == null) podcasts - key else podcasts + (key to alert))
}

/** Le même numéro désigne un autre podcast sur un autre serveur. */
private fun alertKey(server: String?, podcastId: Long) = "$podcastId@$server"

fun AlertSettings.waitsFor(server: String, podcastId: Long, favorite: Boolean): Boolean = when (of(server, podcastId)) {
    PodcastAlert.Always -> true
    PodcastAlert.Never -> false
    null -> scope == AlertScope.Subscriptions || scope == AlertScope.Favorites && favorite
}

private const val PASS_EVERY_MS = 3 * 60 * 60 * 1000L
private const val DAY_MINUTES = 24 * 60

/**
 * Heures calmes : début compris, fin exclue. Deux heures égales ne coupent rien. Un passage quotidien en retard les
 * respecte aussi, sauf si l'heure choisie pour lui tombe dedans.
 */
internal fun AlertSettings.isQuiet(now: Calendar): Boolean {
    fun inside(minute: Int) =
        (minute - quietFromMinute).mod(DAY_MINUTES) < (quietToMinute - quietFromMinute).mod(DAY_MINUTES)
    return quiet && inside(now[Calendar.HOUR_OF_DAY] * 60 + now[Calendar.MINUTE]) && !(daily && inside(dailyMinute))
}

/** Heure du passage qui suit celui de [now]. Ce qui tombe dans les heures calmes attend leur fin. */
internal fun AlertSettings.nextPass(now: Calendar): Long {
    if (daily) return now.next(dailyMinute)
    val soon = (now.clone() as Calendar).apply { timeInMillis += PASS_EVERY_MS }
    return when {
        isQuiet(now) -> now.next(quietToMinute)
        isQuiet(soon) -> soon.next(quietToMinute)
        else -> soon.timeInMillis
    }
}

/** La prochaine fois que l'horloge montrera cette heure : aujourd'hui, sinon demain. Calendar suit l'heure d'été. */
private fun Calendar.next(minuteOfDay: Int): Long = (0..1).map { days ->
    (clone() as Calendar).apply {
        add(Calendar.DAY_OF_MONTH, days)
        set(Calendar.HOUR_OF_DAY, minuteOfDay / 60)
        set(Calendar.MINUTE, minuteOfDay % 60)
        set(Calendar.SECOND, 0)
        set(Calendar.MILLISECOND, 0)
    }.timeInMillis
}.first { it > timeInMillis }

private val AlertJson = Json { ignoreUnknownKeys = true; coerceInputValues = true }

internal fun writeAlerts(alerts: AlertSettings): String = AlertJson.encodeToString(alerts)

/** Un texte illisible ne bloque rien : la question sera posée de nouveau. */
internal fun readAlerts(saved: String?): AlertSettings =
    saved?.let { runCatching { AlertJson.decodeFromString<AlertSettings>(it) }.getOrNull() } ?: AlertSettings()
