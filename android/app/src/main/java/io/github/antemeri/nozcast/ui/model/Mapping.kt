package io.github.antemeri.nozcast.ui.model

import androidx.compose.ui.graphics.Color
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.roundToInt
import kotlin.time.Clock
import kotlin.time.Duration.Companion.days
import kotlin.time.Instant
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.DirectoryResult
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.api.playable
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.repository.Catalog
import io.github.antemeri.nozcast.data.repository.epochMs
import io.github.antemeri.nozcast.data.repository.images
import io.github.antemeri.nozcast.settings.ServerConnection

// Passage des données du serveur à ce que les écrans affichent.

/** Un épisode est « nouveau » s'il a moins de deux semaines et n'a jamais été commencé. */
private val NewEpisodeAge = 14.days

/** Couleurs des pochettes de remplacement : fond et texte. */
private val CoverColors = listOf(
    Color(0xFF8A4630) to Color(0xFFF6C2A3),
    Color(0xFF4A5530) to Color(0xFFD7E2A8),
    Color(0xFF2F463A) to Color(0xFFB1DBC0),
    Color(0xFF5A3540) to Color(0xFFEDBFC6),
    Color(0xFF6E5220) to Color(0xFFF2CF85),
    Color(0xFF2F4148) to Color(0xFFAFCFD8),
)

fun Catalog.toUi(now: Instant = Clock.System.now()): CatalogUi {
    val newCounts = latestUnplayed
        .filter { episode -> episode.published()?.let { now - it < NewEpisodeAge } == true }
        .groupingBy { it.podcastId }
        .eachCount()
    val all = podcasts.map { it.toUi(server, newCounts[it.id] ?: 0) }

    // D'abord les favoris, puis ce qui est en cours d'écoute, puis ce qui a du nouveau.
    val listened = inProgress.map { it.podcastId }.distinct()
    val favorites = all.sortedWith(
        compareByDescending<PodcastUi> { it.isFavorite }
            .thenBy { podcast ->
                listened.indexOf(podcast.id).let { if (it < 0) Int.MAX_VALUE else it }
            }
            .thenByDescending { it.newCount }
            .thenByDescending { it.toHearCount > 0 }
    )

    return CatalogUi(
        podcasts = all,
        favorites = favorites,
        resume = inProgress.map { it.toUi(server, now) },
    )
}

fun Podcast.toUi(server: ServerConnection, newCount: Int = 0) = PodcastUi(
    id = id,
    title = title,
    cover = coverStyle(id, title, server, coverUrl),
    episodeCount = episodeCount,
    toHearCount = toHearCount,
    downloadedCount = downloadedCount,
    newCount = newCount,
    paused = !isSubscribed,
    downloadMode = DownloadChoice.of(downloadMode),
    maxNewPerCheck = maxNewPerCheck,
    checkEveryMinutes = checkEveryMinutes,
    keepLast = keepLast,
    deletePlayedOnly = deletePlayedOnly,
    groupsEnabled = groupsEnabled,
    isFavorite = isFavorite,
    skipIntroSeconds = skipIntroSeconds,
    skipOutroSeconds = skipOutroSeconds,
    folderIds = folderIds,
    details = PodcastDetails(
        bytes = downloadedBytes,
        author = author,
        language = language,
        website = link,
        feedUrl = feedUrl,
        webUrl = server.url.newBuilder().addPathSegments("podcasts/$id").build().toString(),
        pendingCount = pendingCount,
        failedCount = failedCount,
        lastChecked = lastCheckedAt?.let { runCatching { Instant.parse(it) }.getOrNull() }?.let(::formatDateTime),
        lastError = lastError?.takeIf { it.isNotBlank() },
    ),
)

fun DirectoryResult.toUi(server: ServerConnection): DirectoryUi {
    val (small, large) = imageUrl?.let(server::images) ?: (null to null)
    // Pas encore de numéro de podcast : l'adresse du flux choisit la couleur des initiales.
    return DirectoryUi(title, author, feedUrl, coverStyle(feedUrl.hashCode().toLong(), title, small, large), podcastId, !isSubscribed)
}

fun Episode.toUi(
    server: ServerConnection,
    now: Instant = Clock.System.now(),
    locale: Locale = Locale.getDefault(),
) = EpisodeUi(
    id = id,
    podcastId = podcastId,
    podcastTitle = podcastTitle,
    title = title,
    cover = coverStyle(podcastId, podcastTitle, server, imageUrl),
    durationSeconds = durationSeconds.roundToInt(),
    positionSeconds = positionSeconds.roundToInt(),
    listening = when (listening) {
        ApiValues.IN_PROGRESS -> Listening.InProgress
        ApiValues.PLAYED -> Listening.Played
        else -> Listening.Unplayed
    },
    downloaded = state == ApiValues.DOWNLOADED,
    playable = playable,
    date = published()?.let { formatDate(it, now, locale) },
    listenedAtMs = listenedAt?.let(::epochMs) ?: 0,
    season = season,
    number = number,
    group = group?.name,
    hasChapters = hasChapters,
    hasTranscript = hasTranscript,
    skipIntroSeconds = skipIntroSeconds,
    skipOutroSeconds = skipOutroSeconds,
    dismissed = dismissed,
    link = link,
)

/** Remplace la position du serveur par celle du téléphone si cette dernière est plus récente. */
fun EpisodeUi.withLocal(local: LocalProgress?): EpisodeUi {
    // À la seconde près, comme les dates du serveur.
    if (local == null || local.updatedAt / 1000 < listenedAtMs / 1000) return this
    return copy(
        positionSeconds = (local.positionMs / 1000).toInt(),
        listening = when {
            local.played -> Listening.Played
            local.positionMs > 0 -> Listening.InProgress
            else -> Listening.Unplayed
        },
    )
}

fun List<EpisodeUi>.withLocal(local: Map<Long, LocalProgress>) = map { it.withLocal(local[it.id]) }

/** Épisode reconstruit depuis le lecteur, sans passer par le serveur. */
fun episodeUi(
    id: Long, podcastId: Long, title: String, podcastTitle: String,
    smallImage: String?, largeImage: String?, durationMs: Long, link: String = "",
) = EpisodeUi(
    id = id,
    podcastId = podcastId,
    podcastTitle = podcastTitle,
    title = title,
    cover = coverStyle(podcastId, podcastTitle, smallImage, largeImage),
    durationSeconds = (durationMs / 1000).toInt(),
    link = link,
)

private fun Episode.published(): Instant? = publishedAt?.let(Instant::parseOrNull)

/** « 16 déc. », avec l'année si ce n'est pas celle en cours. */
/** Date et heure à la façon du téléphone : « 17 déc. 2026 22:51 ». */
private fun formatDateTime(date: Instant): String =
    DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT, Locale.getDefault())
        .format(Date(date.toEpochMilliseconds()))

private fun formatDate(date: Instant, now: Instant, locale: Locale): String {
    fun format(pattern: String, at: Instant) =
        SimpleDateFormat(pattern, locale).format(Date(at.toEpochMilliseconds()))
    val sameYear = format("yyyy", date) == format("yyyy", now)
    // Français : « 17 déc. » ; anglais : « Dec 17 » (et « Dec 17, 2025 »).
    val pattern = when {
        locale.language == "en" -> if (sameYear) "MMM d" else "MMM d, yyyy"
        else -> if (sameYear) "d MMM" else "d MMM yyyy"
    }
    return format(pattern, date)
}

private fun coverStyle(
    podcastId: Long,
    title: String,
    server: ServerConnection,
    path: String,
): CoverStyle {
    val (small, large) = server.images(path)
    return coverStyle(podcastId, title, small, large)
}

private fun coverStyle(podcastId: Long, title: String, smallImage: String?, largeImage: String?): CoverStyle {
    val (background, foreground) = CoverColors[podcastId.mod(CoverColors.size)]
    return CoverStyle(coverTag(title), background, foreground, smallImage, largeImage)
}

/** Deux lettres tirées du titre : « Cap & Sillage » donne « Cs ». */
fun coverTag(title: String): String {
    val words = title.split(Regex("[^\\p{L}\\p{N}]+")).filter { it.isNotEmpty() }
    val letters = when (words.size) {
        0 -> "?"
        1 -> words[0].take(2)
        else -> "${words[0].first()}${words[1].first()}"
    }
    return letters.lowercase().replaceFirstChar { it.uppercase() }
}
