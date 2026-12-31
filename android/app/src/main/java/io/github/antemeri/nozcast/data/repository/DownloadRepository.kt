package io.github.antemeri.nozcast.data.repository

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import io.github.antemeri.nozcast.data.NotConfiguredException
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.data.db.DownloadDao
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.settings.ServerConnection
import okhttp3.Call
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Request
import okhttp3.Response
import okio.ByteString.Companion.encodeUtf8
import java.io.File
import java.io.FileOutputStream
import java.io.IOException

/**
 * Fichiers audio du téléphone, un dossier par serveur. Un fichier en cours d'arrivée se termine
 * par « .part » : un fichier sans ce suffixe est donc toujours complet.
 */
class AudioFiles(private val root: File) {
    fun complete(server: String, episodeId: Long) = File(folder(server), "$episodeId.audio")
    fun partial(server: String, episodeId: Long) = File(folder(server), "$episodeId.part")

    /** Copie locale d'une adresse audio du serveur, si le téléphone l'a. */
    fun find(address: String): File? {
        val url = address.toHttpUrlOrNull() ?: return null
        val id = AudioPath.matchEntire(url.encodedPath)?.groupValues?.get(1)?.toLongOrNull() ?: return null
        val server = url.newBuilder().encodedPath("/").query(null).build().toString()
        return complete(server, id).takeIf { it.isFile }
    }

    private fun folder(server: String) = File(root, server.substringBefore('#').encodeUtf8().sha256().hex().take(16))

    companion object {
        private val AudioPath = Regex("/api/v1/episodes/(\\d+)/audio")
        fun path(episodeId: Long) = "/api/v1/episodes/$episodeId/audio"
    }
}

/** Épisodes gardés sur le téléphone. Retirer une copie ne touche jamais au serveur. */
class DownloadRepository(
    private val server: ServerAccess,
    private val dao: DownloadDao,
    private val files: AudioFiles,
    private val http: Call.Factory,
    private val onAdded: () -> Unit,
    /** Prend ce qui accompagne l'audio d'un épisode, une fois toutes les copies arrivées. */
    private val onArrived: suspend (episodeId: Long) -> Unit = {},
    private val now: () -> Long = System::currentTimeMillis,
) {
    private val running = Mutex()

    fun watch(server: String): Flow<List<Download>> = dao.watch(server)

    /** Demande une copie, ou réessaie après un échec en gardant ce qui est déjà arrivé. */
    suspend fun add(server: String, episode: EpisodeCard) {
        val known = dao.find(server, episode.episodeId)
        if (known?.state == Download.DONE) return
        dao.put(known?.copy(state = Download.WAITING) ?: Download(server, episode, Download.WAITING, addedAt = now()))
        onAdded()
    }

    /** Vrai s'il reste des copies à télécharger (en attente ou en cours) sur le compte actif et connu. */
    suspend fun hasWaiting(): Boolean = try {
        val current = server.current()
        current.accountKnown && dao.waiting(current.key).isNotEmpty()
    } catch (_: NotConfiguredException) {
        false
    }

    suspend fun remove(server: String, episodeId: Long) {
        dao.delete(server, episodeId)
        val serverKey = server.substringBefore('#')
        if (dao.countForServer(serverKey, "$serverKey#", episodeId) == 0) {
            withContext(Dispatchers.IO) {
                files.complete(server, episodeId).delete()
                files.partial(server, episodeId).delete()
            }
        }
    }

    /** Télécharge tout ce qui attend, un épisode à la fois. Renvoie faux s'il faudra réessayer. */
    suspend fun run(): Boolean = running.withLock {
        val server = server.current()
        if (!server.accountKnown) return true
        val postponed = mutableSetOf<Long>()
        val asked = mutableListOf<Long>()
        while (true) {
            if (this.server.current().key != server.key) break
            // Relu à chaque tour : un épisode a pu être ajouté pendant le précédent.
            val next = dao.waiting(server.key).firstOrNull { it.episode.episodeId !in postponed } ?: break
            asked += next.episode.episodeId
            try {
                withContext(Dispatchers.IO) { fetch(server, next) }
            } catch (_: IOException) {
                postponed += next.episode.episodeId
            }
        }
        asked.filter { dao.find(server.key, it)?.state == Download.DONE }.forEach { onArrived(it) }
        postponed.isEmpty()
    }

    private suspend fun fetch(server: ServerConnection, download: Download) {
        val id = download.episode.episodeId
        val complete = files.complete(server.key, id)
        if (complete.isFile) {
            val size = complete.length()
            dao.update(server.key, id, Download.DONE, size, size, download.etag)
            return
        }
        val part = files.partial(server.key, id)
        val have = if (download.etag != null && part.isFile) part.length() else 0
        val request = Request.Builder().url(checkNotNull(server.url.resolve(AudioFiles.path(id))))
        if (have > 0) {
            // « If-Range » : la suite si le fichier est le même, sinon tout depuis le début.
            request.header("Range", "bytes=$have-").header("If-Range", checkNotNull(download.etag))
        }
        http.newCall(request.build()).execute().use { response ->
            when (response.code) {
                206 -> save(server, download, response, part, have)
                200 -> save(server, download, response, part, have = 0)
                401, 403, 404, 410 -> fail(download, Download.FAILED)
                416 -> {
                    part.delete()
                    throw IOException("Reprise impossible")
                }
                else -> throw IOException("Réponse ${response.code}")
            }
        }
    }

    private suspend fun save(
        server: ServerConnection, download: Download, response: Response, part: File, have: Long,
    ) {
        // Une page de connexion (hôtel, train…) à la place du fichier attendu.
        if (response.body.contentType()?.type == "text") throw IOException("Ce n'est pas de l'audio")
        val id = download.episode.episodeId
        val length = response.body.contentLength()
        val total = if (length >= 0) have + length else 0
        val folder = checkNotNull(part.parentFile)
        if (!folder.isDirectory && !folder.mkdirs()) throw IOException("Dossier impossible à créer")
        if (folder.usableSpace < length + SPACE_TO_KEEP) return fail(download, Download.NO_SPACE)

        val etag = response.header("ETag")
        suspend fun note(state: String, bytes: Long) =
            dao.update(server.key, id, state, bytes, total, etag) > 0

        var bytes = have
        var kept = note(Download.WAITING, bytes)
        FileOutputStream(part, have > 0).use { output ->
            val input = response.body.byteStream()
            val buffer = ByteArray(64 * 1024)
            var noted = System.nanoTime()
            while (kept) {
                currentCoroutineContext().ensureActive() // Android a demandé l'arrêt : on reprendra ici
                val read = input.read(buffer)
                if (read < 0) break
                output.write(buffer, 0, read)
                bytes += read
                if (System.nanoTime() - noted > 500_000_000) {
                    noted = System.nanoTime()
                    kept = note(Download.WAITING, bytes)
                }
            }
            output.fd.sync() // vraiment écrit, même si la batterie lâche juste après
        }
        if (kept && total > 0 && bytes != total) throw IOException("Fichier incomplet")
        val complete = files.complete(server.key, id)
        val serverKey = server.serverKey
        if (!kept || dao.find(server.key, id) == null) {
            if (dao.countForServer(serverKey, "$serverKey#", id) == 0) {
                part.delete() // retiré pendant le téléchargement
            }
        } else {
            if (!part.renameTo(complete)) throw IOException("Fichier impossible à renommer")
            if (!note(Download.DONE, bytes) && dao.countForServer(serverKey, "$serverKey#", id) == 0) {
                complete.delete()
            }
        }
    }

    private suspend fun fail(download: Download, state: String) {
        dao.update(download.server, download.episode.episodeId, state, download.bytes, download.total, download.etag)
    }

    private companion object {
        /** Place laissée libre pour le reste du téléphone. */
        const val SPACE_TO_KEEP = 200L * 1024 * 1024
    }
}
