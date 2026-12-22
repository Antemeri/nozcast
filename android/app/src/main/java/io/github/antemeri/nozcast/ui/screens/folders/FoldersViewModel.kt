package io.github.antemeri.nozcast.ui.screens.folders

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
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.container
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.toUi

@Immutable
data class FoldersUiState(
    val folders: List<Folder> = emptyList(),
    val loading: Boolean = false,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class FoldersViewModel(private val repository: PodcastRepository) : ViewModel() {
    private val _state = MutableStateFlow(FoldersUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var job: Job? = null

    fun load(refreshing: Boolean = false) {
        job?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val list = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) {
                repository.folders()
            } ?: return@launch
            _state.update { it.copy(folders = list, loading = false, refreshing = false, error = null) }
        }
    }

    fun create(name: String, addPodcastId: Long? = null) {
        val trimmed = name.trim()
        if (trimmed.isEmpty()) return
        viewModelScope.launch {
            val created = loading(onError = { _messages.tryEmit(R.string.folder_name_error) }) {
                repository.createFolder(trimmed)
            } ?: return@launch
            if (addPodcastId != null) {
                loading(onError = { _messages.tryEmit(it.title) }) { repository.addPodcastToFolder(created.id, addPodcastId) }
                    ?.let { _messages.tryEmit(R.string.folder_podcast_added) }
            } else {
                _messages.tryEmit(R.string.folder_created)
            }
            load(refreshing = true)
        }
    }

    fun togglePodcast(folderId: Long, podcastId: Long, currentlyIn: Boolean) {
        viewModelScope.launch {
            val ok = loading(onError = { _messages.tryEmit(it.title) }) {
                if (currentlyIn) repository.removePodcastFromFolder(folderId, podcastId)
                else repository.addPodcastToFolder(folderId, podcastId)
            } != null
            if (ok) {
                _messages.tryEmit(if (currentlyIn) R.string.folder_podcast_removed else R.string.folder_podcast_added)
                load(refreshing = true)
            }
        }
    }

    companion object {
        val Factory = viewModelFactory {
            initializer { FoldersViewModel(container().podcasts) }
        }
    }
}

@Immutable
data class FolderDetailUiState(
    val name: String = "",
    val podcasts: List<PodcastUi> = emptyList(),
    val episodes: List<EpisodeUi> = emptyList(),
    val hasMore: Boolean = false,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class FolderDetailViewModel(
    private val folderId: Long,
    private val repository: PodcastRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(FolderDetailUiState())
    val state = _state.asStateFlow()

    private val _messages = MutableSharedFlow<Int>(extraBufferCapacity = 4)
    val messages = _messages.asSharedFlow()

    private var job: Job? = null
    private var moreJob: Job? = null
    private var offset = 0

    init {
        load(refreshing = false)
    }

    fun load(refreshing: Boolean = false) {
        job?.cancel()
        moreJob?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val detail = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) {
                repository.folder(folderId)
            } ?: return@launch
            val (server, folder) = detail
            val epsPage = loading(onError = {}) {
                repository.folderEpisodes(folderId, offset = 0, limit = PAGE_SIZE)
            }
            val episodes = epsPage?.second?.episodes?.map { it.toUi(epsPage.first) }.orEmpty()
            offset = episodes.size
            val total = epsPage?.second?.total ?: 0
            _state.update {
                it.copy(
                    name = folder.name,
                    podcasts = folder.podcasts.map { p -> p.toUi(server) },
                    episodes = episodes,
                    hasMore = episodes.isNotEmpty() && offset < total,
                    loading = false,
                    refreshing = false,
                    error = null,
                )
            }
        }
    }

    fun loadMore() {
        val cur = _state.value
        if (!cur.hasMore || cur.loading || moreJob?.isActive == true) return
        moreJob = viewModelScope.launch {
            val page = loading(onError = {}) {
                repository.folderEpisodes(folderId, offset = offset, limit = PAGE_SIZE)
            } ?: return@launch
            offset += page.second.episodes.size
            _state.update { st ->
                st.copy(
                    episodes = (st.episodes + page.second.episodes.map { it.toUi(page.first) }).distinctBy { it.id },
                    hasMore = page.second.episodes.isNotEmpty() && offset < page.second.total,
                )
            }
        }
    }

    fun addPodcast(podcastId: Long) {
        viewModelScope.launch {
            if (loading(onError = { _messages.tryEmit(it.title) }) { repository.addPodcastToFolder(folderId, podcastId) } != null) {
                _messages.tryEmit(R.string.folder_podcast_added)
                load(refreshing = true)
            }
        }
    }

    fun removePodcast(podcastId: Long) {
        viewModelScope.launch {
            if (loading(onError = { _messages.tryEmit(it.title) }) { repository.removePodcastFromFolder(folderId, podcastId) } != null) {
                _messages.tryEmit(R.string.folder_podcast_removed)
                load(refreshing = true)
            }
        }
    }

    fun rename(name: String) {
        val trimmed = name.trim()
        if (trimmed.isEmpty()) return
        viewModelScope.launch {
            val updated = loading(onError = { _messages.tryEmit(R.string.folder_name_error) }) {
                repository.renameFolder(folderId, trimmed)
            } ?: return@launch
            _state.update { it.copy(name = updated.name) }
            _messages.tryEmit(R.string.folder_renamed)
        }
    }

    fun delete(onDeleted: () -> Unit) {
        viewModelScope.launch {
            if (loading(onError = { _messages.tryEmit(it.title) }) { repository.deleteFolder(folderId) } != null) {
                _messages.tryEmit(R.string.folder_deleted)
                onDeleted()
            }
        }
    }

    companion object {
        private const val PAGE_SIZE = 40

        fun factory(id: Long) = viewModelFactory {
            initializer { FolderDetailViewModel(id, container().podcasts) }
        }
    }
}
