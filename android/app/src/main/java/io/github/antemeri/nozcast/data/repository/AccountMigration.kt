package io.github.antemeri.nozcast.data.repository

import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ServerConnection
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNot
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.HttpUrl
import retrofit2.HttpException

/**
 * Relance la synchro et les téléchargements en attente dès qu'un compte devient actif et connu :
 * au démarrage de l'appli, après rattachement d'une ancienne connexion, après un changement de
 * compte ou un retour sur un précédent, ou après remplacement du jeton.
 */
class AccountSyncCoordinator(
    private val hasWaitingDownloads: suspend () -> Boolean,
    private val scheduleDownloads: () -> Unit,
    private val scheduleSync: () -> Unit,
) {
    suspend fun observe(states: Flow<ConnectionState>) {
        states
            .filterNot { it == ConnectionState.Loading }
            .map { (it as? ConnectionState.Ready)?.connection?.takeIf { conn -> conn.accountKnown } }
            .distinctUntilChanged()
            .collect { conn ->
                if (conn != null) {
                    scheduleSync()
                    if (hasWaitingDownloads()) scheduleDownloads()
                }
            }
    }
}

/**
 * Rattache une connexion antérieure au multi-comptes (dont [ServerConnection.accountKnown] est faux)
 * au compte correspondant à son jeton, puis déplace ses données locales de `serverKey` vers
 * `serverKey#compte`.
 *
 * Tant que le rattachement n'est pas terminé, aucune synchro ne part ni n'arrive ; si l'utilisateur
 * change de compte entre-temps, les anciennes données ne sont jamais attribuées au nouveau compte.
 */
class AccountMigration(
    private val client: ServerClient,
    private val currentConnection: suspend () -> ServerConnection?,
    private val legacyAccountName: suspend () -> String?,
    private val migrateData: suspend (from: String, to: String) -> Unit,
    private val claimAccount: suspend (expectedUrl: HttpUrl, expectedToken: String, account: String) -> Boolean,
) {
    private val running = Mutex()

    suspend fun runFor(connection: ServerConnection) = running.withLock {
        if (connection.accountKnown) return@withLock
        if (!matches(connection)) return@withLock

        val knownName = legacyAccountName()?.trim()?.takeIf { it.isNotEmpty() }
        if (knownName != null) {
            applyIfUnchanged(connection, knownName)
            return@withLock
        }

        var oldServer = false
        val me = loading(onError = {}) {
            try {
                client.api(connection).me()
            } catch (e: HttpException) {
                if (e.code() == 404 || e.code() == 405 || e.code() == 501) {
                    oldServer = true
                    null
                } else {
                    throw e
                }
            }
        }
        if (oldServer) {
            if (matches(connection)) {
                claimAccount(connection.url, connection.token, "")
            }
            return@withLock
        }
        val name = me?.name?.trim() ?: return@withLock
        applyIfUnchanged(connection, name)
    }

    private suspend fun applyIfUnchanged(connection: ServerConnection, account: String) {
        if (!matches(connection)) return
        
        try {
            if (account.isNotEmpty()) {
                val from = connection.serverKey
                val to = "${connection.serverKey}#$account"
                migrateData(from, to)
            }
            claimAccount(connection.url, connection.token, account)
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (_: Exception) {
            // Log silently and retry later (idempotent step)
        }
    }

    private suspend fun matches(connection: ServerConnection): Boolean {
        val current = currentConnection() ?: return false
        return !current.accountKnown &&
            current.url == connection.url &&
            current.token == connection.token
    }
}
