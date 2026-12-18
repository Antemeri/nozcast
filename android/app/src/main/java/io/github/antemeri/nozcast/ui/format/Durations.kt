package io.github.antemeri.nozcast.ui.format

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import java.text.DecimalFormatSymbols
import kotlin.math.roundToInt
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PodcastUi

/** Position ou compte à rebours : « 41:12 », « 1:17:28 ». */
fun formatClock(seconds: Int): String {
    val total = seconds.coerceAtLeast(0)
    val hours = total / 3600
    val minutes = total / 60 % 60
    val rest = (total % 60).twoDigits()
    return if (hours > 0) "$hours:${minutes.twoDigits()}:$rest" else "$minutes:$rest"
}

/** Heure de la journée : 1320 minutes depuis minuit donnent « 22:00 ». */
fun formatTime(minuteOfDay: Int): String = "${(minuteOfDay / 60).twoDigits()}:${(minuteOfDay % 60).twoDigits()}"

/** Arrondit à la minute la plus proche, avec au moins une minute s'il reste quelque chose. */
fun roundToMinutes(seconds: Int): Int = when {
    seconds <= 0 -> 0
    seconds < 60 -> 1
    else -> (seconds + 30) / 60
}

/** Durée en toutes lettres : « 1 h 04 », « 19 min ». */
@Composable
fun durationText(seconds: Int): String {
    val minutes = roundToMinutes(seconds)
    return if (minutes >= 60) {
        stringResource(R.string.duration_hours_minutes, minutes / 60, minutes % 60)
    } else {
        stringResource(R.string.duration_minutes, minutes)
    }
}

/** Taille d'un fichier : « 25 Mo », « 1,2 Go ». */
@Composable
fun sizeText(bytes: Long): String {
    val megabytes = (bytes + 500_000) / 1_000_000
    if (megabytes < 1000) return stringResource(R.string.size_megabytes, megabytes)
    val tenths = (megabytes + 50) / 100
    return stringResource(R.string.size_gigabytes, tenths / 10, tenths % 10)
}

/** « 214 épisodes · 38 à écouter · en pause ». Les nombres nuls ne sont pas écrits. */
@Composable
fun podcastFacts(podcast: PodcastUi): String = listOfNotNull(
    pluralStringResource(R.plurals.episode_count, podcast.episodeCount, podcast.episodeCount)
        .takeIf { podcast.episodeCount > 0 },
    pluralStringResource(R.plurals.to_hear_count, podcast.toHearCount, podcast.toHearCount)
        .takeIf { podcast.toHearCount > 0 },
    stringResource(R.string.podcast_paused).takeIf { podcast.paused },
).joinToString(" · ")

/** « Saison 2 », « S2 É14 », « Épisode 14 » : vide si le flux ne numérote pas l'épisode. */
@Composable
fun episodeNumbering(episode: EpisodeUi): String? = when {
    episode.season != null && episode.number != null ->
        stringResource(R.string.episode_season_number, episode.season, episode.number)
    episode.season != null -> stringResource(R.string.episode_season, episode.season)
    episode.number != null -> stringResource(R.string.episode_number, episode.number)
    else -> null
}

/** « Groupe · S2 É14 · 16 déc. · 24 min · Non écouté ». */
@Composable
fun episodeFacts(episode: EpisodeUi): String = listOfNotNull(
    episode.group,
    episodeNumbering(episode),
    episode.date,
    when {
        episode.durationSeconds <= 0 -> null // durée inconnue du serveur
        episode.listening == Listening.InProgress ->
            stringResource(R.string.time_remaining, durationText(episode.remainingSeconds))
        else -> durationText(episode.durationSeconds)
    },
    stringResource(
        when {
            episode.listening == Listening.InProgress -> R.string.episode_in_progress
            episode.listening == Listening.Played -> R.string.episode_played
            !episode.downloaded -> R.string.episode_not_downloaded
            else -> R.string.episode_unplayed
        }
    ),
).joinToString(" · ")

private fun Int.twoDigits() = toString().padStart(2, '0')

/** « 1,2× » ou « 1× » : séparateur de la langue, sans décimale inutile. */
fun speedText(speed: Float): String {
    val tenths = (speed * 10).roundToInt()
    val separator = DecimalFormatSymbols.getInstance().decimalSeparator
    return if (tenths % 10 == 0) "${tenths / 10}×" else "${tenths / 10}$separator${tenths % 10}×"
}
