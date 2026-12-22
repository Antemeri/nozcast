package io.github.antemeri.nozcast.ui.screens.podcast

import androidx.annotation.StringRes
import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import retrofit2.HttpException
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.Group
import io.github.antemeri.nozcast.data.api.PodcastSettings
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.serverError
import io.github.antemeri.nozcast.data.repository.PodcastPage
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.AppSettingsStore
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.settings.of
import io.github.antemeri.nozcast.settings.with
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.model.DownloadChoice
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.toUi

/** Filtres de la liste. C'est le serveur qui trie : l'appli n'a jamais toute la liste en main. */
enum class EpisodeFilter(@StringRes val label: Int, val state: String?, val listening: String?) {
    All(R.string.filter_all_episodes, null, null),
    Downloaded(R.string.filter_downloaded, ApiValues.DOWNLOADED, null),
    Unplayed(R.string.filter_unplayed, null, ApiValues.UNPLAYED),
    InProgress(R.string.filter_in_progress, null, ApiValues.IN_PROGRESS),
}

/** Court message après une action : un texte, ou un texte au pluriel si [count] est donné (d'où l'identifiant sans type imposé). */
data class PodcastNotice(val text: Int, val count: Int? = null)

/** Demande de confirmation renvoyée en HTTP 409 par le serveur lorsqu'une règle `keep_last` supprimerait des fichiers. */
@Immutable
data class PendingDeletion(
    val settings: PodcastSettings,
    val count: Int?,
    val bytes: Long?,
    val serverMessage: String,
)

@Immutable
data class PodcastUiState(
    /** Groupes du podcast (vide s'il n'en a pas). */
    val groups: List<Group> = emptyList(),
    /** Groupe choisi : null pour tous, [ApiValues.NO_GROUP] pour ceux qui n'en ont pas. */
    val group: Long? = null,
    /** Saisons repérées parmi les épisodes chargés, du plus grand numéro au plus petit. */
    val seasons: List<Int> = emptyList(),
    /** Saison choisie : null pour toutes. */
    val season: Int? = null,
    /** Barre de recherche ouverte dans ce podcast. */
    val searching: Boolean = false,
    val query: String = "",
    val podcast: PodcastUi? = null,
    /** Épisode de « Lire la suite ». */
    val next: EpisodeUi? = null,
    /** Vrai si le serveur applique réellement les règles `keep_last` (`NOZCAST_AUTO_DELETE`). */
    val autoDelete: Boolean = false,
    /** Règle en attente d'accord après un HTTP 409 du serveur. */
    val pendingDeletion: PendingDeletion? = null,
    val filter: EpisodeFilter = EpisodeFilter.All,
    val episodes: List<EpisodeUi> = emptyList(),
    val hasMore: Boolean = false,
    val loading: Boolean = true,
    /** Rechargement demandé en tirant la liste vers le bas. */
    val refreshing: Boolean = false,
    /** La liste vient du téléphone : elle est à remplacer, pas à compléter. */
    val stale: Boolean = false,
    val error: LoadError? = null,
)

class PodcastViewModel(
    private val podcastId: Long,
    private val repository: PodcastRepository,
    network: NetworkMonitor,
    private val connections: ConnectionStore,
    private val appSettings: AppSettingsStore,
    private val writeScope: CoroutineScope? = null,
) : ViewModel() {
    private val _state = MutableStateFlow(PodcastUiState())
    val state = _state.asStateFlow()

    private var headerJob: Job? = null
    private var pageJob: Job? = null
    private var searchJob: Job? = null
    private var settingsJob: Job? = null

    /** Réglages touchés et pas encore envoyés : plusieurs appuis rapprochés partent en une seule requête. */
    private var pending = PodcastSettings()

    private val _notices = MutableSharedFlow<PodcastNotice>(extraBufferCapacity = 4)
    val notices = _notices.asSharedFlow()

    /** Notifications de ce podcast, ou null s'il suit les réglages. Ce choix reste sur le téléphone. */
    val alert = combine(appSettings.state, connections.state) { settings, connection ->
        settings?.alerts?.of((connection as? ConnectionState.Ready)?.connection?.key, podcastId)
    }.stateIn(viewModelScope, SharingStarted.Eagerly, null)

    /** Nombre d'épisodes déjà reçus du serveur pour le filtre en cours. */
    private var offset = 0

    init {
        loadHeader()
        loadPage(first = true)
        viewModelScope.launch { network.available.collect { if (_state.value.error != null) retry() } }
    }

    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        loadHeader()
        loadPage(first = true)
    }

    fun setAlert(alert: PodcastAlert?) {
        (writeScope ?: viewModelScope).launch {
            val server = connections.current()?.key ?: return@launch
            appSettings.update { it.copy(alerts = it.alerts.with(server, podcastId, alert)) }
        }
    }

    fun choose(filter: EpisodeFilter) {
        if (filter == _state.value.filter) return
        _state.update { it.copy(filter = filter, episodes = emptyList(), hasMore = false, stale = false) }
        loadPage(first = true)
    }

    fun chooseGroup(group: Long?) {
        if (group == _state.value.group) return
        _state.update { it.copy(group = group, episodes = emptyList(), hasMore = false, stale = false) }
        loadPage(first = true)
    }

    fun chooseSeason(season: Int?) {
        if (season == _state.value.season) return
        _state.update { it.copy(season = season) }
    }

    fun openSearch() {
        _state.update { it.copy(searching = true) }
    }

    fun closeSearch() {
        searchJob?.cancel()
        val hadQuery = _state.value.query.isNotBlank()
        _state.update { it.copy(searching = false, query = "") }
        if (hadQuery) {
            _state.update { it.copy(episodes = emptyList(), hasMore = false, stale = false) }
            loadPage(first = true)
        }
    }

    fun typeSearch(text: String) {
        if (text == _state.value.query) return
        _state.update { it.copy(query = text) }
        searchJob?.cancel()
        searchJob = viewModelScope.launch {
            delay(SEARCH_PAUSE)
            _state.update { it.copy(episodes = emptyList(), hasMore = false, stale = false) }
            loadPage(first = true)
        }
    }

    // --- Réglages du podcast (administrateur) ---

    fun setMode(mode: DownloadChoice) = change(
        PodcastSettings(downloadMode = mode.api),
    ) {
        it.copy(
            downloadMode = mode,
            keepLast = if (mode == DownloadChoice.Auto) it.keepLast else 0,
            deletePlayedOnly = if (mode == DownloadChoice.Auto) it.deletePlayedOnly else false,
        )
    }

    fun setMaxNew(count: Int) {
        val value = count.coerceIn(1, MAX_NEW)
        change(PodcastSettings(maxNewPerCheck = value)) { it.copy(maxNewPerCheck = value) }
    }

    fun setCheckEvery(minutes: Int) =
        change(PodcastSettings(checkEveryMinutes = minutes)) { it.copy(checkEveryMinutes = minutes) }

    fun setKeepLast(count: Int) {
        val value = if (count in KEEP_CHOICES) count else 0
        change(
            PodcastSettings(
                keepLast = value,
                deletePlayedOnly = if (value == 0) false else null,
            )
        ) {
            it.copy(keepLast = value, deletePlayedOnly = if (value == 0) false else it.deletePlayedOnly)
        }
    }

    fun setDeletePlayedOnly(only: Boolean) =
        change(PodcastSettings(deletePlayedOnly = only)) { it.copy(deletePlayedOnly = only) }

    fun confirmDeletion() {
        val pendingConfirm = _state.value.pendingDeletion ?: return
        _state.update { it.copy(pendingDeletion = null) }
        (writeScope ?: viewModelScope).launch {
            sendSettings(pendingConfirm.settings.copy(confirmDeletion = true))
        }
    }

    fun cancelDeletion() {
        _state.update { it.copy(pendingDeletion = null) }
        loadHeader()
    }

    /** Montre le choix tout de suite, puis l'envoie au serveur et relit ce qu'il a retenu. */
    private fun change(settings: PodcastSettings, optimistic: (PodcastUi) -> PodcastUi) {
        _state.update { it.copy(podcast = it.podcast?.let(optimistic)) }
        pending = PodcastSettings(
            downloadMode = settings.downloadMode ?: pending.downloadMode,
            maxNewPerCheck = settings.maxNewPerCheck ?: pending.maxNewPerCheck,
            checkEveryMinutes = settings.checkEveryMinutes ?: pending.checkEveryMinutes,
            keepLast = settings.keepLast ?: pending.keepLast,
            deletePlayedOnly = settings.deletePlayedOnly ?: pending.deletePlayedOnly,
        )
        settingsJob?.cancel()
        settingsJob = (writeScope ?: viewModelScope).launch {
            delay(SETTINGS_PAUSE)
            val toSend = pending
            pending = PodcastSettings()
            sendSettings(toSend)
        }
    }

    private suspend fun sendSettings(toSend: PodcastSettings) {
        try {
            repository.updateSettings(podcastId, toSend)
        } catch (e: HttpException) {
            if (e.code() == 409) {
                val refusal = e.serverError()
                val msg = refusal?.error.orEmpty()
                if (refusal?.wouldDeleteCount != null || msg.contains("confirm_deletion", ignoreCase = true)) {
                    val asked = parsePendingDeletion(toSend, msg, refusal?.wouldDeleteCount, refusal?.wouldDeleteBytes)
                    _state.update { it.copy(pendingDeletion = asked) }
                } else {
                    _notices.tryEmit(PodcastNotice(LoadError.Conflict.title))
                }
            } else {
                loading(onError = { _notices.tryEmit(PodcastNotice(it.title)) }) { throw e }
            }
        } catch (e: Exception) {
            loading(onError = { _notices.tryEmit(PodcastNotice(it.title)) }) { throw e }
        }
        // Au retour, la page se recale sur le serveur : un choix refusé ne reste pas affiché.
        loadHeader()
    }

    /** Vérifie le flux tout de suite, puis relit la liste : de nouveaux épisodes ont pu arriver. */
    fun checkNow() = viewModelScope.launch {
        if (act { repository.checkNow(podcastId) } != null) {
            _notices.tryEmit(PodcastNotice(R.string.notice_checked))
            loadHeader()
            loadPage(first = true)
        }
    }

    fun downloadAll() = viewModelScope.launch {
        val queued = act { repository.downloadAll(podcastId) } ?: return@launch
        _notices.tryEmit(
            if (queued > 0) PodcastNotice(R.plurals.notice_download_queued, queued)
            else PodcastNotice(R.string.notice_download_none)
        )
        loadHeader()
    }

    fun unsubscribe() = viewModelScope.launch {
        if (act { repository.unsubscribe(podcastId) } != null) {
            _notices.tryEmit(PodcastNotice(R.string.notice_unsubscribed))
            loadHeader()
        }
    }

    fun subscribe() = viewModelScope.launch {
        if (act { repository.subscribe(podcastId) } != null) {
            _notices.tryEmit(PodcastNotice(R.string.notice_subscribed))
            loadHeader()
            loadPage(first = true)
        }
    }

    /** Ajoute ou retire ce podcast des favoris personnels (accessible à tous les comptes). */
    fun toggleFavorite() = viewModelScope.launch {
        val current = _state.value.podcast?.isFavorite ?: return@launch
        val next = !current
        _state.update { it.copy(podcast = it.podcast?.copy(isFavorite = next)) }
        val updated = act { repository.setFavorite(podcastId, next) }
        if (updated != null) {
            _notices.tryEmit(
                PodcastNotice(if (updated.isFavorite) R.string.notice_favorite_added else R.string.notice_favorite_removed)
            )
            loadHeader()
        } else {
            _state.update { it.copy(podcast = it.podcast?.copy(isFavorite = current)) }
        }
    }

    /** Enregistre le saut intro/outro personnel pour ce podcast (accessible à tous les comptes). */
    fun setSkipPreferences(skipIntro: Int, skipOutro: Int) = viewModelScope.launch {
        val intro = skipIntro.coerceIn(0, 600)
        val outro = skipOutro.coerceIn(0, 600)
        _state.update { it.copy(podcast = it.podcast?.copy(skipIntroSeconds = intro, skipOutroSeconds = outro)) }
        val updated = act { repository.updatePodcastPreferences(podcastId, intro, outro) }
        if (updated != null) {
            _notices.tryEmit(PodcastNotice(R.string.notice_skip_saved))
            loadHeader()
        } else {
            loadHeader()
        }
    }

    /** Lance une action du serveur ; un échec devient un court message au lieu d'un écran d'erreur. */
    private suspend fun <T> act(block: suspend () -> T): T? =
        loading(onError = { _notices.tryEmit(PodcastNotice(it.title)) }, block)

    /** Appelé quand le bas de la liste approche. */
    fun loadMore() {
        val state = _state.value
        if (state.hasMore && !state.loading && state.error == null) loadPage(first = false)
    }

    /** Après un échec : reprend là où la liste s'est arrêtée. */
    fun retry() {
        loadHeader()
        loadPage(first = _state.value.stale || _state.value.episodes.isEmpty())
    }

    /** Après une écoute : met à jour les compteurs et « Lire la suite », sans toucher à la liste. */
    fun refreshHeader() {
        if (_state.value.podcast != null) loadHeader()
    }

    private fun loadHeader() {
        headerJob?.cancel()
        headerJob = viewModelScope.launch {
            if (_state.value.podcast == null) {
                loading(onError = {}) { repository.savedPodcast(podcastId) }?.let(::showHeader)
            }
            val page = loading(onError = { error -> _state.update { it.copy(error = error) } }) {
                repository.podcast(podcastId)
            } ?: return@launch
            showHeader(page)
            if (page.podcast.groupsEnabled) loadGroups() else _state.update { it.copy(groups = emptyList(), group = null) }
            loading(onError = {}) { repository.status() }?.let { st ->
                _state.update { it.copy(autoDelete = st.autoDelete) }
            }
        }
    }

    private suspend fun loadGroups() {
        if (_state.value.groups.isEmpty()) {
            loading(onError = {}) { repository.savedGroups(podcastId) }?.let { saved ->
                _state.update { it.copy(groups = saved.groups) }
            }
        }
        loading(onError = {}) { repository.groups(podcastId) }?.let { list ->
            _state.update { it.copy(groups = list.groups) }
        }
    }

    private fun showHeader(page: PodcastPage) = _state.update {
        it.copy(podcast = page.podcast.toUi(page.server), next = page.next?.toUi(page.server))
    }

    private fun loadPage(first: Boolean) {
        pageJob?.cancel()
        _state.update { it.copy(loading = true, error = null) }
        pageJob = viewModelScope.launch {
            val start = if (first) 0 else offset
            val filter = _state.value.filter
            val group = _state.value.group
            val query = _state.value.query.trim().takeIf { it.isNotEmpty() }
            if (first && _state.value.episodes.isEmpty() && query == null) showSaved(filter, group)
            val (server, page) = loading(onError = { error ->
                _state.update { it.copy(loading = false, refreshing = false, error = error) }
            }) {
                repository.episodes(podcastId, filter.state, filter.listening, start, PAGE_SIZE, group, query)
            } ?: return@launch
            offset = start + page.episodes.size
            _state.update { state ->
                val known = if (first) emptyList() else state.episodes
                val merged = (known + page.episodes.map { it.toUi(server) }).distinctBy { it.id }
                val seasons = mergeSeasons(state.seasons, merged)
                state.copy(
                    // distinctBy : un épisode publié entre deux pages décale la liste d'un cran.
                    episodes = merged,
                    seasons = seasons,
                    hasMore = page.episodes.isNotEmpty() && offset < page.total,
                    loading = false,
                    refreshing = false,
                    stale = false,
                )
            }
        }
    }

    private suspend fun showSaved(filter: EpisodeFilter, group: Long?) {
        val (server, page) = loading(onError = {}) {
            repository.savedEpisodes(podcastId, filter.state, filter.listening, group)
        } ?: return
        _state.update { state ->
            val eps = page.episodes.map { it.toUi(server) }
            state.copy(episodes = eps, seasons = mergeSeasons(state.seasons, eps), stale = true)
        }
    }

    companion object {
        private const val PAGE_SIZE = 60

        /** Plafond de « nouveaux épisodes par vérification » fixé par le serveur. */
        const val MAX_NEW = 50

        /** Choix de copies conservées par le serveur (`store.KeepChoices`) ; 0 : toutes. */
        val KEEP_CHOICES = listOf(0, 3, 5, 10, 20, 50)

        private const val SETTINGS_PAUSE = 400L
        private const val SEARCH_PAUSE = 300L

        // Un serveur plus ancien ne donne ces nombres que dans sa phrase.
        private val DeletionPattern = Regex("""delete (\d+) audio files? \((\d+) bytes\)""")

        internal fun parsePendingDeletion(
            settings: PodcastSettings, message: String, wouldDeleteCount: Int? = null, wouldDeleteBytes: Long? = null,
        ): PendingDeletion {
            val m = DeletionPattern.find(message)
            val count = wouldDeleteCount ?: m?.groupValues?.getOrNull(1)?.toIntOrNull()
            val bytes = wouldDeleteBytes ?: m?.groupValues?.getOrNull(2)?.toLongOrNull()
            return PendingDeletion(settings, count, bytes, message)
        }

        internal fun mergeSeasons(known: List<Int>, episodes: List<EpisodeUi>): List<Int> {
            val all = buildSet {
                addAll(known)
                episodes.forEach { ep -> ep.season?.takeIf { it > 0 }?.let(::add) }
            }
            return all.sortedDescending()
        }

        /** Fabrique liée à l'identifiant du podcast ouvert. */
        fun factory(id: Long) = viewModelFactory {
            initializer {
                container().run { PodcastViewModel(id, podcasts, network, connections, appSettings, mainScope) }
            }
        }
    }
}
