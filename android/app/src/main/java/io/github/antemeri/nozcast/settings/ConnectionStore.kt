package io.github.antemeri.nozcast.settings

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.core.handlers.ReplaceFileCorruptionHandler
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.filterNot
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.withContext
import io.github.antemeri.nozcast.BuildConfig

// DataStore : le petit fichier de réglages d'Android, lu et écrit sans bloquer l'écran.
internal val Context.settings: DataStore<Preferences> by preferencesDataStore(
    name = "settings",
    corruptionHandler = ReplaceFileCorruptionHandler { emptyPreferences() },
)

sealed interface ConnectionState {
    /** Les réglages ne sont pas encore lus. */
    data object Loading : ConnectionState

    /** Aucun serveur enregistré. */
    data object Missing : ConnectionState

    data class Ready(val connection: ServerConnection) : ConnectionState
}

/** Garde l'adresse du serveur et le jeton chiffré. */
class ConnectionStore(
    context: Context,
    scope: CoroutineScope,
    private val cipher: TokenCipher = TokenCipher(),
) {
    private val store = context.applicationContext.settings

    val state: StateFlow<ConnectionState> = store.data
        .map { read(it)?.let(ConnectionState::Ready) ?: ConnectionState.Missing }
        .flowOn(Dispatchers.IO)
        .stateIn(scope, SharingStarted.Eagerly, ConnectionState.Loading)

    /** Attend la fin de la lecture des réglages. Null si aucun serveur n'est enregistré. */
    suspend fun current(): ServerConnection? {
        val known = state.filterNot { it == ConnectionState.Loading }.first()
        return (known as? ConnectionState.Ready)?.connection
    }

    /** Suit des données rangées par serveur, et change de source quand le serveur change. */
    @OptIn(ExperimentalCoroutinesApi::class)
    fun <T> perServer(watch: (server: String) -> Flow<T>): Flow<T> = state
        .map { (it as? ConnectionState.Ready)?.connection?.key }
        .distinctUntilChanged()
        .flatMapLatest { if (it == null) emptyFlow() else watch(it) }

    suspend fun save(connection: ServerConnection) {
        withContext(Dispatchers.IO) {
            val token = cipher.encrypt(connection.token)
            store.edit {
                it[URL] = connection.url.toString()
                it[TOKEN] = token
            }
        }
    }

    private fun read(settings: Preferences): ServerConnection? {
        val savedUrl = settings[URL]
        val url = parseServerUrl(savedUrl ?: BuildConfig.DEBUG_SERVER_URL) ?: return null
        val token = if (savedUrl != null) {
            settings[TOKEN]?.let(cipher::decrypt)
        } else {
            BuildConfig.DEBUG_SERVER_TOKEN // vide hors du build debug
        }
        return if (token.isNullOrBlank()) null else ServerConnection(url, token)
    }

    private companion object {
        val URL = stringPreferencesKey("server_url")
        val TOKEN = stringPreferencesKey("server_token")
    }
}
