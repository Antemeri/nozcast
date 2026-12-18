package io.github.antemeri.nozcast.data.api

import io.github.antemeri.nozcast.data.NotConfiguredException
import io.github.antemeri.nozcast.settings.ServerConnection

/** Donne l'API du serveur choisi dans les réglages, même s'il change en cours de route. */
class ServerAccess(
    private val client: ServerClient,
    private val connection: suspend () -> ServerConnection?,
) {
    @Volatile
    private var cached: Pair<ServerConnection, NozcastApi>? = null

    suspend fun current(): ServerConnection = connection() ?: throw NotConfiguredException()

    suspend fun <T> use(block: suspend (ServerConnection, NozcastApi) -> T): T {
        val server = current()
        val api = cached?.takeIf { it.first == server }?.second
            ?: client.api(server).also { cached = server to it }
        return block(server, api)
    }
}
