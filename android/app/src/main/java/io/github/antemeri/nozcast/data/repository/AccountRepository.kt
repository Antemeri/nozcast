package io.github.antemeri.nozcast.data.repository

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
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
import io.github.antemeri.nozcast.data.api.MeSettingsPatch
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
class AccountRepository internal constructor(
    private val store: DataStore<Preferences>,
    private val server: ServerAccess,
    connectionStates: Flow<ConnectionState>,
    scope: CoroutineScope,
    networkBack: Flow<Unit>,
) {
    constructor(
        context: Context,
        server: ServerAccess,
        connections: ConnectionStore,
        scope: CoroutineScope,
        networkBack: Flow<Unit>,
    ) : this(context.applicationContext.settings, server, connections.state, scope, networkBack)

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

    /** Seuil de fin automatique (%) synchronisé avec le compte (0 = désactivé, 95 par défaut). */
    val autoCompletePercent: StateFlow<Int> = store.data
        .map { it[AUTO_COMPLETE] ?: DEFAULT_AUTO_COMPLETE }
        .stateIn(scope, SharingStarted.Eagerly, DEFAULT_AUTO_COMPLETE)

    init {
        scope.launch {
            var seenInitial = false
            var lastConnection: ServerConnection? = null
            @OptIn(ExperimentalCoroutinesApi::class)
            connectionStates
                .filterNot { it == ConnectionState.Loading }
                .map { (it as? ConnectionState.Ready)?.connection }
                .distinctUntilChanged()
                .flatMapLatest { conn ->
                    if (conn == null) {
                        _me.value = null
                        _admin.value = true
                        store.edit { it.remove(NAME); it.remove(AUTO_COMPLETE) }
                        lastConnection = null
                        seenInitial = true
                        flowOf(null)
                    } else {
                        val last = lastConnection
                        val sameCredentials = last != null &&
                            last.url == conn.url &&
                            last.token == conn.token &&
                            (last.account == null || conn.account == null || last.account == conn.account)
                        if (seenInitial && !sameCredentials) {
                            // Nouveau serveur ou autre compte : ne pas garder l'ancien compte ni son rôle.
                            _me.value = null
                            _admin.value = true
                            store.edit { it.remove(NAME); it.remove(AUTO_COMPLETE) }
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
        store.edit {
            it[NAME] = me.name
            it[AUTO_COMPLETE] = me.autoCompletePercent
        }
    }

    /** Met à jour le seuil de fin automatique côté serveur et localement. */
    suspend fun setAutoCompletePercent(percent: Int): Boolean {
        val value = if (percent in AUTO_COMPLETE_CHOICES) percent else DEFAULT_AUTO_COMPLETE
        val updated = loading(onError = {}) {
            server.use { _, api -> api.updateMeSettings(MeSettingsPatch(value)) }
        } ?: return false
        _me.value = updated
        store.edit { it[AUTO_COMPLETE] = updated.autoCompletePercent }
        return true
    }

    companion object {
        private val NAME = stringPreferencesKey("account_name")
        private val AUTO_COMPLETE = intPreferencesKey("account_auto_complete")
        const val DEFAULT_AUTO_COMPLETE = 95
        const val AUTO_COMPLETE_MAX_REMAINING_MS = 120_000L
        val AUTO_COMPLETE_CHOICES = listOf(0, 90, 95, 98)

        /**
         * Même règle que côté serveur (`store.ShouldAutoComplete`) : l'épisode est terminé quand il
         * atteint [percent] % ET qu'il reste au plus 2 minutes.
         */
        fun shouldAutoComplete(positionMs: Long, durationMs: Long, percent: Int): Boolean {
            if (percent <= 0 || durationMs <= 0L || positionMs <= 0L) return false
            if (positionMs >= durationMs) return true
            val remainingMs = durationMs - positionMs
            if (remainingMs > AUTO_COMPLETE_MAX_REMAINING_MS) return false
            return positionMs * 100L >= durationMs * percent.toLong()
        }
    }
}
