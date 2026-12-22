package io.github.antemeri.nozcast.player

import android.app.Application
import android.content.ComponentName
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import io.github.antemeri.nozcast.data.db.EpisodeCard
import java.util.concurrent.ExecutionException
import kotlin.coroutines.resume
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull

// Le widget, la tuile et la notification commandent le lecteur sans écran, le temps d'un appui.

/** Android laisse une dizaine de secondes à un widget pour répondre à un appui. */
private val START_WITHIN = 8.seconds

/**
 * Commande le lecteur. Avec l'appli elle-même, et non le contexte reçu par un récepteur : Android interdit à ce
 * dernier de se lier à un service, et arrête l'appli.
 */
internal suspend fun withPlayer(app: Application, use: suspend (MediaController) -> Unit) {
    val token = SessionToken(app, ComponentName(app, PlaybackService::class.java))
    val future = MediaController.Builder(app, token).buildAsync()
    try {
        suspendCancellableCoroutine { done ->
            future.addListener({ done.resume(Unit) }, ContextCompat.getMainExecutor(app))
        }
        use(future.get())
    } catch (e: ExecutionException) {
        Log.w("NozcastPlayer", "lecteur injoignable", e)
    } finally {
        MediaController.releaseFuture(future)
    }
}

/** Lecture ou pause. Appli fermée, le service ne vit que par ce lien tant que le son n'a pas démarré : on l'attend. */
internal suspend fun MediaController.togglePlaying() {
    Util.handlePlayPauseButtonAction(this)
    if (playWhenReady) withTimeoutOrNull(START_WITHIN) { awaitSound() }
}

/** Lance cet épisode, et attend le son pour la même raison. */
internal suspend fun MediaController.playEpisode(episode: EpisodeCard) {
    if (currentMediaItem?.mediaId != episode.episodeId.toString()) setMediaItem(episode.toMediaItem())
    Util.handlePlayButtonAction(this)
    withTimeoutOrNull(START_WITHIN) { awaitSound() }
}

internal suspend fun Player.awaitSound() {
    if (isPlaying) return
    var listener: Player.Listener? = null
    try {
        suspendCancellableCoroutine { done ->
            // Un épisode chargé qui ne veut plus jouer : Android a refusé le son, pendant un appel par exemple.
            fun look() {
                val over = isPlaying || playerError != null || (currentMediaItem != null && !playWhenReady)
                if (over && done.isActive) done.resume(Unit)
            }
            listener = object : Player.Listener {
                override fun onIsPlayingChanged(isPlaying: Boolean) = look()
                override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) = look()
                override fun onPlayerError(error: PlaybackException) = look()
            }.also(::addListener)
        }
    } finally {
        listener?.let(::removeListener)
    }
}
