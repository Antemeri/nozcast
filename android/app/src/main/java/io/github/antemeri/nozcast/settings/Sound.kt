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

private val SoundJson = Json { ignoreUnknownKeys = true }

internal fun writeSounds(sounds: Map<String, Sound>): String = SoundJson.encodeToString(sounds)

/** Un texte illisible ne bloque rien : ces podcasts retrouvent leur son d'origine. */
internal fun readSounds(saved: String?): Map<String, Sound> =
    saved?.let { runCatching { SoundJson.decodeFromString<Map<String, Sound>>(it) }.getOrNull() }.orEmpty()
