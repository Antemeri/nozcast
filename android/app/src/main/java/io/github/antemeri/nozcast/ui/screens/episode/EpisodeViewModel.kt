package io.github.antemeri.nozcast.ui.screens.episode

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
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.data.api.TranscriptSegment
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.toUi

/** Transcription fournie par le flux : demandée seulement quand on l'ouvre, elle peut être longue. */
sealed interface TranscriptState {
    data object Hidden : TranscriptState
    data object Loading : TranscriptState
    data class Ready(val segments: List<TranscriptSegment>) : TranscriptState
    data class Failed(val error: LoadError) : TranscriptState
}

@Immutable
data class EpisodePageState(
    /** Vide si le flux n'annonce pas de chapitres, ou s'ils n'ont pas pu être lus. */
    val chapters: List<Chapter> = emptyList(),
    val bookmarks: List<Bookmark> = emptyList(),
    val transcript: TranscriptState = TranscriptState.Hidden,
    val episode: EpisodeUi? = null,
    /** HTML tel que l'auteur l'a écrit. Null tant qu'on ne le connaît pas. */
    val description: String? = null,
    val loading: Boolean = true,
    val error: LoadError? = null,
)

class EpisodeViewModel(
    private val episodeId: Long,
    private val repository: PodcastRepository,
    network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(EpisodePageState())
    val state = _state.asStateFlow()
    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()
    private var job: Job? = null

    init {
        load()
        viewModelScope.launch { network.available.collect { if (_state.value.error != null) load() } }
    }

    fun load() {
        job?.cancel()
        job = viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            if (_state.value.description == null) {
                loading(onError = {}) { repository.savedEpisode(episodeId) }
                    ?.let { (server, episode) -> show(episode.toUi(server), episode.description) }
            }
            val (server, episode) = loading(onError = { error ->
                _state.update { it.copy(loading = false, error = error) }
            }) { repository.episode(episodeId) } ?: return@launch
            show(episode.toUi(server), episode.description)
            _state.update { it.copy(loading = false) }
            // Les chapitres sont un bonus : sans eux (404, hébergeur muet), la page reste complète.
            if (episode.hasChapters && _state.value.chapters.isEmpty()) {
                loading(onError = {}) { repository.chapters(episodeId) }?.let { list ->
                    _state.update { it.copy(chapters = list.chapters) }
                }
            }
            // Les signets sont personnels : un ancien serveur répond 404 sans bloquer la page.
            loading(onError = {}) { repository.bookmarks(episodeId) }?.let { list ->
                _state.update { it.copy(bookmarks = list) }
            }
        }
    }

    fun addBookmark(positionSeconds: Double, note: String) {
        viewModelScope.launch {
            val saved = loading(onError = { _messages.tryEmit(R.string.bookmark_error) }) {
                repository.addBookmark(episodeId, positionSeconds, note)
            } ?: return@launch
            _state.update { cur ->
                cur.copy(bookmarks = (cur.bookmarks + saved).sortedBy { it.positionSeconds })
            }
            _messages.tryEmit(R.string.bookmark_saved)
        }
    }

    fun deleteBookmark(bookmarkId: Long) {
        viewModelScope.launch {
            loading(onError = { _messages.tryEmit(R.string.bookmark_error) }) {
                repository.deleteBookmark(bookmarkId)
            } ?: return@launch
            _state.update { cur -> cur.copy(bookmarks = cur.bookmarks.filterNot { it.id == bookmarkId }) }
            _messages.tryEmit(R.string.bookmark_deleted)
        }
    }

    fun showTranscript() {
        if (_state.value.transcript is TranscriptState.Loading) return
        _state.update { it.copy(transcript = TranscriptState.Loading) }
        viewModelScope.launch {
            val list = loading(onError = { error ->
                _state.update { it.copy(transcript = TranscriptState.Failed(error)) }
            }) { repository.transcript(episodeId) } ?: return@launch
            _state.update { it.copy(transcript = TranscriptState.Ready(list.segments)) }
        }
    }

    private fun show(episode: EpisodeUi, description: String?) =
        _state.update { it.copy(episode = episode, description = description.orEmpty()) }

    companion object {
        /** Fabrique liée à l'identifiant de l'épisode ouvert. */
        fun factory(id: Long) = viewModelFactory {
            initializer {
                container().run { EpisodeViewModel(id, podcasts, network) }
            }
        }
    }
}
