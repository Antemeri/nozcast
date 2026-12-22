package io.github.antemeri.nozcast.player

import android.content.Context
import androidx.annotation.OptIn
import androidx.core.net.toUri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.MediaConstants
import kotlinx.coroutines.flow.first
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.playable
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.toUi

/**
 * Arborescence de navigation pour Android Auto (et tout client MediaBrowser / Media3).
 *
 * Racine :
 * - À reprendre (en cours d'écoute)
 * - File d'attente (disponible hors ligne)
 * - Sur le téléphone (copies locales hors ligne)
 * - Podcasts (abonnements → épisodes)
 * - Playlists (listes → épisodes)
 */
internal class MediaLibraryTree(
    private val context: Context,
    private val container: AppContainer,
) {
    fun rootItem(): MediaItem = folderItem(ROOT_ID, context.getString(R.string.app_name))

    suspend fun childrenOf(parentId: String): List<MediaItem> = when {
        parentId == ROOT_ID -> listOf(
            folderItem(NODE_RESUME, context.getString(R.string.home_resume)),
            folderItem(NODE_QUEUE, context.getString(R.string.action_queue)),
            folderItem(NODE_PHONE, context.getString(R.string.phone_title)),
            folderItem(NODE_PODCASTS, context.getString(R.string.server_podcasts)),
            folderItem(NODE_PLAYLISTS, context.getString(R.string.playlists_title)),
        )
        parentId == NODE_RESUME -> resumeItems()
        parentId == NODE_QUEUE -> queueItems()
        parentId == NODE_PHONE -> phoneItems()
        parentId == NODE_PODCASTS -> podcastFolders()
        parentId == NODE_PLAYLISTS -> playlistFolders()
        parentId.startsWith(NODE_PODCAST_PREFIX) -> {
            val id = parentId.removePrefix(NODE_PODCAST_PREFIX).toLongOrNull() ?: return emptyList()
            podcastEpisodes(id)
        }
        parentId.startsWith(NODE_PLAYLIST_PREFIX) -> {
            val id = parentId.removePrefix(NODE_PLAYLIST_PREFIX).toLongOrNull() ?: return emptyList()
            playlistEpisodes(id)
        }
        else -> emptyList()
    }

    suspend fun itemFor(mediaId: String): MediaItem? {
        if (mediaId == ROOT_ID) return rootItem()
        if (mediaId in TopFolders) {
            return childrenOf(ROOT_ID).firstOrNull { it.mediaId == mediaId }
        }
        val episodeId = mediaId.toLongOrNull() ?: return null
        val server = container.connections.current() ?: return null
        // Cherche d'abord dans les copies locales ou la file (instantané hors ligne).
        container.downloads.watch(server.key).first()
            .firstOrNull { it.episode.episodeId == episodeId }
            ?.let { return it.episode.toMediaItem() }
        container.queue.watch(server.key).first()
            .firstOrNull { it.episode.episodeId == episodeId }
            ?.let { return it.episode.toMediaItem() }
        val (conn, ep) = loading(onError = {}) { container.podcasts.episode(episodeId) }
            ?: loading(onError = {}) { container.podcasts.savedEpisode(episodeId) }
            ?: return null
        return ep.toUi(conn).toMediaItem()
    }

    /** Dernière recherche : Android Auto l'annonce d'abord, puis en demande les pages. */
    private var lastSearch: Pair<String, List<MediaItem>>? = null

    /** Podcasts, puis épisodes, sous leur propre titre. */
    suspend fun search(query: String): List<MediaItem> {
        val (podcasts, episodes) = container.finder.search(query)
        val found = podcasts.map { podcastFolder(it).under(R.string.search_podcasts) } +
            episodes.map { it.toMediaItem().under(R.string.search_episodes) }
        lastSearch = query to found
        return found
    }

    suspend fun found(query: String): List<MediaItem> = lastSearch?.takeIf { it.first == query }?.second ?: search(query)

    @OptIn(UnstableApi::class)
    private fun MediaItem.under(title: Int) =
        withExtras { putString(MediaConstants.EXTRAS_KEY_CONTENT_STYLE_GROUP_TITLE, context.getString(title)) }

    private suspend fun resumeItems(): List<MediaItem> {
        val catalog = loading(onError = {}) { container.podcasts.catalog() }
            ?: loading(onError = {}) { container.podcasts.savedCatalog() }
            ?: return emptyList()
        return catalog.inProgress.filter { it.playable }.map { it.toUi(catalog.server).toMediaItem() }
    }

    private suspend fun queueItems(): List<MediaItem> {
        val server = container.connections.current()?.key ?: return emptyList()
        return container.queue.watch(server).first()
            .filter { it.playable }
            .map { it.episode.toMediaItem() }
    }

    private suspend fun phoneItems(): List<MediaItem> {
        val server = container.connections.current()?.key ?: return emptyList()
        return container.downloads.watch(server).first()
            .filter { it.state == Download.DONE }
            .map { it.episode.toMediaItem() }
    }

    private suspend fun podcastFolders(): List<MediaItem> {
        val catalog = loading(onError = {}) { container.podcasts.catalog() }
            ?: loading(onError = {}) { container.podcasts.savedCatalog() }
            ?: return emptyList()
        return catalog.podcasts.map { podcastFolder(it.toUi(catalog.server)) }
    }

    private fun podcastFolder(podcast: PodcastUi) = folderItem(
        id = "$NODE_PODCAST_PREFIX${podcast.id}",
        title = podcast.title,
        subtitle = podcast.details?.author?.takeIf { it.isNotBlank() },
        artworkUri = sharedCover(podcast.cover.smallImage),
        mediaType = MediaMetadata.MEDIA_TYPE_PODCAST,
    )

    private suspend fun podcastEpisodes(podcastId: Long): List<MediaItem> {
        val (server, page) = loading(onError = {}) {
            container.podcasts.episodes(podcastId, state = null, listening = null, offset = 0, limit = 60)
        } ?: loading(onError = {}) {
            container.podcasts.savedEpisodes(podcastId, state = null, listening = null)
        } ?: return emptyList()
        return page.episodes.filter { it.playable }.map { it.toUi(server).toMediaItem() }
    }

    private suspend fun playlistFolders(): List<MediaItem> {
        val playlists = loading(onError = {}) { container.podcasts.playlists() } ?: return emptyList()
        return playlists.map { p ->
            folderItem(
                id = "$NODE_PLAYLIST_PREFIX${p.id}",
                title = p.name,
                mediaType = MediaMetadata.MEDIA_TYPE_PLAYLIST,
            )
        }
    }

    private suspend fun playlistEpisodes(playlistId: Long): List<MediaItem> {
        val (server, detail) = loading(onError = {}) { container.podcasts.playlist(playlistId) }
            ?: return emptyList()
        return detail.episodes.filter { it.playable }.map { it.toUi(server).toMediaItem() }
    }

    private fun folderItem(
        id: String,
        title: String,
        subtitle: String? = null,
        artworkUri: String? = null,
        mediaType: Int = MediaMetadata.MEDIA_TYPE_FOLDER_PODCASTS,
    ): MediaItem = MediaItem.Builder()
        .setMediaId(id)
        .setMediaMetadata(
            MediaMetadata.Builder()
                .setTitle(title)
                .setSubtitle(subtitle)
                .setArtworkUri(artworkUri?.toUri())
                .setMediaType(mediaType)
                .setIsBrowsable(true)
                .setIsPlayable(false)
                .build()
        )
        .build()

    companion object {
        const val ROOT_ID = "nozcast:root"
        const val NODE_RESUME = "nozcast:resume"
        const val NODE_QUEUE = "nozcast:queue"
        const val NODE_PHONE = "nozcast:phone"
        const val NODE_PODCASTS = "nozcast:podcasts"
        const val NODE_PLAYLISTS = "nozcast:playlists"
        const val NODE_PODCAST_PREFIX = "nozcast:podcast:"
        const val NODE_PLAYLIST_PREFIX = "nozcast:playlist:"

        private val TopFolders = setOf(NODE_RESUME, NODE_QUEUE, NODE_PHONE, NODE_PODCASTS, NODE_PLAYLISTS)

        internal fun paginate(items: List<MediaItem>, page: Int, pageSize: Int): List<MediaItem> {
            if (items.isEmpty() || page < 0 || pageSize <= 0) return emptyList()
            val from = page * pageSize
            if (from >= items.size) return emptyList()
            return items.subList(from, minOf(from + pageSize, items.size))
        }
    }
}
