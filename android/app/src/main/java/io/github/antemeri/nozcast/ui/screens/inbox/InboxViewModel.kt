package io.github.antemeri.nozcast.ui.screens.inbox

import androidx.annotation.StringRes
import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.AppSettingsStore
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.toUi

enum class InboxTab(@StringRes val label: Int, val dismissed: Boolean) {
    ToTriage(R.string.inbox_tab_to_triage, false),
    Dismissed(R.string.inbox_tab_dismissed, true),
}

@Immutable
data class InboxUiState(
    val tab: InboxTab = InboxTab.ToTriage,
    val sinceDays: Int = AppSettings().inboxDays,
    val episodes: List<EpisodeUi> = emptyList(),
    val total: Int = 0,
    val hasMore: Boolean = false,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

/** Remet à sa place un épisode retiré trop vite : le serveur a refusé le geste. */
internal fun InboxUiState.putBack(episode: EpisodeUi, index: Int): InboxUiState =
    if (index < 0 || episodes.any { it.id == episode.id }) this
    else copy(
        episodes = episodes.toMutableList().apply { add(index.coerceAtMost(size), episode) },
        total = total + 1,
    )

class InboxViewModel(
    private val repository: PodcastRepository,
    private val settings: AppSettingsStore,
    network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(
        InboxUiState(sinceDays = settings.state.value?.inboxDays ?: AppSettings().inboxDays)
    )
    val state = _state.asStateFlow()

    private var job: Job? = null
    private var offset = 0

    init {
        viewModelScope.launch {
            settings.state
                .filterNotNull()
                .map { it.inboxDays }
                .distinctUntilChanged()
                .collect { days ->
                    _state.update { it.copy(sinceDays = days) }
                    load(first = true)
                }
        }
        viewModelScope.launch {
            network.available.collect { if (_state.value.error != null) load(first = _state.value.episodes.isEmpty()) }
        }
    }

    fun choose(tab: InboxTab) {
        if (tab == _state.value.tab) return
        _state.update { it.copy(tab = tab, episodes = emptyList(), total = 0, hasMore = false, error = null) }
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

    /**
     * Retrait optimiste immédiat de la liste/pile après un triage (Match ou Ignorer/Restaurer).
     * Renvoie de quoi le remettre si le serveur refuse.
     */
    fun removeLocally(episodeId: Long): () -> Unit {
        val before = _state.value
        val index = before.episodes.indexOfFirst { it.id == episodeId }
        _state.update { cur ->
            val kept = cur.episodes.filterNot { it.id == episodeId }
            cur.copy(episodes = kept, total = (cur.total - 1).coerceAtLeast(kept.size))
        }
        val cur = _state.value
        if (cur.episodes.size <= 5 && cur.hasMore && !cur.loading) load(first = false)
        return {
            before.episodes.getOrNull(index)?.let { episode ->
                _state.update { if (it.tab == before.tab) it.putBack(episode, index) else it }
            }
        }
    }

    fun setDismissed(episode: EpisodeUi, dismissed: Boolean, onDone: (Boolean) -> Unit = {}) {
        val putBack = removeLocally(episode.id)
        viewModelScope.launch {
            val updated = loading(onError = {}) { repository.setDismissed(episode.id, dismissed) }
            if (updated == null) putBack()
            onDone(updated != null)
        }
    }

    /** Ignore d'un coup tous les épisodes en attente dans la fenêtre courante de la boîte de réception. */
    fun dismissAll(onDone: (Int?) -> Unit = {}) {
        val days = _state.value.sinceDays
        viewModelScope.launch {
            val count = loading(onError = {}) { repository.dismissAllInbox(sinceDays = days) }
            if (count != null) {
                // Une page demandée avant ce geste ramènerait les épisodes ignorés.
                job?.cancel()
                _state.update {
                    it.copy(episodes = emptyList(), total = 0, hasMore = false, loading = false, refreshing = false)
                }
            }
            onDone(count)
        }
    }

    private fun load(first: Boolean) {
        job?.cancel()
        val tab = _state.value.tab
        val days = _state.value.sinceDays
        _state.update { it.copy(loading = true, error = null) }
        job = viewModelScope.launch {
            // Dans « À trier », les épisodes triés sortent aussi de la boîte côté serveur :
            // l'offset suivant correspond au nombre d'épisodes encore en mémoire.
            val start = when {
                first -> 0
                tab == InboxTab.ToTriage -> _state.value.episodes.size
                else -> offset
            }
            val (server, page) = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) {
                repository.inboxEpisodes(
                    dismissed = tab.dismissed,
                    sinceDays = days,
                    offset = start,
                    limit = PAGE_SIZE,
                )
            } ?: return@launch
            offset = start + page.episodes.size
            _state.update { cur ->
                val base = if (first) emptyList() else cur.episodes
                val merged = (base + page.episodes.map { it.toUi(server) }).distinctBy { it.id }
                cur.copy(
                    episodes = merged,
                    total = page.total,
                    hasMore = page.episodes.isNotEmpty() && merged.size < page.total,
                    loading = false,
                    refreshing = false,
                )
            }
        }
    }

    companion object {
        private const val PAGE_SIZE = 40

        val Factory = viewModelFactory {
            initializer { container().run { InboxViewModel(podcasts, appSettings, network) } }
        }
    }
}
