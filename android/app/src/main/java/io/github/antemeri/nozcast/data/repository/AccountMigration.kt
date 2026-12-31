package io.github.antemeri.nozcast.data.repository

import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.Leftover
import io.github.antemeri.nozcast.settings.LeftoverStore
import io.github.antemeri.nozcast.settings.ServerConnection
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNot
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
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
    private val leftovers: LeftoverStore,
    private val attemptMs: Long = 5_000,
) {
    private val running = Mutex()

    /**
     * Enregistre avec [save] une connexion choisie dans les réglages, sans perdre les données pas encore
     * rattachées de la précédente. Un autre compte arrive : on tente d'abord de rattacher l'ancien, avec son
     * propre jeton. Si ça échoue, on retient à qui sont ces données, et elles reviennent avec lui.
     */
    suspend fun switchTo(connection: ServerConnection, save: suspend (ServerConnection) -> Unit) {
        val old = currentConnection()
        if (old != null && !old.accountKnown) {
            val same = old.url == connection.url && old.token == connection.token
            // L'écran attend : un ancien serveur qui ne répond pas ne doit pas le bloquer longtemps.
            if (!same) withTimeoutOrNull(attemptMs) { runFor(old) }
            if (currentConnection()?.accountKnown == false) leftovers.setLeftover(Leftover(old))
        }
        // Avant l'enregistrement : la nouvelle connexion trouve ses données déjà en place.
        if (leftovers.leftover()?.belongsTo(connection) == true) running.withLock { reclaim(connection) }
        save(connection)
    }

    /**
     * Rattache [connection] si ce n'est pas fait. Si elle l'est déjà, reprend ses données laissées de côté par
     * un changement de compte. Sans effet quand il n'y a rien à faire : peut être rappelé à volonté.
     */

    suspend fun runFor(connection: ServerConnection) = running.withLock {
        if (connection.accountKnown) {
            reclaim(connection)
            return@withLock
        }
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

    private suspend fun reclaim(connection: ServerConnection) {
        if (connection.key == connection.serverKey) return // vieux serveur, sans compte : rien à déplacer
        try {
            if (leftovers.leftover()?.belongsTo(connection) != true) return
            migrateData(connection.serverKey, connection.key)
            leftovers.setLeftover(null)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Toujours retenu : nouvel essai au retour du réseau ou au prochain démarrage.
        }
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
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // Rien n'est marqué comme fait : nouvel essai au retour du réseau ou au prochain démarrage.
        }
    }

    private suspend fun matches(connection: ServerConnection): Boolean {
        val current = currentConnection() ?: return false
        return !current.accountKnown &&
            current.url == connection.url &&
            current.token == connection.token
    }
}
