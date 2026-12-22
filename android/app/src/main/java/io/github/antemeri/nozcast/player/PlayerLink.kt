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
import java.util.concurrent.ExecutionException
import kotlin.coroutines.resume
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull

// Le widget et la tuile commandent le lecteur sans écran, le temps d'un appui.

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

private suspend fun MediaController.awaitSound() {
    if (isPlaying) return
    var listener: Player.Listener? = null
    try {
        suspendCancellableCoroutine { done ->
            listener = object : Player.Listener {
                override fun onIsPlayingChanged(isPlaying: Boolean) {
                    if (isPlaying && done.isActive) done.resume(Unit)
                }

                override fun onPlayerError(error: PlaybackException) {
                    if (done.isActive) done.resume(Unit)
                }
            }.also(::addListener)
        }
    } finally {
        listener?.let(::removeListener)
    }
}
