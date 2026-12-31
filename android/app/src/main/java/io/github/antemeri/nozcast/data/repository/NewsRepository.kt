package io.github.antemeri.nozcast.data.repository

import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.settings.AlertSettings
import io.github.antemeri.nozcast.settings.waitsFor
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Ce que l'appli retient d'un passage à l'autre pour reconnaître les nouveaux épisodes d'un serveur. */
@Serializable
data class News(
    val server: String,
    /** Plus grand numéro d'épisode au dernier passage : le serveur les numérote à leur arrivée. */
    val lastId: Long,
    /** Podcasts déjà suivis à ce moment : un podcast tout juste ajouté n'annonce pas ses anciens épisodes. */
    val podcasts: Set<Long>,
    /** Ce que la notification annonce, le plus récent d'abord. */
    val episodes: List<EpisodeCard> = emptyList(),
)

/**
 * Cherche les nouveaux épisodes et tient à jour la notification qui les annonce.
 *
 * @param file garde [News] : dans son propre fichier, il ne réveille aucun écran quand il change.
 * @param isShown la notification est encore affichée.
 * @param show l'affiche ou la complète ; une liste vide la retire.
 */
class NewsRepository(
    private val server: ServerAccess,
    private val file: File,
    private val isShown: () -> Boolean,
    private val show: suspend (List<EpisodeCard>) -> Unit,
) {
    /** Un passage encore en cours n'écrit pas après un oubli. */
    private val turn = Mutex()

    /** Un passage. Le premier retient l'état sans rien annoncer. Si le serveur échoue, rien ne change. */
    suspend fun check(alerts: AlertSettings) = turn.withLock {
        server.use { server, api ->
            if (!server.accountKnown) return@use
            // L'une après l'autre, dans cet ordre : un épisode qui arrive entre deux demandes n'est pas perdu.
            val followed = api.podcasts().podcasts.filter { it.isSubscribed }
            // La boîte de réception seule ne suffit pas : un épisode retiré de la file y reviendrait en nouveauté.
            val recent = api.episodes(subscribed = true, sinceDays = DAYS, order = ApiValues.NEWEST, limit = 50).episodes
            val inbox = api.episodes(inbox = true, sinceDays = DAYS, order = ApiValues.NEWEST, limit = 200).episodes

            // Un changement de compte pendant les requêtes annule l'écriture pour ne pas mélanger les deux.
            if (loading(onError = {}) { this.server.current() }?.key != server.key) return@use

            val before = read()?.takeIf { it.server == server.key }
            val shown = if (before != null && isShown()) before.episodes else emptyList()
            val shownIds = shown.map { it.episodeId }
            val waited = followed.filter { alerts.waitsFor(server.key, it.id, it.isFavorite) }.map { it.id }
            val announced = inbox.filter {
                val isNew = before != null && it.id > before.lastId && it.podcastId in before.podcasts
                it.podcastId in waited && (isNew || it.id in shownIds)
            }.map { it.toCard(server) }
            if (announced != shown) show(announced)

            val lastId = (recent + inbox).maxOfOrNull { it.id } ?: before?.lastId ?: 0
            write(News(server.key, lastId, followed.map { it.id }.toSet(), announced))
        }
    }

    /** Ce qui est retenu pour le serveur choisi, ou null avant son premier passage. */
    suspend fun current(): News? {
        val saved = read()
        return saved?.takeIf { it.server == loading(onError = {}) { server.current() }?.key }
    }

    /** Rattache l'état mémorisé d'une ancienne clé serveur à la clé du compte. */
    suspend fun migrateServer(from: String, to: String) = turn.withLock {
        if (from == to) return@withLock
        val saved = read() ?: return@withLock
        if (saved.server == from) write(saved.copy(server = to))
    }

    /** Repart de zéro : la notification disparaît, et le prochain passage n'annoncera rien. */
    suspend fun forget() = turn.withLock {
        show(emptyList())
        withContext(Dispatchers.IO) { file.delete() }
        Unit
    }

    private suspend fun read(): News? = withContext(Dispatchers.IO) {
        runCatching { Json.decodeFromString<News>(file.readText()) }.getOrNull() // absent, ou coupé en pleine écriture
    }

    private suspend fun write(news: News) = withContext(Dispatchers.IO) { file.writeText(Json.encodeToString(news)) }

    private companion object {
        /** Un épisode plus ancien n'est plus une nouvelle. */
        const val DAYS = 7
    }
}
