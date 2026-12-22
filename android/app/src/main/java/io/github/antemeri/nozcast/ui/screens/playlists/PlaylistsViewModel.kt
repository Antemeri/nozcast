package io.github.antemeri.nozcast.ui.screens.playlists

import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.api.Playlist
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.toUi

@Immutable
data class PlaylistsUiState(
    val playlists: List<Playlist> = emptyList(),
    val loading: Boolean = false,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

/** Liste des playlists de l'utilisateur et ajout rapide d'un épisode. */
class PlaylistsViewModel(private val repository: PodcastRepository) : ViewModel() {
    private val _state = MutableStateFlow(PlaylistsUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var job: Job? = null

    fun load(refreshing: Boolean = false) {
        job?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val found = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) { repository.playlists() } ?: return@launch
            _state.update { it.copy(playlists = found, loading = false, refreshing = false) }
        }
    }

    fun create(name: String, addEpisodeId: Long? = null) {
        val clean = name.trim()
        if (clean.isEmpty()) return
        viewModelScope.launch {
            val created = loading(onError = { _messages.tryEmit(it.title) }) {
                val p = repository.createPlaylist(clean)
                if (addEpisodeId != null) repository.addToPlaylist(p.id, addEpisodeId)
                p
            } ?: return@launch
            _messages.tryEmit(if (addEpisodeId != null) R.string.playlist_episode_added else R.string.playlist_created)
            _state.update { it.copy(playlists = it.playlists + created) }
            load(refreshing = true)
        }
    }

    fun rename(id: Long, name: String) {
        val clean = name.trim()
        if (clean.isEmpty()) return
        viewModelScope.launch {
            val updated = loading(onError = { _messages.tryEmit(it.title) }) {
                repository.renamePlaylist(id, clean)
            } ?: return@launch
            _state.update { state ->
                state.copy(playlists = state.playlists.map { if (it.id == id) updated else it })
            }
            _messages.tryEmit(R.string.playlist_renamed)
        }
    }

    fun delete(id: Long) {
        viewModelScope.launch {
            val ok = loading(onError = { _messages.tryEmit(it.title) }) {
                repository.deletePlaylist(id); true
            } ?: return@launch
            if (ok) {
                _state.update { state -> state.copy(playlists = state.playlists.filterNot { it.id == id }) }
                _messages.tryEmit(R.string.playlist_deleted)
            }
        }
    }

    fun addEpisode(playlistId: Long, episodeId: Long, onFailed: () -> Unit = {}) {
        viewModelScope.launch {
            loading(onError = {
                _messages.tryEmit(it.title)
                onFailed()
            }) { repository.addToPlaylist(playlistId, episodeId); true } ?: return@launch
            _messages.tryEmit(R.string.playlist_episode_added)
            load(refreshing = true)
        }
    }

    companion object {
        val Factory = viewModelFactory {
            initializer { container().run { PlaylistsViewModel(podcasts) } }
        }
    }
}

@Immutable
data class PlaylistDetailUiState(
    val id: Long,
    val name: String = "",
    val episodes: List<EpisodeUi> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class PlaylistDetailViewModel(
    private val playlistId: Long,
    private val repository: PodcastRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(PlaylistDetailUiState(id = playlistId))
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var job: Job? = null

    init {
        load(refreshing = false)
    }

    fun load(refreshing: Boolean = false) {
        job?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val (server, detail) = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) { repository.playlist(playlistId) } ?: return@launch
            _state.update {
                it.copy(
                    name = detail.name,
                    episodes = detail.episodes.map { ep -> ep.toUi(server) },
                    loading = false,
                    refreshing = false,
                )
            }
        }
    }

    fun rename(name: String) {
        val clean = name.trim()
        if (clean.isEmpty()) return
        viewModelScope.launch {
            val updated = loading(onError = { _messages.tryEmit(it.title) }) {
                repository.renamePlaylist(playlistId, clean)
            } ?: return@launch
            _state.update { it.copy(name = updated.name) }
            _messages.tryEmit(R.string.playlist_renamed)
        }
    }

    fun removeEpisode(episodeId: Long) {
        val before = _state.value.episodes
        _state.update { it.copy(episodes = it.episodes.filterNot { ep -> ep.id == episodeId }) }
        viewModelScope.launch {
            val ok = loading(onError = {
                _state.update { state -> state.copy(episodes = before) }
                _messages.tryEmit(it.title)
            }) { repository.removeFromPlaylist(playlistId, episodeId); true }
            if (ok == true) _messages.tryEmit(R.string.playlist_episode_removed)
        }
    }

    fun move(fromIndex: Int, toIndex: Int) {
        val current = _state.value.episodes
        if (fromIndex !in current.indices || toIndex !in current.indices || fromIndex == toIndex) return
        val reordered = current.toMutableList().apply { add(toIndex, removeAt(fromIndex)) }
        _state.update { it.copy(episodes = reordered) }
        viewModelScope.launch {
            loading(onError = {
                _state.update { state -> state.copy(episodes = current) }
                _messages.tryEmit(it.title)
            }) { repository.replacePlaylist(playlistId, reordered.map { it.id }) }
        }
    }

    fun delete(onDeleted: () -> Unit) {
        viewModelScope.launch {
            val ok = loading(onError = { _messages.tryEmit(it.title) }) {
                repository.deletePlaylist(playlistId); true
            }
            if (ok == true) {
                _messages.tryEmit(R.string.playlist_deleted)
                onDeleted()
            }
        }
    }

    companion object {
        fun factory(id: Long) = viewModelFactory {
            initializer { container().run { PlaylistDetailViewModel(id, podcasts) } }
        }
    }
}
