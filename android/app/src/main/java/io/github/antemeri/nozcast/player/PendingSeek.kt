package io.github.antemeri.nozcast.player

import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player

/**
 * Va à un endroit de l'épisode, même s'il n'est pas encore chargé. Le lecteur laisse tomber un saut tant qu'un
 * épisode n'est pas prêt, et le service choisit lui-même où il commence : la demande attend jusque-là.
 */
internal class PendingSeek {
    /** Où l'on va, tant que le lecteur n'y est pas. */
    var targetMs: Long? = null
        private set

    private var stopWaiting = {}

    /** [loading] : l'épisode vient d'être demandé, ce que permet le lecteur vaut encore pour le précédent. */
    fun seek(player: Player, positionMs: Long, loading: Boolean = false) {
        cancel()
        if (!loading && player.isCommandAvailable(Player.COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM)) return player.seekTo(positionMs)
        val wanted = player.currentMediaItem?.mediaId
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(playbackState: Int) {
                if (playbackState != Player.STATE_READY) return
                cancel()
                player.seekTo(positionMs)
            }

            override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
                if (mediaItem?.mediaId != wanted) cancel()
            }

            override fun onPlayerError(error: PlaybackException) = cancel()
        }
        targetMs = positionMs
        player.addListener(listener)
        stopWaiting = { player.removeListener(listener) }
    }

    fun cancel() {
        stopWaiting()
        stopWaiting = {}
        targetMs = null
    }
}
