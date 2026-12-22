package io.github.antemeri.nozcast.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.data.SyncWorker
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.player.toCard
import io.github.antemeri.nozcast.player.toEpisodeUi
import io.github.antemeri.nozcast.ui.model.CopyState
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.model.ShelfUi

/** File d'attente et épisodes du téléphone. Tout vient de la base locale, donc marche sans réseau. */
class ShelfViewModel(private val container: AppContainer) : ViewModel() {
    val state: StateFlow<ShelfUi> = combine(
        container.connections.perServer(container.queue::watch),
        container.connections.perServer(container.downloads::watch),
    ) { queue, downloads ->
        ShelfUi(
            queue = queue.map { it.episode.toEpisodeUi().copy(downloaded = it.playable, playable = it.playable) },
            copies = downloads.map { it.toUi() },
        )
    }.stateIn(viewModelScope, SharingStarted.Eagerly, ShelfUi())

    fun enqueue(episode: EpisodeUi) = act { container.queue.add(it, episode.toCard()) }
    fun dequeue(episode: EpisodeUi) = act { container.queue.remove(it, episode.id) }
    fun reorder(episodeIds: List<Long>) = act { container.queue.reorder(it, episodeIds) }
    fun download(episode: EpisodeUi) = act { container.downloads.add(it, episode.toCard()) }
    fun removeCopy(episode: EpisodeUi) = act { container.downloads.remove(it, episode.id) }

    /** Marque l'épisode écouté ou non écouté, et pousse le changement vers le serveur. */
    fun togglePlayed(episode: EpisodeUi): Boolean {
        val nextPlayed = episode.listening != Listening.Played
        val durationMs = episode.durationSeconds * 1000L
        val positionMs = if (nextPlayed) durationMs else 0L
        act { server ->
            container.progress.save(server, episode.id, positionMs, durationMs, nextPlayed, marked = true)
            if (nextPlayed) container.queue.remove(server, episode.id)
            if (!container.progress.tryPush()) SyncWorker.schedule(container.application)
        }
        return nextPlayed
    }

    /** Annule un basculement écouté/non écouté en restaurant exactement la position et la file d'avant. */
    fun restoreListening(episode: EpisodeUi, wasQueued: Boolean) {
        val prevPlayed = episode.listening == Listening.Played
        val durationMs = episode.durationSeconds * 1000L
        val positionMs = episode.positionSeconds * 1000L
        act { server ->
            container.progress.save(server, episode.id, positionMs, durationMs, prevPlayed, marked = true)
            if (wasQueued) container.queue.add(server, episode.toCard())
            if (!container.progress.tryPush()) SyncWorker.schedule(container.application)
        }
    }

    // Portée de l'appli : fermer l'écran ne doit pas interrompre un changement déjà demandé.
    private fun act(block: suspend (server: String) -> Unit) {
        container.mainScope.launch { container.connections.current()?.let { block(it.key) } }
    }

    private fun Download.toUi() = PhoneCopy(
        episode = episode.toEpisodeUi(),
        state = when (state) {
            Download.DONE -> CopyState.Done
            Download.FAILED -> CopyState.Failed
            Download.NO_SPACE -> CopyState.NoSpace
            else -> CopyState.Waiting
        },
        bytes = bytes,
        total = total,
    )

    companion object {
        val Factory = viewModelFactory { initializer { ShelfViewModel(container()) } }
    }
}
