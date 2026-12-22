package io.github.antemeri.nozcast.player

import android.os.Bundle
import androidx.core.net.toUri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.db.LastEpisode
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.episodeUi

// Un MediaItem est la fiche d'un morceau chez Media3 : titre, pochette, et nos propres données
// dans « extras ». C'est elle qui voyage entre les écrans, le service et la notification.

internal const val KEY_SERVER = "server"
internal const val KEY_SPEED = "speed"
internal const val KEY_START = "start"
internal const val KEY_SKIP_INTRO = "skip_intro"
internal const val KEY_SKIP_OUTRO = "skip_outro"
private const val KEY_PODCAST = "podcast"
private const val KEY_SMALL_IMAGE = "small_image"
private const val KEY_LARGE_IMAGE = "large_image"
private const val KEY_LINK = "link"

/** Serveur d'où vient l'épisode. Rempli par le service. */
internal val MediaItem.server: String? get() = mediaMetadata.extras?.getString(KEY_SERVER)

internal val MediaItem.podcastId: Long get() = mediaMetadata.extras?.getLong(KEY_PODCAST) ?: 0

/** Vitesse retenue pour ce podcast. Remplie par le service. */
internal val MediaItem.speed: Float get() = mediaMetadata.extras?.getFloat(KEY_SPEED, 1f) ?: 1f

/** Position où reprendre, pour un épisode lancé par la file d'attente. Remplie par le service. */
internal val MediaItem.startMs: Long get() = mediaMetadata.extras?.getLong(KEY_START) ?: 0

internal val MediaItem.skipIntroMs: Long get() = (mediaMetadata.extras?.getInt(KEY_SKIP_INTRO) ?: 0).coerceIn(0, 600) * 1000L

internal val MediaItem.skipOutroMs: Long get() = (mediaMetadata.extras?.getInt(KEY_SKIP_OUTRO) ?: 0).coerceIn(0, 600) * 1000L

internal val MediaItem.durationMs: Long get() = mediaMetadata.durationMs ?: 0

/**
 * Ce qu'une commande vocale demande au lecteur, ou null pour un épisode choisi dans une liste. Vide pour « joue
 * Nozcast » : Android Auto et l'Assistant envoient alors un morceau sans numéro.
 */
internal val MediaItem.spokenWords: String?
    get() = if (mediaId.isEmpty() && requestMetadata.mediaUri == null) requestMetadata.searchQuery.orEmpty() else null

internal inline fun MediaItem.withExtras(change: Bundle.() -> Unit): MediaItem {
    val extras = Bundle(mediaMetadata.extras ?: Bundle.EMPTY).apply(change)
    return buildUpon().setMediaMetadata(mediaMetadata.buildUpon().setExtras(extras).build()).build()
}

fun EpisodeUi.toMediaItem() = mediaItem(
    id, podcastId, title, podcastTitle, cover.smallImage, cover.largeImage, durationSeconds * 1000L, link,
    skipIntroSeconds = skipIntroSeconds, skipOutroSeconds = skipOutroSeconds,
)

internal fun LastEpisode.toMediaItem() =
    mediaItem(episodeId, podcastId, title, podcastTitle, smallImage, largeImage, durationMs)

internal fun EpisodeCard.toMediaItem() =
    mediaItem(episodeId, podcastId, title, podcastTitle, smallImage, largeImage, durationMs)

fun EpisodeCard.toEpisodeUi(): EpisodeUi =
    episodeUi(episodeId, podcastId, title, podcastTitle, smallImage, largeImage, durationMs)

fun EpisodeUi.toCard() = EpisodeCard(
    id, podcastId, title, podcastTitle, cover.smallImage, cover.largeImage, durationSeconds * 1000L,
)

private fun mediaItem(
    id: Long, podcastId: Long, title: String, podcastTitle: String,
    smallImage: String?, largeImage: String?, durationMs: Long, link: String = "",
    skipIntroSeconds: Int = 0, skipOutroSeconds: Int = 0,
) = MediaItem.Builder()
    .setMediaId(id.toString())
    .setMediaMetadata(
        MediaMetadata.Builder()
            .setTitle(title)
            .setArtist(podcastTitle)
            .setArtworkUri(sharedCover(smallImage)?.toUri())
            .setDurationMs(durationMs)
            .setMediaType(MediaMetadata.MEDIA_TYPE_PODCAST_EPISODE)
            .setIsPlayable(true)
            .setIsBrowsable(false)
            .setExtras(
                Bundle().apply {
                    putLong(KEY_PODCAST, podcastId)
                    putString(KEY_SMALL_IMAGE, smallImage)
                    putString(KEY_LARGE_IMAGE, largeImage)
                    if (link.isNotBlank()) putString(KEY_LINK, link)
                    if (skipIntroSeconds > 0) putInt(KEY_SKIP_INTRO, skipIntroSeconds)
                    if (skipOutroSeconds > 0) putInt(KEY_SKIP_OUTRO, skipOutroSeconds)
                }
            )
            .build()
    )
    .build()

internal fun MediaItem.toLastEpisode(): LastEpisode? {
    val extras = mediaMetadata.extras
    return LastEpisode(
        server = server ?: return null,
        episodeId = mediaId.toLongOrNull() ?: return null,
        podcastId = podcastId,
        title = mediaMetadata.title?.toString().orEmpty(),
        podcastTitle = mediaMetadata.artist?.toString().orEmpty(),
        smallImage = extras?.getString(KEY_SMALL_IMAGE),
        largeImage = extras?.getString(KEY_LARGE_IMAGE),
        durationMs = durationMs,
    )
}

/** Retrouve l'épisode à afficher quand l'appli s'ouvre alors que la lecture tourne déjà. */
fun MediaItem.toEpisodeUi(): EpisodeUi? = episodeUi(
    id = mediaId.toLongOrNull() ?: return null,
    podcastId = podcastId,
    title = mediaMetadata.title?.toString().orEmpty(),
    podcastTitle = mediaMetadata.artist?.toString().orEmpty(),
    smallImage = mediaMetadata.extras?.getString(KEY_SMALL_IMAGE),
    largeImage = mediaMetadata.extras?.getString(KEY_LARGE_IMAGE),
    durationMs = durationMs,
    link = mediaMetadata.extras?.getString(KEY_LINK).orEmpty(),
)

fun LastEpisode.toEpisodeUi(): EpisodeUi =
    episodeUi(episodeId, podcastId, title, podcastTitle, smallImage, largeImage, durationMs)
