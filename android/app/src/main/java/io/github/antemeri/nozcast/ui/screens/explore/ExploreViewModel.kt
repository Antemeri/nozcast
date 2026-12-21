package io.github.antemeri.nozcast.ui.screens.explore

import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.api.ExploreCategory
import io.github.antemeri.nozcast.data.api.ExploreEpisode
import io.github.antemeri.nozcast.data.api.ExplorePodcast
import io.github.antemeri.nozcast.data.api.isSubscribed
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.data.repository.images
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.coverTag
import androidx.compose.ui.graphics.Color

@Immutable
data class ExplorePodcastUi(
    val rank: Int,
    val title: String,
    val author: String?,
    val genre: String?,
    val feedUrl: String,
    val cover: CoverStyle,
    val podcastId: Long?,
    val subscribed: Boolean,
)

@Immutable
data class ExploreEpisodeUi(
    val rank: Int,
    val title: String,
    val show: String,
    val feedUrl: String,
    val cover: CoverStyle,
    val podcastId: Long?,
    val subscribed: Boolean,
)

@Immutable
data class ExploreUiState(
    val country: String = "",
    val countries: List<String> = emptyList(),
    val category: String = "",
    val categories: List<ExploreCategory> = emptyList(),
    val podcasts: List<ExplorePodcastUi> = emptyList(),
    val episodes: List<ExploreEpisodeUi> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
    /** Flux en cours d'aperçu ou d'abonnement. */
    val busy: Set<String> = emptySet(),
)

class ExploreViewModel(
    private val repository: PodcastRepository,
    private val appScope: CoroutineScope,
) : ViewModel() {
    private val _state = MutableStateFlow(ExploreUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var loadJob: Job? = null
    private var episodesJob: Job? = null

    init {
        load(refreshing = false)
    }

    fun refresh() = load(refreshing = true)

    fun chooseCountry(country: String) {
        if (country == _state.value.country) return
        _state.update { it.copy(country = country, podcasts = emptyList(), episodes = emptyList()) }
        load(refreshing = false)
    }

    fun chooseCategory(category: String) {
        if (category == _state.value.category) return
        _state.update { it.copy(category = category, podcasts = emptyList(), episodes = emptyList()) }
        load(refreshing = false)
    }

    /** Ouvre le podcast sans s'y abonner (POST /api/v1/explore/preview). */
    fun preview(feedUrl: String, onOpen: (Long) -> Unit) {
        if (feedUrl in _state.value.busy) return
        _state.update { it.copy(busy = it.busy + feedUrl) }
        viewModelScope.launch {
            val podcast = loading(onError = { _messages.tryEmit(it.title) }) { repository.preview(feedUrl) }
            _state.update { state ->
                val cleared = state.copy(busy = state.busy - feedUrl)
                if (podcast == null) cleared else cleared.markKnown(feedUrl, podcast.id, podcast.isSubscribed)
            }
            if (podcast != null) onOpen(podcast.id)
        }
    }

    fun follow(feedUrl: String) {
        if (feedUrl in _state.value.busy) return
        _state.update { it.copy(busy = it.busy + feedUrl) }
        appScope.launch {
            val added = loading(onError = { _messages.tryEmit(it.title) }) { repository.follow(feedUrl) }
            _state.update { state ->
                val cleared = state.copy(busy = state.busy - feedUrl)
                if (added == null) cleared else cleared.markKnown(feedUrl, added.id, added.isSubscribed)
            }
            if (added != null) _messages.tryEmit(R.string.search_added)
        }
    }

    private fun load(refreshing: Boolean) {
        loadJob?.cancel()
        episodesJob?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        loadJob = viewModelScope.launch {
            val wantedCountry = _state.value.country.takeIf { it.isNotBlank() }
            val wantedCategory = _state.value.category.takeIf { it.isNotBlank() }
            val (server, response) = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) { repository.explore(wantedCountry, wantedCategory) } ?: return@launch
            _state.update {
                it.copy(
                    country = response.country,
                    countries = response.countries,
                    category = response.category,
                    categories = response.categories,
                    podcasts = response.podcasts.map { p -> p.toUi(server) },
                    loading = false,
                    refreshing = false,
                )
            }
            if (response.category.isEmpty()) {
                loadTopEpisodes(response.country)
            }
        }
    }

    private fun loadTopEpisodes(country: String) {
        episodesJob?.cancel()
        episodesJob = viewModelScope.launch {
            val (server, response) = loading(onError = {}) { repository.exploreEpisodes(country) } ?: return@launch
            _state.update { it.copy(episodes = response.episodes.map { e -> e.toUi(server) }) }
        }
    }

    private fun ExploreUiState.markKnown(feedUrl: String, id: Long, subscribed: Boolean) = copy(
        podcasts = podcasts.map { if (it.feedUrl == feedUrl) it.copy(podcastId = id, subscribed = subscribed) else it },
        episodes = episodes.map { if (it.feedUrl == feedUrl) it.copy(podcastId = id, subscribed = subscribed) else it },
    )

    companion object {
        val Factory = viewModelFactory {
            initializer { container().run { ExploreViewModel(podcasts, mainScope) } }
        }
    }
}

private val ExploreColors = listOf(
    Color(0xFF8A4630) to Color(0xFFF6C2A3),
    Color(0xFF4A5530) to Color(0xFFD7E2A8),
    Color(0xFF2F463A) to Color(0xFFB1DBC0),
    Color(0xFF5A3540) to Color(0xFFEDBFC6),
    Color(0xFF6E5220) to Color(0xFFF2CF85),
    Color(0xFF2F4148) to Color(0xFFAFCFD8),
)

private fun exploreCover(feedUrl: String, title: String, imageUrl: String?, server: ServerConnection): CoverStyle {
    val (small, large) = imageUrl?.let(server::images) ?: (null to null)
    val (bg, fg) = ExploreColors[feedUrl.hashCode().mod(ExploreColors.size)]
    return CoverStyle(coverTag(title), bg, fg, small, large)
}

private fun ExplorePodcast.toUi(server: ServerConnection) = ExplorePodcastUi(
    rank = rank,
    title = title,
    author = author?.takeIf { it.isNotBlank() },
    genre = genres.firstOrNull()?.takeIf { it.isNotBlank() },
    feedUrl = feedUrl,
    cover = exploreCover(feedUrl, title, imageUrl, server),
    podcastId = podcastId,
    subscribed = podcastId != null && isSubscribed,
)

private fun ExploreEpisode.toUi(server: ServerConnection) = ExploreEpisodeUi(
    rank = rank,
    title = title,
    show = show,
    feedUrl = feedUrl,
    cover = exploreCover(feedUrl, show.ifBlank { title }, imageUrl, server),
    podcastId = podcastId,
    subscribed = podcastId != null && isSubscribed,
)
