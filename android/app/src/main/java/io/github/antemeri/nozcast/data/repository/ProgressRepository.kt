package io.github.antemeri.nozcast.data.repository

import kotlin.math.roundToLong
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.Episode
import io.github.antemeri.nozcast.data.api.Progress
import io.github.antemeri.nozcast.data.api.ProgressList
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.db.ProgressDao
import io.github.antemeri.nozcast.data.db.ProgressRevision
import io.github.antemeri.nozcast.data.loading

/**
 * Positions d'écoute. Chacune est d'abord écrite sur le téléphone, puis envoyée au serveur :
 * sans réseau, elle attend simplement son tour.
 */
class ProgressRepository(
    private val server: ServerAccess,
    private val dao: ProgressDao,
    private val now: () -> Long = System::currentTimeMillis,
) {
    // Un Mutex laisse passer une coroutine à la fois, dans l'ordre d'arrivée.
    private val writing = Mutex()
    private val sending = Mutex()

    private val _received = MutableSharedFlow<LocalProgress>(extraBufferCapacity = 16)

    /** Positions écoutées ailleurs, plus récentes que celle du téléphone. Le lecteur les suit. */
    val received: SharedFlow<LocalProgress> = _received.asSharedFlow()

    fun watch(server: String): Flow<List<LocalProgress>> = dao.watch(server, limit = 300)

    suspend fun find(server: String, episodeId: Long): LocalProgress? = dao.find(server, episodeId)

    suspend fun save(server: String, episodeId: Long, positionMs: Long, durationMs: Long, played: Boolean, marked: Boolean = false) =
        writing.withLock {
            val known = dao.find(server, episodeId)
            dao.put(
                LocalProgress(
                    server = server,
                    episodeId = episodeId,
                    positionMs = positionMs.coerceAtLeast(0),
                    durationMs = durationMs.coerceAtLeast(0),
                    played = played,
                    // Toujours après la position connue, même si l'horloge du téléphone retarde.
                    updatedAt = maxOf(now(), (known?.updatedAt ?: 0) + 1),
                    pending = true,
                    marked = marked,
                )
            )
        }

    /** Envoie tout ce qui attend. Lève une erreur réseau si le serveur ne répond pas. */
    suspend fun push() = sending.withLock {
        server.use { connection, api ->
            if (!connection.accountKnown) return@use
            do {
                if (server.current() != connection) break
                val rows = dao.pending(connection.key, BATCH)
                if (rows.isEmpty()) break
                val kept = api.sendProgress(ProgressList(rows.map { it.toApi() }))
                    .progress.associateBy { it.episodeId }
                rows.forEach { confirm(it, kept[it.episodeId]) }
            } while (rows.size == BATCH)
        }
    }

    /** Vrai si tout est arrivé sur le serveur. */
    suspend fun tryPush(): Boolean = loading(onError = {}) { push(); true } ?: false

    /** Envoie, puis reprend ce qui a été écouté ailleurs, dans l'interface web par exemple. */
    suspend fun sync() {
        push()
        server.use { connection, api ->
            if (!connection.accountKnown) return@use
            val changes = api.progressSince(dao.revision(connection.key) ?: 0)
            writing.withLock {
                changes.progress.forEach { receive(connection.key, it) }
                dao.put(ProgressRevision(connection.key, changes.revision))
            }
        }
    }

    suspend fun trySync(): Boolean = loading(onError = {}) { sync(); true } ?: false

    /** Ne remplace jamais une position du téléphone plus récente, envoyée ou non. */
    private suspend fun receive(server: String, remote: Progress) {
        val at = epochMs(remote.updatedAt) ?: return
        val known = dao.find(server, remote.episodeId)
        if (known != null && known.updatedAt / 1000 >= at / 1000) return
        val adopted = LocalProgress(
            server, remote.episodeId, remote.positionSeconds.toMs(), remote.durationSeconds.toMs(),
            remote.played, updatedAt = at, pending = false,
        )
        dao.put(adopted)
        _received.tryEmit(adopted)
    }

    /**
     * Position de départ d'un épisode : la plus récente entre celle du téléphone et celle du
     * serveur. Si ce dernier tarde, on démarre sans lui.
     */
    suspend fun startPosition(server: String, episodeId: Long, fallbackMs: Long): Long {
        val local = dao.find(server, episodeId)
        val remote = withTimeoutOrNull(SERVER_PATIENCE) {
            loading(onError = {}) {
                this@ProgressRepository.server.use { connection, api ->
                    if (connection.accountKnown && connection.key == server) api.episode(episodeId) else null
                }
            }
        }
        // Gardée sur le téléphone : la suite de la file la relira sans le serveur.
        val listenedAt = remote?.listenedAt
        if (listenedAt != null) writing.withLock {
            receive(
                server,
                Progress(
                    episodeId, remote.positionSeconds, remote.durationSeconds,
                    played = remote.listening == ApiValues.PLAYED, updatedAt = listenedAt,
                ),
            )
        }
        return startPosition(local, remote, fallbackMs)
    }

    private suspend fun confirm(sent: LocalProgress, kept: Progress?) = writing.withLock {
        // L'écoute a continué pendant l'envoi : la nouvelle position partira la prochaine fois.
        if (dao.find(sent.server, sent.episodeId)?.updatedAt != sent.updatedAt) return@withLock
        // Un épisode inconnu du serveur est absent de sa réponse : inutile de le renvoyer sans fin.
        if (kept == null) dao.put(sent.copy(pending = false))
        else {
            val row = sent.copy(
                positionMs = kept.positionSeconds.toMs(),
                played = kept.played,
                updatedAt = epochMs(kept.updatedAt) ?: sent.updatedAt,
                pending = false,
            )
            dao.put(row)
            if (row.updatedAt / 1000 > sent.updatedAt / 1000) _received.tryEmit(row)
        }
    }

    private companion object {
        const val BATCH = 100
        val SERVER_PATIENCE = 2.5.seconds
    }
}

/** Compare à la seconde près : c'est la précision des dates du serveur. */
internal fun startPosition(local: LocalProgress?, remote: Episode?, fallbackMs: Long): Long {
    val remoteAt = remote?.listenedAt?.let(::epochMs)
    val localWins = local != null && (remote == null || local.updatedAt / 1000 >= (remoteAt ?: 0) / 1000)
    val (position, duration, played) = when {
        localWins -> Triple(local.positionMs, local.durationMs, local.played)
        remote != null -> Triple(
            remote.positionSeconds.toMs(), remote.durationSeconds.toMs(),
            remote.listening == ApiValues.PLAYED,
        )
        else -> return fallbackMs.coerceAtLeast(0)
    }
    // Un épisode terminé repart du début.
    val finished = played || (duration > 0 && position >= duration - 1000)
    return if (finished) 0 else position.coerceAtLeast(0)
}

/** Date du serveur en millisecondes depuis 1970. */
fun epochMs(date: String): Long? = Instant.parseOrNull(date)?.toEpochMilliseconds()

private fun Double.toMs() = (this * 1000).roundToLong()

private fun LocalProgress.toApi() = Progress(
    episodeId = episodeId,
    positionSeconds = positionMs / 1000.0,
    durationSeconds = durationMs / 1000.0,
    played = played,
    updatedAt = Instant.fromEpochMilliseconds(updatedAt).toString(),
    marked = marked,
)
