package io.github.antemeri.nozcast.data.repository

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.Waveform
import io.github.antemeri.nozcast.data.loading
import retrofit2.HttpException
import java.util.concurrent.ConcurrentHashMap

/**
 * Forme du son des épisodes. Elle ne change pas : demandée une seule fois au serveur, elle reste sur le téléphone et
 * sert aussi sans réseau.
 */
class WaveformRepository(private val server: ServerAccess, private val cache: PageCache) {
    /** Épisodes sans forme connue du serveur : autre format que le MP3, serveur plus ancien. Inutile d'insister. */
    private val missing = ConcurrentHashMap.newKeySet<Pair<String, Long>>()

    /**
     * La forme du son à montrer, cherchée tout de suite, puis à chaque ouverture du lecteur ([openings]) : c'est là
     * qu'une panne de réseau se rattrape. Une ouverture pendant une recherche n'en lance pas une deuxième.
     */
    fun watch(episodeId: Long, downloaded: Boolean, openings: Flow<Unit>): Flow<Waveform?> = flow {
        while (true) {
            emit(find(episodeId, downloaded))
            openings.first()
        }
    }

    /**
     * La forme du son, ou null s'il faut s'en passer. Le serveur la lit dans son propre fichier : s'il n'a pas
     * l'épisode ([downloaded]), il n'est pas dérangé.
     */
    suspend fun find(episodeId: Long, downloaded: Boolean): Waveform? = loading(onError = {}) {
        server.use { server, api ->
            val name = "waveform/$episodeId"
            val episode = server.key to episodeId
            cache.find(server.key, name, Waveform.serializer())?.let { return@use it }
            if (!downloaded || episode in missing) return@use null
            val found = try {
                api.waveform(episodeId)
            } catch (e: HttpException) {
                if (e.code() == 404) null else throw e
            }
            if (found == null || found.levels.isEmpty()) {
                missing += episode
                return@use null
            }
            cache.save(server.key, name, Waveform.serializer(), found)
            found
        }
    }
}
