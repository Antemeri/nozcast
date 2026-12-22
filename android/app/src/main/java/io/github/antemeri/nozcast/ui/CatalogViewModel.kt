package io.github.antemeri.nozcast.ui

import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider.AndroidViewModelFactory.Companion.APPLICATION_KEY
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.CreationExtras
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlin.time.Duration
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeMark
import kotlin.time.TimeSource
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.transform
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.loadingDetailed
import io.github.antemeri.nozcast.data.repository.NewsRepository
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.QueueRepository
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.AppSettingsStore
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.ui.model.CatalogUi
import io.github.antemeri.nozcast.ui.model.toUi

/** Données venues du serveur. Les dernières reçues restent affichées si la suite échoue. */
@Immutable
data class Loadable<T>(
    val data: T? = null,
    val loading: Boolean = true,
    val error: LoadError? = null,
    /** Cause technique de [error], montrée en petit. */
    val errorDetail: String? = null,
    /** Gardées sur le téléphone lors d'un passage précédent, peut-être dépassées. */
    val stale: Boolean = false,
)

/** Retrouve les objets partagés de l'appli depuis la fabrique d'un ViewModel. */
fun CreationExtras.container(): AppContainer = (this[APPLICATION_KEY] as NozcastApplication).container

/** Podcasts et épisodes en cours, partagés par l'accueil et la bibliothèque. */
/** Laisse passer le premier changement tout de suite, puis au plus un par [pause] : le dernier n'est jamais perdu. */
internal fun <T> Flow<T>.atMostEvery(pause: Duration): Flow<T> = conflate().transform {
    emit(it)
    delay(pause)
}

class CatalogViewModel(
    private val repository: PodcastRepository,
    private val queue: QueueRepository,
    private val progress: ProgressRepository,
    connections: ConnectionStore,
    network: NetworkMonitor,
    account: AccountRepository,
    private val appSettingsStore: AppSettingsStore,
    private val news: NewsRepository,
) : ViewModel() {
    /** Vrai pour un administrateur (et tant qu'on ne sait pas) : seul lui change la bibliothèque. */
    val isAdmin = account.isAdmin
    val userName = account.userName
    val appSettings: StateFlow<AppSettings> = appSettingsStore.state
        .map { it ?: AppSettings() }
        .stateIn(viewModelScope, SharingStarted.Eagerly, AppSettings())

    private val _state = MutableStateFlow(Loadable<CatalogUi>())
    val state = _state.asStateFlow()

    private var job: Job? = null
    private var loadedAt: TimeMark? = null

    init {
        // Recharge tout quand le serveur change dans les réglages.
        viewModelScope.launch {
            connections.state.collect {
                if (it != ConnectionState.Loading) {
                    job?.cancel()
                    loadedAt = null
                    _state.value = Loadable()
                    showSaved()
                    refresh(animated = false)
                }
            }
        }
        viewModelScope.launch { repository.changes.atMostEvery(REFRESH_PAUSE).collect { refresh(quiet = true) } }
        viewModelScope.launch {
            network.available.collect { if (_state.value.error != null) refresh(animated = false) }
        }
    }

    /** Les listes de la dernière fois, affichées sans attendre le serveur. */
    private suspend fun showSaved() {
        val saved = loading(onError = {}) { repository.savedCatalog() } ?: return
        _state.value = Loadable(saved.toUi(), loading = false, stale = true)
    }

    /**
     * @param quiet tait aussi les erreurs, quand personne n'a rien demandé.
     * @param animated montre le rond de chargement. Sans données à l'écran, il apparaît toujours.
     */
    fun refresh(quiet: Boolean = false, animated: Boolean = !quiet) {
        // La file et les positions ont pu changer dans l'interface web.
        viewModelScope.launch { queue.trySync() }
        viewModelScope.launch { progress.trySync() }
        job?.cancel()
        job = viewModelScope.launch {
            _state.update { it.copy(loading = animated || it.data == null) }
            val catalog = loadingDetailed(onError = { failure ->
                _state.update {
                    if (quiet) it.copy(loading = false)
                    else it.copy(loading = false, error = failure.error, errorDetail = failure.detail)
                }
            }) { repository.catalog() } ?: return@launch
            loadedAt = TimeSource.Monotonic.markNow()
            _state.value = Loadable(catalog.toUi(), loading = false)
        }
    }

    /** Au retour dans l'appli : inutile de recharger si les données sont fraîches. */
    fun refreshIfOld() {
        val age = loadedAt?.elapsedNow()
        if (age != null && age > 2.minutes || _state.value.error != null) refresh(animated = false)
    }

    /** Ignore ou restaure un épisode (triage boîte de réception, sans effet sur l'historique). */
    fun setDismissed(episodeId: Long, dismissed: Boolean, onResult: (Boolean) -> Unit = {}) {
        viewModelScope.launch {
            val ok = loading(onError = {}) { repository.setDismissed(episodeId, dismissed) } != null
            if (ok) queue.trySync()
            onResult(ok)
        }
    }

    /** Marque tous les épisodes plus anciens d'un podcast comme écoutés. */
    fun markOlderPlayed(podcastId: Long, episodeId: Long, onResult: (Int?) -> Unit = {}) {
        viewModelScope.launch {
            val count = loading(onError = {}) { repository.markOlderPlayed(podcastId, episodeId) }
            if (count != null) {
                progress.trySync()
                queue.trySync()
            }
            onResult(count)
        }
    }

    /** L'épisode qu'annonce la notification s'il est seul, sinon null. */
    suspend fun announcedAlone(): Long? = news.current()?.episodes?.singleOrNull()?.episodeId

    fun updateAppSettings(change: (AppSettings) -> AppSettings) {
        viewModelScope.launch { appSettingsStore.update(change) }
    }

    /** Crée une playlist et retourne son identifiant pour l'utiliser comme cible de triage. */
    fun createPlaylistForTriage(name: String, onCreated: (Long) -> Unit) {
        viewModelScope.launch {
            val created = loading(onError = {}) { repository.createPlaylist(name) } ?: return@launch
            appSettingsStore.update { it.copy(triageTargetPlaylistId = created.id) }
            onCreated(created.id)
        }
    }

    companion object {
        /** Une relecture du catalogue coûte plusieurs requêtes : trier vingt épisodes n'en fait pas vingt. */
        private val REFRESH_PAUSE = 3.seconds

        val Factory = viewModelFactory {
            initializer { container().run { CatalogViewModel(podcasts, queue, progress, connections, network, account, appSettings, news) } }
        }
    }
}
