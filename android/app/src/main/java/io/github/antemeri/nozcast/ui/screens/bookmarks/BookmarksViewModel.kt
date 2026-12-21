package io.github.antemeri.nozcast.ui.screens.bookmarks

import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.format.formatClock

@Immutable
data class BookmarksUiState(
    val query: String = "",
    val bookmarks: List<Bookmark> = emptyList(),
    val serverBaseUrl: String = "",
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class BookmarksViewModel(
    private val repository: PodcastRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(BookmarksUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var job: Job? = null
    private var searchJob: Job? = null

    init {
        load(refreshing = false)
    }

    fun type(text: String) {
        if (text == _state.value.query) return
        _state.update { it.copy(query = text) }
        searchJob?.cancel()
        searchJob = viewModelScope.launch {
            delay(300L)
            load(refreshing = false)
        }
    }

    fun refresh() = load(refreshing = true)

    fun delete(bookmarkId: Long) {
        val prev = _state.value.bookmarks
        _state.update { it.copy(bookmarks = it.bookmarks.filterNot { b -> b.id == bookmarkId }) }
        viewModelScope.launch {
            val ok = loading(onError = {}) { repository.deleteBookmark(bookmarkId) } != null
            if (ok) {
                _messages.tryEmit(R.string.bookmark_deleted)
            } else {
                _state.update { it.copy(bookmarks = prev) }
                _messages.tryEmit(R.string.bookmark_error)
            }
        }
    }

    fun exportMarkdown(heading: String): String =
        formatBookmarksMarkdown(heading, _state.value.bookmarks, _state.value.serverBaseUrl)

    private fun load(refreshing: Boolean) {
        job?.cancel()
        val q = _state.value.query
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val result = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) {
                repository.allBookmarks(q)
            } ?: return@launch
            val (server, list) = result
            _state.update {
                it.copy(
                    bookmarks = list,
                    serverBaseUrl = server.url.toString().trimEnd('/'),
                    loading = false,
                    refreshing = false,
                    error = null,
                )
            }
        }
    }

    companion object {
        val Factory = viewModelFactory {
            initializer { container().run { BookmarksViewModel(podcasts) } }
        }

        internal fun formatBookmarksMarkdown(
            heading: String,
            items: List<Bookmark>,
            baseUrl: String,
        ): String = buildString {
            append("# ").append(heading).append("\n\n")
            val base = baseUrl.trimEnd('/')
            val grouped = linkedMapOf<Triple<String, Long, String>, MutableList<Bookmark>>()
            for (bm in items) {
                val key = Triple(bm.podcastTitle, bm.episodeId, bm.episodeTitle)
                grouped.getOrPut(key) { mutableListOf() }.add(bm)
            }
            for ((key, list) in grouped) {
                val (pod, epId, epTitle) = key
                append("## ").append(pod).append(" — ").append(epTitle).append('\n')
                if (base.isNotEmpty()) append(base).append("/episodes/").append(epId).append('\n')
                append('\n')
                for (bm in list) {
                    val ts = formatClock(bm.positionSeconds.toInt().coerceAtLeast(0))
                    if (base.isNotEmpty()) {
                        append("- [").append(ts).append("](").append(base).append("/episodes/").append(bm.episodeId).append(')')
                    } else {
                        append("- **").append(ts).append("**")
                    }
                    val note = bm.note.trim().replace('\n', ' ')
                    if (note.isNotEmpty()) append(" — ").append(note)
                    append('\n')
                }
                append('\n')
            }
        }
    }
}
