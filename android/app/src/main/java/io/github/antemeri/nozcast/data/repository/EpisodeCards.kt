package io.github.antemeri.nozcast.data.repository

import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.settings.ServerConnection
import kotlin.math.roundToLong

/** Adresses d'une image du serveur : réduite, puis d'origine. */
fun ServerConnection.images(path: String): Pair<String?, String?> {
    val image = url.resolve(path)
    return image?.newBuilder()?.setQueryParameter("size", "small")?.build()?.toString() to image?.toString()
}

fun Episode.toCard(server: ServerConnection): EpisodeCard {
    val (small, large) = server.images(imageUrl)
    return EpisodeCard(id, podcastId, title, podcastTitle, small, large, (durationSeconds * 1000).roundToLong())
}
