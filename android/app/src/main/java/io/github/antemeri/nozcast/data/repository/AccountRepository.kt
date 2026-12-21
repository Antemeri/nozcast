package io.github.antemeri.nozcast.data.repository

import android.content.Context
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNot
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.data.api.Me
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.settings

/**
 * Qui est connecté : un administrateur gère la bibliothèque, un membre écoute seulement.
 * Tant que le serveur n'a pas répondu (ou s'il est plus ancien et ne connaît pas `/me`), on
 * suppose un administrateur : le serveur refuse de toute façon ce qui n'est pas permis.
 */
class AccountRepository(
    context: Context,
    private val server: ServerAccess,
    connections: ConnectionStore,
    scope: CoroutineScope,
    networkBack: Flow<Unit>,
) {
    private val store = context.applicationContext.settings

    private val _me = MutableStateFlow<Me?>(null)
    val me: StateFlow<Me?> = _me.asStateFlow()

    /**
     * Le prénom affiché dans l'accueil. Gardé d'une fois sur l'autre : sans cela, l'accueil
     * resterait sans nom jusqu'à la réponse du serveur, et pour de bon hors connexion.
     */
    val userName: StateFlow<String?> = store.data
        .map { it[NAME]?.takeIf(String::isNotBlank) }
        .stateIn(scope, SharingStarted.Eagerly, null)

    private val _admin = MutableStateFlow(true)

    /** Vrai pour un administrateur, et tant qu'on ne sait pas. */
    val isAdmin: StateFlow<Boolean> = _admin.asStateFlow()

    init {
        scope.launch {
            var seenInitial = false
            var lastConnection: ServerConnection? = null
            @OptIn(ExperimentalCoroutinesApi::class)
            connections.state
                .filterNot { it == ConnectionState.Loading }
                .map { (it as? ConnectionState.Ready)?.connection }
                .distinctUntilChanged()
                .flatMapLatest { conn ->
                    if (conn == null) {
                        _me.value = null
                        _admin.value = true
                        store.edit { it.remove(NAME) }
                        lastConnection = null
                        seenInitial = true
                        flowOf(null)
                    } else {
                        if (seenInitial && conn != lastConnection) {
                            // Nouveau serveur ou nouveau jeton : ne pas garder l'ancien compte ni son rôle.
                            _me.value = null
                            _admin.value = true
                            store.edit { it.remove(NAME) }
                        }
                        lastConnection = conn
                        seenInitial = true
                        // On relit aussi quand le réseau revient : le premier essai a pu échouer.
                        merge(flowOf(conn), networkBack.map { conn })
                    }
                }
                .collect { conn -> if (conn != null) load() }
        }
    }

    private suspend fun load() {
        val me = loading(onError = { /* ancien serveur ou pas de réseau : on garde ce qu'on sait */ }) {
            server.use { _, api -> api.me() }
        } ?: return
        _me.value = me
        _admin.value = me.isAdmin
        store.edit { it[NAME] = me.name }
    }

    private companion object {
        val NAME = stringPreferencesKey("account_name")
    }
}
