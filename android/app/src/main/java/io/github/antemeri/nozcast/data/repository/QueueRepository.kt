package io.github.antemeri.nozcast.data.repository

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import io.github.antemeri.nozcast.data.api.NozcastApi
import io.github.antemeri.nozcast.data.api.QueueOrder
import io.github.antemeri.nozcast.data.api.QueuedEpisode
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.playable
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.db.QueueChange
import io.github.antemeri.nozcast.data.db.QueueDao
import io.github.antemeri.nozcast.data.db.QueueItem
import io.github.antemeri.nozcast.data.loading
import retrofit2.HttpException

/**
 * File d'attente, partagée avec l'interface web. Chaque changement s'applique d'abord sur le
 * téléphone, puis est rejoué sur le serveur. Sans réseau, il attend son tour. On envoie les
 * changements et non la file entière : ceux faits ailleurs entre-temps ne sont pas perdus.
 */
class QueueRepository(
    private val server: ServerAccess,
    private val dao: QueueDao,
    private val onUnsent: () -> Unit,
) {
    private val writing = Mutex()
    private val syncing = Mutex()

    fun watch(server: String): Flow<List<QueueItem>> = dao.watch(server)

    suspend fun add(server: String, episode: EpisodeCard) = change(server, ADD, listOf(episode.episodeId)) { items ->
        items.filter { it.episode.episodeId != episode.episodeId } + QueueItem(server, 0, true, episode)
    }

    suspend fun remove(server: String, episodeId: Long) {
        if (dao.items(server).none { it.episode.episodeId == episodeId }) return
        change(server, REMOVE, listOf(episodeId)) { items -> items.filter { it.episode.episodeId != episodeId } }
    }

    /** Nouvel ordre. Un épisode absent de [episodeIds] reste à la fin. */
    suspend fun reorder(server: String, episodeIds: List<Long>) = change(server, ORDER, episodeIds) { items ->
        items.sortedBy { item -> episodeIds.indexOf(item.episode.episodeId).let { if (it < 0) Int.MAX_VALUE else it } }
    }

    private suspend fun change(
        server: String,
        kind: String,
        episodes: List<Long>,
        edit: (List<QueueItem>) -> List<QueueItem>,
    ) {
        writing.withLock {
            val items = edit(dao.items(server)).mapIndexed { index, item -> item.copy(position = index) }
            val sent = if (kind == ORDER) items.map { it.episode.episodeId } else episodes
            dao.apply(QueueChange(server = server, kind = kind, episodes = sent.joinToString(",")), items)
        }
        if (!trySync()) onUnsent()
    }

    /** Envoie ce qui attend, puis relit la file du serveur. Lève une erreur s'il ne répond pas. */
    suspend fun sync() = syncing.withLock {
        server.use { connection, api ->
            if (!connection.accountKnown) return@use
            dao.changes(connection.key).forEach {
                if (server.current() != connection) return@use
                api.send(it)
                dao.forget(it.id)
            }
            val items = api.queue().episodes.mapIndexed { index, episode ->
                QueueItem(connection.key, index, episode.playable, episode.toCard(connection))
            }
            writing.withLock { dao.replace(connection.key, items) }
        }
    }

    suspend fun trySync(): Boolean = loading(onError = {}) { sync(); true } ?: false

    private suspend fun NozcastApi.send(change: QueueChange) {
        val ids = change.episodes.split(",").mapNotNull { it.toLongOrNull() }
        try {
            when (change.kind) {
                ADD -> enqueue(QueuedEpisode(ids.first(), first = false))
                REMOVE -> dequeue(ids.first())
                ORDER -> {
                    // L'ordre choisi ici, sans effacer ce qui a été ajouté ailleurs ni rajouter ce
                    // qui en a été retiré.
                    val known = queue().episodes.map { it.id }
                    replaceQueue(QueueOrder(ids.filter { it in known } + (known - ids.toSet())))
                }
            }
        } catch (e: HttpException) {
            // Épisode disparu du serveur : insister bloquerait tous les changements suivants.
            if (e.code() != 404) throw e
        }
    }

    private companion object {
        const val ADD = "add"
        const val REMOVE = "remove"
        const val ORDER = "order"
    }
}
