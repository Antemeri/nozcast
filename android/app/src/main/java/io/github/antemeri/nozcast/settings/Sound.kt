package io.github.antemeri.nozcast.settings

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Ce que le téléphone change au son d'un podcast, en plus de sa vitesse. */
@Serializable
data class Sound(
    /** Raccourcir les silences. */
    val trimSilence: Boolean = false,
    /** Remonter les voix trop basses. */
    val boostVoice: Boolean = false,
)

/** Son de ce podcast : celui d'origine tant que rien n'a été choisi pour lui. */
fun AppSettings.soundOf(server: String?, podcastId: Long): Sound = podcastSounds[soundKey(server, podcastId)] ?: Sound()

fun AppSettings.withSound(server: String, podcastId: Long, sound: Sound): AppSettings {
    val key = soundKey(server, podcastId)
    return copy(podcastSounds = if (sound == Sound()) podcastSounds - key else podcastSounds + (key to sound))
}

/** Le même numéro désigne un autre podcast sur un autre serveur. */
private fun soundKey(server: String?, podcastId: Long) = "$podcastId@$server"

/** Rattache les réglages son et alertes par podcast d'une ancienne clé serveur à la clé du compte. */
fun AppSettings.migrateServer(from: String, to: String): AppSettings {
    if (from == to) return this
    val suffix = "@$from"
    fun <V> Map<String, V>.rekey(): Map<String, V> {
        if (keys.none { it.endsWith(suffix) }) return this
        val out = toMutableMap()
        keys.filter { it.endsWith(suffix) }.forEach { oldKey ->
            val value = out.remove(oldKey) ?: return@forEach
            val newKey = oldKey.removeSuffix(suffix) + "@$to"
            out.putIfAbsent(newKey, value)
        }
        return out
    }
    val newSounds = podcastSounds.rekey()
    val newAlerts = alerts.podcasts.rekey()
    return if (newSounds === podcastSounds && newAlerts === alerts.podcasts) {
        this
    } else {
        copy(podcastSounds = newSounds, alerts = alerts.copy(podcasts = newAlerts))
    }
}

private val SoundJson = Json { ignoreUnknownKeys = true }

internal fun writeSounds(sounds: Map<String, Sound>): String = SoundJson.encodeToString(sounds)

/** Un texte illisible ne bloque rien : ces podcasts retrouvent leur son d'origine. */
internal fun readSounds(saved: String?): Map<String, Sound> =
    saved?.let { runCatching { SoundJson.decodeFromString<Map<String, Sound>>(it) }.getOrNull() }.orEmpty()
