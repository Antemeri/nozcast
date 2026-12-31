package io.github.antemeri.nozcast.data.repository

import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.serialization.Serializable
import io.github.antemeri.nozcast.data.BadFeedException
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.BatchEpisodesRequest
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.data.api.DirectoryList
import io.github.antemeri.nozcast.data.api.DirectoryResult
import io.github.antemeri.nozcast.data.api.ChapterList
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.ExploreEpisodesResponse
import io.github.antemeri.nozcast.data.api.ExploreResponse
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.data.api.FolderDetail
import io.github.antemeri.nozcast.data.api.FolderName
import io.github.antemeri.nozcast.data.api.FolderPodcast
import io.github.antemeri.nozcast.data.api.FolderPodcastIds
import io.github.antemeri.nozcast.data.api.GroupList
import io.github.antemeri.nozcast.data.api.ListeningStats
import io.github.antemeri.nozcast.data.api.MarkOlderRequest
import io.github.antemeri.nozcast.data.api.Me
import io.github.antemeri.nozcast.data.api.NewBookmark
import io.github.antemeri.nozcast.data.api.Playlist
import io.github.antemeri.nozcast.data.api.PlaylistDetail
import io.github.antemeri.nozcast.data.api.PlaylistEpisode
import io.github.antemeri.nozcast.data.api.PlaylistName
import io.github.antemeri.nozcast.data.api.PodcastPreferencesPatch
import io.github.antemeri.nozcast.data.api.PodcastSettings
import io.github.antemeri.nozcast.data.api.QueueOrder
import io.github.antemeri.nozcast.data.api.TranscriptList
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.api.EpisodeList
import io.github.antemeri.nozcast.data.api.NewPodcast
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.api.ServerStatus
import io.github.antemeri.nozcast.data.api.playable
import io.github.antemeri.nozcast.settings.ServerConnection
import retrofit2.HttpException

/** Tout ce que montrent l'accueil et la bibliothèque. */
class Catalog(
    val server: ServerConnection,
    val podcasts: List<Podcast>,
    /** Épisodes commencés, le dernier écouté d'abord. */
    val inProgress: List<Episode>,
    /** Derniers épisodes téléchargés et jamais commencés. */
    val latestUnplayed: List<Episode>,
)

class PodcastPage(
    val server: ServerConnection,
    val podcast: Podcast,
    /** Épisode lancé par « Lire la suite », s'il y en a un. */
    val next: Episode?,
)

// Ce qui est gardé sur le téléphone. Le serveur n'y est pas : il sert déjà à ranger les pages.

@Serializable
private class SavedCatalog(
    val podcasts: List<Podcast>,
    val inProgress: List<Episode>,
    val latestUnplayed: List<Episode>,
)

@Serializable
private class SavedPodcast(val podcast: Podcast, val next: Episode?)

/**
 * Accès aux podcasts. Les écrans passent par ici et ignorent d'où viennent les données. Chaque
 * réponse est gardée : les fonctions « saved… » la redonnent sans réseau.
 */
class PodcastRepository(
    private val server: ServerAccess,
    private val client: ServerClient,
    private val cache: PageCache,
) {
    private val _changes = MutableSharedFlow<Unit>(extraBufferCapacity = 1)

    /** Émet quand la liste des podcasts vient de changer, pour que les écrans la relisent. */
    val changes = _changes.asSharedFlow()

    // coroutineScope + async : les requêtes partent en même temps, et une erreur arrête les autres.
    suspend fun catalog(): Catalog = server.use { server, api ->
        coroutineScope {
            val podcasts = async { api.podcasts().podcasts }
            val inProgress = async {
                api.episodes(
                    listening = ApiValues.IN_PROGRESS, order = ApiValues.LISTENED, limit = 15,
                ).episodes.filter { it.playable }
            }
            val latest = async {
                api.episodes(
                    state = ApiValues.DOWNLOADED, listening = ApiValues.UNPLAYED,
                    order = ApiValues.NEWEST, limit = 200,
                ).episodes
            }
            val saved = SavedCatalog(podcasts.await(), inProgress.await(), latest.await())
            cache.save(server.key, CATALOG, SavedCatalog.serializer(), saved)
            saved.on(server)
        }
    }

    suspend fun savedCatalog(): Catalog? = server.current().let { server ->
        cache.find(server.key, CATALOG, SavedCatalog.serializer())?.on(server)
    }

    private fun SavedCatalog.on(server: ServerConnection) =
        Catalog(server, podcasts, inProgress, latestUnplayed)

    suspend fun podcast(id: Long): PodcastPage = server.use { server, api ->
        coroutineScope {
            val podcast = async { api.podcast(id) }
            val next = async {
                suspend fun first(state: String?, listening: String, order: String) = api.episodes(
                    podcastId = id, state = state, listening = listening, order = order, limit = 1,
                ).episodes.firstOrNull { it.playable }
                first(null, ApiValues.IN_PROGRESS, ApiValues.LISTENED)
                    ?: first(ApiValues.DOWNLOADED, ApiValues.UNPLAYED, ApiValues.OLDEST)
            }
            val saved = SavedPodcast(podcast.await(), next.await())
            cache.save(server.key, "podcast/$id", SavedPodcast.serializer(), saved)
            PodcastPage(server, saved.podcast, saved.next)
        }
    }

    suspend fun savedPodcast(id: Long): PodcastPage? = server.current().let { server ->
        cache.find(server.key, "podcast/$id", SavedPodcast.serializer())
            ?.let { PodcastPage(server, it.podcast, it.next) }
    }

    /** Une page d'épisodes, du plus récent au plus ancien. */
    suspend fun episodes(
        podcastId: Long,
        state: String?,
        listening: String?,
        offset: Int,
        limit: Int,
        groupId: Long? = null,
        search: String? = null,
    ): Pair<ServerConnection, EpisodeList> = server.use { server, api ->
        val query = search?.trim()?.takeIf { it.isNotEmpty() }
        val page = api.episodes(
            podcastId = podcastId, groupId = groupId, state = state, listening = listening,
            search = query, order = ApiValues.NEWEST, limit = limit, offset = offset,
        )
        if (offset == 0 && query == null) {
            cache.save(server.key, listName(podcastId, state, listening, groupId), EpisodeList.serializer(), page)
        }
        server to page
    }

    /** Le début de la liste, tel qu'il a été vu la dernière fois avec ce filtre. */
    suspend fun savedEpisodes(
        podcastId: Long,
        state: String?,
        listening: String?,
        groupId: Long? = null,
    ): Pair<ServerConnection, EpisodeList>? = server.current().let { server ->
        cache.find(server.key, listName(podcastId, state, listening, groupId), EpisodeList.serializer())
            ?.let { server to it }
    }

    /** Fil d'épisodes récents non écoutés pour l'écran d'accueil. */
    suspend fun feedEpisodes(
        filter: String,
        offset: Int,
        limit: Int,
    ): Pair<ServerConnection, EpisodeList> = server.use { server, api ->
        val page = when (filter) {
            FEED_FAVORITES -> api.episodes(
                favorite = true, listening = ApiValues.UNPLAYED, order = ApiValues.NEWEST,
                limit = limit, offset = offset,
            )
            FEED_SUBSCRIBED -> api.episodes(
                subscribed = true, listening = ApiValues.UNPLAYED, order = ApiValues.NEWEST,
                limit = limit, offset = offset,
            )
            else -> api.episodes(
                state = ApiValues.DOWNLOADED, listening = ApiValues.UNPLAYED, order = ApiValues.NEWEST,
                limit = limit, offset = offset,
            )
        }
        if (offset == 0) {
            cache.save(server.key, "feed/$filter", EpisodeList.serializer(), page)
        }
        server to page
    }

    suspend fun savedFeedEpisodes(filter: String): Pair<ServerConnection, EpisodeList>? = server.current().let { server ->
        cache.find(server.key, "feed/$filter", EpisodeList.serializer())?.let { server to it }
    }

    /** Historique d'écoute : en cours ou terminés, du plus récemment écouté au plus ancien. */
    suspend fun historyEpisodes(
        played: Boolean,
        offset: Int,
        limit: Int,
    ): Pair<ServerConnection, EpisodeList> = server.use { server, api ->
        val page = api.episodes(
            listening = if (played) ApiValues.PLAYED else ApiValues.IN_PROGRESS,
            order = ApiValues.LISTENED,
            limit = limit,
            offset = offset,
        )
        server to page
    }

    suspend fun setFavorite(podcastId: Long, favorite: Boolean): Podcast = server.use { _, api ->
        (if (favorite) api.favoritePodcast(podcastId) else api.unfavoritePodcast(podcastId))
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun updatePodcastPreferences(podcastId: Long, skipIntro: Int, skipOutro: Int): Podcast = server.use { _, api ->
        api.updatePodcastPreferences(podcastId, PodcastPreferencesPatch(skipIntro, skipOutro))
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun markOlderPlayed(podcastId: Long, episodeId: Long): Int = server.use { _, api ->
        api.markOlderPlayed(podcastId, MarkOlderRequest(episodeId)).marked
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun batchEpisodes(episodeIds: List<Long>, action: String): Int = server.use { _, api ->
        api.batchEpisodes(BatchEpisodesRequest(episodeIds, action)).updated
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun inboxEpisodes(
        dismissed: Boolean,
        sinceDays: Int,
        offset: Int,
        limit: Int,
    ): Pair<ServerConnection, EpisodeList> = server.use { server, api ->
        val page = api.episodes(
            inbox = if (dismissed) null else true,
            dismissed = if (dismissed) true else null,
            sinceDays = if (!dismissed && sinceDays > 0) sinceDays else null,
            order = ApiValues.NEWEST,
            limit = limit,
            offset = offset,
        )
        server to page
    }

    suspend fun setDismissed(episodeId: Long, dismissed: Boolean): Episode = server.use { _, api ->
        (if (dismissed) api.dismissEpisode(episodeId) else api.undismissEpisode(episodeId))
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun dismissAllInbox(sinceDays: Int): Int = server.use { _, api ->
        api.dismissAllInbox(sinceDays = sinceDays.takeIf { it > 0 }).dismissed
            .also { _changes.tryEmit(Unit) }
    }

    suspend fun allBookmarks(query: String? = null): Pair<ServerConnection, List<Bookmark>> = server.use { server, api ->
        server to api.allBookmarks(query?.trim()?.takeIf { it.isNotEmpty() }).bookmarks
    }

    suspend fun bookmarks(episodeId: Long): List<Bookmark> = server.use { _, api ->
        api.episodeBookmarks(episodeId).bookmarks
    }

    suspend fun addBookmark(episodeId: Long, positionSeconds: Double, note: String): Bookmark = server.use { _, api ->
        api.addBookmark(episodeId, NewBookmark(positionSeconds, note.trim()))
    }

    suspend fun deleteBookmark(bookmarkId: Long) = server.use { _, api ->
        api.deleteBookmark(bookmarkId)
    }

    // --- Dossiers personnels ---

    suspend fun folders(): List<Folder> = server.use { _, api -> api.folders().folders }

    suspend fun folder(id: Long): Pair<ServerConnection, FolderDetail> = server.use { server, api ->
        server to api.folder(id)
    }

    suspend fun folderEpisodes(
        folderId: Long,
        offset: Int,
        limit: Int,
    ): Pair<ServerConnection, EpisodeList> = server.use { server, api ->
        server to api.episodes(folderId = folderId, order = ApiValues.NEWEST, limit = limit, offset = offset)
    }

    suspend fun createFolder(name: String): Folder = server.use { _, api ->
        api.createFolder(FolderName(name)).also { _changes.tryEmit(Unit) }
    }

    suspend fun renameFolder(id: Long, name: String): Folder = server.use { _, api ->
        api.renameFolder(id, FolderName(name)).also { _changes.tryEmit(Unit) }
    }

    suspend fun deleteFolder(id: Long) = server.use { _, api ->
        api.deleteFolder(id)
        _changes.tryEmit(Unit)
    }

    suspend fun addPodcastToFolder(folderId: Long, podcastId: Long) = server.use { _, api ->
        api.addPodcastToFolder(folderId, FolderPodcast(podcastId))
        _changes.tryEmit(Unit)
    }

    suspend fun removePodcastFromFolder(folderId: Long, podcastId: Long) = server.use { _, api ->
        api.removePodcastFromFolder(folderId, podcastId)
        _changes.tryEmit(Unit)
    }

    suspend fun replaceFolderPodcasts(folderId: Long, podcastIds: List<Long>) = server.use { _, api ->
        api.replaceFolderPodcasts(folderId, FolderPodcastIds(podcastIds))
        _changes.tryEmit(Unit)
    }

    /** Épisodes dont le titre contient ce texte, du plus récent au plus ancien. Rien n'est gardé. */
    suspend fun search(text: String, limit: Int): Pair<ServerConnection, EpisodeList> =
        server.use { server, api ->
            server to api.episodes(search = text, order = ApiValues.NEWEST, limit = limit)
        }

    /** Cherche de nouveaux podcasts dans l'annuaire choisi, par le serveur. */
    suspend fun directory(text: String, source: String? = null): Pair<ServerConnection, DirectoryList> =
        server.use { server, api -> server to api.directory(text, source?.takeIf { it.isNotBlank() }) }

    suspend fun explore(country: String? = null, category: String? = null): Pair<ServerConnection, ExploreResponse> =
        server.use { server, api ->
            server to api.explore(country?.takeIf { it.isNotBlank() }, category?.takeIf { it.isNotBlank() })
        }

    suspend fun exploreEpisodes(country: String? = null): Pair<ServerConnection, ExploreEpisodesResponse> =
        server.use { server, api -> server to api.exploreEpisodes(country?.takeIf { it.isNotBlank() }) }

    suspend fun preview(feedUrl: String): Podcast = server.use { _, api -> api.previewPodcast(NewPodcast(feedUrl)) }

    suspend fun stats(period: String): ListeningStats = server.use { _, api -> api.stats(period) }

    suspend fun playlists(): List<Playlist> = server.use { _, api -> api.playlists().playlists }

    suspend fun createPlaylist(name: String): Playlist = server.use { _, api -> api.createPlaylist(PlaylistName(name)) }

    suspend fun playlist(id: Long): Pair<ServerConnection, PlaylistDetail> =
        server.use { server, api -> server to api.playlist(id) }

    suspend fun renamePlaylist(id: Long, name: String): Playlist =
        server.use { _, api -> api.renamePlaylist(id, PlaylistName(name)) }

    suspend fun deletePlaylist(id: Long) = server.use { _, api -> api.deletePlaylist(id) }

    suspend fun addToPlaylist(playlistId: Long, episodeId: Long) =
        server.use { _, api -> api.addToPlaylist(playlistId, PlaylistEpisode(episodeId)) }

    suspend fun removeFromPlaylist(playlistId: Long, episodeId: Long) =
        server.use { _, api -> api.removeFromPlaylist(playlistId, episodeId) }

    suspend fun replacePlaylist(playlistId: Long, episodeIds: List<Long>) =
        server.use { _, api -> api.replacePlaylist(playlistId, QueueOrder(episodeIds)) }

    /** S'abonne à ce flux. Un podcast connu mais sans abonnement l'est aussi : le serveur s'en charge. */
    suspend fun follow(feedUrl: String): Podcast = server.use { _, api ->
        val podcast = try {
            api.addPodcast(NewPodcast(feedUrl))
        } catch (e: HttpException) {
            throw if (e.code() == 400) BadFeedException(e) else e
        }
        val active = if (podcast.isSubscribed) podcast else api.subscribePodcast(podcast.id)
        _changes.tryEmit(Unit)
        active
    }

    /** Se désabonner : le flux n'est plus vérifié, mais ce qui est téléchargé reste. */
    suspend fun unsubscribe(id: Long): Podcast = server.use { _, api ->
        api.unsubscribePodcast(id).also { _changes.tryEmit(Unit) }
    }

    suspend fun subscribe(id: Long): Podcast = server.use { _, api ->
        api.subscribePodcast(id).also { _changes.tryEmit(Unit) }
    }

    /** Vérifie le flux tout de suite. */
    suspend fun checkNow(id: Long): Podcast = server.use { _, api ->
        api.refreshPodcast(id).also { _changes.tryEmit(Unit) }
    }

    suspend fun updateSettings(id: Long, settings: PodcastSettings): Podcast = server.use { _, api ->
        api.updateSettings(id, settings).also { _changes.tryEmit(Unit) }
    }

    /** Met en file les épisodes pas encore téléchargés ; rend leur nombre. */
    suspend fun downloadAll(id: Long): Int = server.use { _, api ->
        api.downloadAll(id).queued.also { _changes.tryEmit(Unit) }
    }

    /** Les groupes du podcast, vides s'il n'en a pas. */
    suspend fun groups(id: Long): GroupList = server.use { server, api ->
        api.groups(id).also { cache.save(server.key, "podcast/$id/groups", GroupList.serializer(), it) }
    }

    suspend fun savedGroups(id: Long): GroupList? = server.current().let { server ->
        cache.find(server.key, "podcast/$id/groups", GroupList.serializer())
    }

    suspend fun chapters(episodeId: Long): ChapterList = server.use { _, api -> api.chapters(episodeId) }

    suspend fun transcript(episodeId: Long): TranscriptList = server.use { _, api -> api.transcript(episodeId) }

    /** Un épisode seul, avec sa description. */
    suspend fun episode(id: Long): Pair<ServerConnection, Episode> = server.use { server, api ->
        val episode = api.episode(id)
        cache.save(server.key, "episode/$id", Episode.serializer(), episode)
        server to episode
    }

    suspend fun savedEpisode(id: Long): Pair<ServerConnection, Episode>? = server.current().let { server ->
        cache.find(server.key, "episode/$id", Episode.serializer())?.let { server to it }
    }

    /** État du serveur enregistré (dont l'activation de la suppression automatique). */
    suspend fun status(): ServerStatus = server.use { _, api -> api.status() }

    /** Essaie un serveur sans l'enregistrer. */
    suspend fun test(connection: ServerConnection): ServerStatus = client.api(connection).status()

    /** Identifie le compte lié à [connection], ou null si un vieux serveur ne connaît pas `/me`. */
    suspend fun me(connection: ServerConnection): Me? = try {
        client.api(connection).me()
    } catch (e: HttpException) {
        if (e.code() == 404 || e.code() == 405 || e.code() == 501) null else throw e
    }

    private fun listName(podcastId: Long, state: String?, listening: String?, groupId: Long?) =
        "podcast/$podcastId/episodes/${state.orEmpty()}/${listening.orEmpty()}" +
            (groupId?.let { "/group$it" } ?: "")

    companion object {
        private const val CATALOG = "catalog"
        const val FEED_FAVORITES = "favorites"
        const val FEED_DOWNLOADED = "downloaded"
        const val FEED_SUBSCRIBED = "subscribed"
    }
}
