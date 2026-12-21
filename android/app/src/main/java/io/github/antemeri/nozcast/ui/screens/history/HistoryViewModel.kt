package io.github.antemeri.nozcast.ui.screens.history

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
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.toUi

enum class HistoryTab(@StringRes val label: Int, val played: Boolean) {
    InProgress(R.string.history_tab_in_progress, false),
    Played(R.string.history_tab_played, true),
}

@Immutable
data class HistoryUiState(
    val tab: HistoryTab = HistoryTab.InProgress,
    val episodes: List<EpisodeUi> = emptyList(),
    val hasMore: Boolean = false,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class HistoryViewModel(
    private val repository: PodcastRepository,
    network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(HistoryUiState())
    val state = _state.asStateFlow()

    private var job: Job? = null
    private var offset = 0

    init {
        load(first = true)
        viewModelScope.launch {
            network.available.collect { if (_state.value.error != null) load(first = _state.value.episodes.isEmpty()) }
        }
    }

    fun choose(tab: HistoryTab) {
        if (tab == _state.value.tab) return
        _state.update { it.copy(tab = tab, episodes = emptyList(), hasMore = false, error = null) }
        load(first = true)
    }

    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        load(first = true)
    }

    fun loadMore() {
        val current = _state.value
        if (current.hasMore && !current.loading && current.error == null) load(first = false)
    }

    private fun load(first: Boolean) {
        job?.cancel()
        val tab = _state.value.tab
        _state.update { it.copy(loading = true, error = null) }
        job = viewModelScope.launch {
            val start = if (first) 0 else offset
            val (server, page) = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) {
                repository.historyEpisodes(played = tab.played, offset = start, limit = PAGE_SIZE)
            } ?: return@launch
            offset = start + page.episodes.size
            _state.update { cur ->
                val base = if (first) emptyList() else cur.episodes
                cur.copy(
                    episodes = (base + page.episodes.map { it.toUi(server) }).distinctBy { it.id },
                    hasMore = page.episodes.isNotEmpty() && offset < page.total,
                    loading = false,
                    refreshing = false,
                )
            }
        }
    }

    companion object {
        private const val PAGE_SIZE = 40

        val Factory = viewModelFactory {
            initializer { container().run { HistoryViewModel(podcasts, network) } }
        }
    }
}
