package io.github.antemeri.nozcast.ui.screens.home

import androidx.annotation.StringRes
import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.toUi

/** Filtres du fil d'épisodes de l'accueil. */
enum class FeedFilter(@StringRes val label: Int, val apiKey: String) {
    Favorites(R.string.feed_favorites, PodcastRepository.FEED_FAVORITES),
    Downloaded(R.string.feed_downloaded, PodcastRepository.FEED_DOWNLOADED),
    Subscribed(R.string.feed_subscribed, PodcastRepository.FEED_SUBSCRIBED),
}

@Immutable
data class HomeFeedUiState(
    val filter: FeedFilter = FeedFilter.Downloaded,
    val episodes: List<EpisodeUi> = emptyList(),
    val hasMore: Boolean = false,
    val loading: Boolean = true,
    val error: LoadError? = null,
)

class HomeFeedViewModel(
    private val repository: PodcastRepository,
    connections: ConnectionStore,
    network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(HomeFeedUiState())
    val state = _state.asStateFlow()

    private var job: Job? = null
    private var offset = 0
    private var userPickedFilter = false
    private var initializedFromCatalog = false

    init {
        viewModelScope.launch {
            connections.state.collect {
                if (it != ConnectionState.Loading) {
                    offset = 0
                    initializedFromCatalog = false
                    userPickedFilter = false
                    _state.value = HomeFeedUiState()
                    load(first = true)
                }
            }
        }
        viewModelScope.launch { repository.changes.collect { load(first = true, quiet = true) } }
        viewModelScope.launch {
            network.available.collect { if (_state.value.error != null) load(first = _state.value.episodes.isEmpty()) }
        }
    }

    /** Sélectionne « Favoris » par défaut au premier chargement s'il existe au moins un podcast favori. */
    fun syncDefaultFilter(hasFavorites: Boolean) {
        if (initializedFromCatalog || userPickedFilter) return
        initializedFromCatalog = true
        if (hasFavorites && _state.value.filter != FeedFilter.Favorites) {
            _state.update { it.copy(filter = FeedFilter.Favorites, episodes = emptyList(), hasMore = false) }
            load(first = true)
        }
    }

    fun choose(filter: FeedFilter) {
        userPickedFilter = true
        if (filter == _state.value.filter) return
        _state.update { it.copy(filter = filter, episodes = emptyList(), hasMore = false, error = null) }
        load(first = true)
    }

    fun refresh() = load(first = true)

    fun loadMore() {
        val current = _state.value
        if (current.hasMore && !current.loading && current.error == null) load(first = false)
    }

    private fun load(first: Boolean, quiet: Boolean = false) {
        job?.cancel()
        val filter = _state.value.filter
        if (!quiet || _state.value.episodes.isEmpty()) {
            _state.update { it.copy(loading = true, error = null) }
        }
        job = viewModelScope.launch {
            val start = if (first) 0 else offset
            if (first && _state.value.episodes.isEmpty()) {
                loading(onError = {}) { repository.savedFeedEpisodes(filter.apiKey) }?.let { (server, page) ->
                    _state.update { it.copy(episodes = page.episodes.map { ep -> ep.toUi(server) }) }
                }
            }
            val (server, page) = loading(onError = { err ->
                _state.update {
                    if (quiet) it.copy(loading = false) else it.copy(loading = false, error = err)
                }
            }) {
                repository.feedEpisodes(filter.apiKey, start, PAGE_SIZE)
            } ?: return@launch
            offset = start + page.episodes.size
            _state.update { cur ->
                val base = if (first) emptyList() else cur.episodes
                cur.copy(
                    episodes = (base + page.episodes.map { it.toUi(server) }).distinctBy { it.id },
                    hasMore = page.episodes.isNotEmpty() && offset < page.total,
                    loading = false,
                    error = null,
                )
            }
        }
    }

    companion object {
        private const val PAGE_SIZE = 30

        val Factory = viewModelFactory {
            initializer { container().run { HomeFeedViewModel(podcasts, connections, network) } }
        }
    }
}
