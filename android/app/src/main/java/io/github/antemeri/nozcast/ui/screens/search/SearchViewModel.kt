package io.github.antemeri.nozcast.ui.screens.search

import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import java.text.Normalizer
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.api.Podcast
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.DirectoryUi
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.toUi

@Immutable
data class SearchUiState(
    val query: String = "",
    val episodes: List<EpisodeUi> = emptyList(),
    /** Nombre d'épisodes trouvés par le serveur, y compris ceux qui ne sont pas affichés. */
    val total: Int = 0,
    val loading: Boolean = false,
    val error: LoadError? = null,
    /** Podcasts de l'annuaire, suivis ou non. */
    val directory: List<DirectoryUi> = emptyList(),
    /** Annuaire choisi (`apple`, `fyyd`, `podcastindex`) et liste des annuaires disponibles sur le serveur. */
    val directorySource: String = "apple",
    val directorySources: List<String> = emptyList(),
    val directoryLoading: Boolean = false,
    val directoryFailed: Boolean = false,
    /** Flux dont l'ajout est en cours. */
    val adding: Set<String> = emptySet(),
    /** Flux ajoutés à partir d'une adresse collée, avec l'identifiant du podcast créé. */
    val added: Map<String, Long> = emptyMap(),
    /** Dernier échec d'ajout d'une adresse collée : l'adresse, et pourquoi. Montré sous la carte, au-dessus du clavier. */
    val feedError: Pair<String, LoadError>? = null,
    /** Seul un administrateur ajoute des podcasts et cherche dans l'annuaire ; un membre n'écoute que la bibliothèque. */
    val canAdd: Boolean = true,
) {
    /** Adresse de flux collée à la place d'un mot à chercher, ou null. */
    val feedAddress get() = query.asFeedAddress()

    /** Une seule lettre ramènerait presque tout. Une adresse n'est pas une recherche. */
    val active get() = query.trim().length >= MIN_QUERY && feedAddress == null
}

private val FeedAddress = Regex("^https?://[^\\s/?#]+\\S*$", RegexOption.IGNORE_CASE)

/** « https://example.org/feed.xml » est une adresse de flux ; « le monde » n'en est pas une. */
fun String.asFeedAddress(): String? = trim().takeIf { FeedAddress.matches(it) }

private const val MIN_QUERY = 2

/** Limite de l'annuaire du serveur. */
private const val MAX_QUERY = 100

class SearchViewModel(
    private val repository: PodcastRepository,
    network: NetworkMonitor,
    private val appScope: CoroutineScope,
    isAdmin: Flow<Boolean>,
) : ViewModel() {
    private val _state = MutableStateFlow(SearchUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)

    /** Textes courts à montrer en bas de l'écran. */
    val messages = _messages.asSharedFlow()

    private var job: Job? = null
    private var directoryJob: Job? = null

    init {
        viewModelScope.launch { isAdmin.collect { admin -> _state.update { it.copy(canAdd = admin) } } }
        viewModelScope.launch { network.available.collect { if (_state.value.run { error != null || directoryFailed }) retry() } }
    }

    fun type(query: String) {
        val same = query.trim() == _state.value.query.trim()
        _state.update { it.copy(query = query) }
        // Une espace ajoutée à la fin ne change pas la recherche.
        if (same) return
        load(TypingPause)
        // Apple limite le nombre de recherches : on attend que la frappe soit vraiment finie.
        loadDirectory(DirectoryPause)
    }

    fun retry() {
        load(Duration.ZERO)
        loadDirectory(Duration.ZERO)
    }

    fun chooseDirectorySource(source: String) {
        if (source == _state.value.directorySource) return
        _state.update { it.copy(directorySource = source, directory = emptyList()) }
        loadDirectory(Duration.ZERO)
    }

    /** S'abonne, ou reprend un podcast en pause. Continue même si l'on quitte la page. */
    fun follow(podcast: DirectoryUi) = subscribe(podcast.feedUrl) { added ->
        copy(
            directory = directory.map {
                if (it.feedUrl == podcast.feedUrl) it.copy(podcastId = added.id, paused = !added.isSubscribed) else it
            },
        )
    }

    /** S'abonne à une adresse de flux collée dans la recherche. */
    fun addAddress(feed: String) = subscribe(
        feed,
        onError = { error -> _state.update { it.copy(feedError = feed to error) } },
    ) { added -> copy(added = this.added + (feed to added.id)) }

    /** Demande l'abonnement au serveur, qui lit le flux tout de suite, puis range le résultat dans l'état. */
    private fun subscribe(
        feed: String,
        onError: (LoadError) -> Unit = { _messages.tryEmit(it.title) },
        merge: SearchUiState.(Podcast) -> SearchUiState,
    ) {
        if (feed in _state.value.adding) return
        _state.update { it.copy(adding = it.adding + feed, feedError = null) }
        appScope.launch {
            val added = loading(onError = onError) { repository.follow(feed) }
            _state.update { state ->
                val done = state.copy(adding = state.adding - feed)
                if (added == null) done else done.merge(added)
            }
            if (added != null) _messages.tryEmit(R.string.search_added)
        }
    }

    /** Chaque lettre annule la recherche précédente : le serveur ne reçoit que la dernière. */
    private fun load(pause: Duration) {
        job?.cancel()
        if (!_state.value.active) {
            _state.update {
                SearchUiState(
                    query = it.query, adding = it.adding, added = it.added, canAdd = it.canAdd,
                    directorySource = it.directorySource, directorySources = it.directorySources,
                )
            }
            return
        }
        _state.update { it.copy(loading = true, error = null) }
        job = viewModelScope.launch {
            delay(pause)
            val text = _state.value.query.trim()
            val (server, page) = loading(onError = { error ->
                // Les résultats d'une autre recherche induiraient en erreur.
                _state.update { it.copy(episodes = emptyList(), total = 0, loading = false, error = error) }
            }) { repository.search(text, PAGE_SIZE) } ?: return@launch
            _state.update { state ->
                state.copy(episodes = page.episodes.map { it.toUi(server) }, total = page.total, loading = false)
            }
        }
    }

    private fun loadDirectory(pause: Duration) {
        directoryJob?.cancel()
        if (!_state.value.active || !_state.value.canAdd) return
        _state.update { it.copy(directoryLoading = true, directoryFailed = false) }
        directoryJob = viewModelScope.launch {
            delay(pause)
            val text = _state.value.query.trim().take(MAX_QUERY)
            val source = _state.value.directorySource
            val (server, list) = loading(onError = {
                _state.update { it.copy(directory = emptyList(), directoryLoading = false, directoryFailed = true) }
            }) { repository.directory(text, source) } ?: return@launch
            _state.update { state ->
                state.copy(
                    directory = list.results.map { it.toUi(server) }.distinctBy { it.feedUrl },
                    directorySources = list.sources.ifEmpty { state.directorySources },
                    directoryLoading = false,
                )
            }
        }
    }

    companion object {
        private const val PAGE_SIZE = 50
        private val TypingPause = 350.milliseconds
        private val DirectoryPause = 800.milliseconds

        val Factory = viewModelFactory {
            initializer { container().run { SearchViewModel(podcasts, network, mainScope, account.isAdmin) } }
        }
    }
}

/** Podcasts dont le titre contient ce texte. La liste est déjà sur le téléphone : pas de requête. */
fun List<PodcastUi>.matching(query: String): List<PodcastUi> {
    val text = query.trim().plain()
    return filter { text in it.title.plain() }
}

private val Accents = Regex("\\p{Mn}+")

/** Sans majuscules ni accents, comme la recherche du serveur. NFD sépare chaque lettre de son accent. */
private fun String.plain() =
    Normalizer.normalize(this, Normalizer.Form.NFD).replace(Accents, "").lowercase().replace('’', '\'')
