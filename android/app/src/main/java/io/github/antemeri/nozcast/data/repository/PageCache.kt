package io.github.antemeri.nozcast.data.repository

import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import io.github.antemeri.nozcast.data.db.SavedPage
import io.github.antemeri.nozcast.data.db.SavedPageDao

/** Range les réponses du serveur sur le téléphone, et les relit. */
class PageCache(
    private val dao: SavedPageDao,
    private val now: () -> Long = System::currentTimeMillis,
) {
    private val json = Json { ignoreUnknownKeys = true }

    suspend fun <T> save(server: String, name: String, serializer: KSerializer<T>, page: T) {
        dao.put(SavedPage(server, name, json.encodeToString(serializer, page), now()))
        dao.trim(server, KEEP)
    }

    /** Null si la page n'a jamais été vue, ou si une ancienne version de l'appli l'écrivait autrement. */
    suspend fun <T> find(server: String, name: String, serializer: KSerializer<T>): T? {
        val saved = dao.find(server, name) ?: return null
        return try {
            json.decodeFromString(serializer, saved)
        } catch (_: SerializationException) {
            null
        }
    }

    private companion object {
        const val KEEP = 300
    }
}
