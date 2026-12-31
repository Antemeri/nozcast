package io.github.antemeri.nozcast.settings

import okio.ByteString.Companion.encodeUtf8

/**
 * Connexion d'avant le multi-comptes quittée avant que ses données aient pu être rattachées. Elles restent
 * rangées sous [serverKey] et ne sont reprises que si le même jeton revient. On garde son empreinte, jamais
 * le jeton lui-même.
 */
data class Leftover(val serverKey: String, val tokenHash: String) {
    constructor(connection: ServerConnection) : this(connection.serverKey, hash(connection.token))

    fun belongsTo(connection: ServerConnection) =
        serverKey == connection.serverKey && tokenHash == hash(connection.token)

    private companion object {
        fun hash(token: String) = token.encodeUtf8().sha256().hex()
    }
}

/** Retient au plus une connexion quittée sans rattachement : un téléphone n'en a jamais eu qu'une. */
interface LeftoverStore {
    suspend fun leftover(): Leftover?
    suspend fun setLeftover(leftover: Leftover?)
}
