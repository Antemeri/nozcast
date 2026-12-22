package io.github.antemeri.nozcast.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.util.Log
import android.widget.RemoteViews
import androidx.core.content.ContextCompat
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import java.util.concurrent.ExecutionException
import kotlin.coroutines.resume
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.player.PlaybackService

/**
 * Widget écran d'accueil : affiche l'épisode en cours (ou le dernier écouté) avec
 * reculer, lecture/pause et avancer, sans réveiller l'interface complète.
 */
class NozcastWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        val pending = goAsync()
        val app = context.applicationContext as NozcastApplication
        app.container.mainScope.launch {
            try {
                val server = app.container.connections.current()?.key
                val last = if (server != null) app.container.lastEpisodes.find(server) else null
                val views = buildViews(
                    context = context,
                    title = last?.title,
                    podcast = last?.podcastTitle,
                    playing = playing,
                )
                appWidgetManager.updateAppWidget(appWidgetIds, views)
            } finally {
                pending.finish()
            }
        }
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        val action = intent.action ?: return
        if (action !in WidgetActions) return
        val pending = goAsync()
        val app = context.applicationContext as NozcastApplication
        app.container.mainScope.launch {
            try {
                withController(app) { controller ->
                    when (action) {
                        ACTION_TOGGLE_PLAY -> {
                            Util.handlePlayPauseButtonAction(controller)
                            // Appli fermée : le service ne vit que par ce lien tant que le son n'a pas démarré.
                            if (controller.playWhenReady) withTimeoutOrNull(START_WITHIN) { controller.awaitSound() }
                        }
                        ACTION_SKIP_BACK -> controller.seekBack()
                        ACTION_SKIP_FORWARD -> controller.seekForward()
                    }
                }
            } finally {
                pending.finish()
            }
        }
    }

    /**
     * Commande le lecteur. Avec le contexte de l'appli et non celui reçu par [onReceive] : Android interdit
     * à ce dernier de se lier à un service, et arrête l'appli.
     */
    private suspend fun withController(app: Context, use: suspend (MediaController) -> Unit) {
        val token = SessionToken(app, ComponentName(app, PlaybackService::class.java))
        val future = MediaController.Builder(app, token).buildAsync()
        try {
            suspendCancellableCoroutine { done ->
                future.addListener({ done.resume(Unit) }, ContextCompat.getMainExecutor(app))
            }
            use(future.get())
        } catch (e: ExecutionException) {
            Log.w("NozcastWidget", "lecteur injoignable", e)
        } finally {
            MediaController.releaseFuture(future)
        }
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

    companion object {
        const val ACTION_TOGGLE_PLAY = "io.github.antemeri.nozcast.widget.TOGGLE_PLAY"
        const val ACTION_SKIP_BACK = "io.github.antemeri.nozcast.widget.SKIP_BACK"
        const val ACTION_SKIP_FORWARD = "io.github.antemeri.nozcast.widget.SKIP_FORWARD"

        private val WidgetActions = setOf(ACTION_TOGGLE_PLAY, ACTION_SKIP_BACK, ACTION_SKIP_FORWARD)

        /** Android laisse une dizaine de secondes à un widget pour répondre à un appui. */
        private val START_WITHIN = 8.seconds

        /** Dernier état donné par le lecteur, pour un widget posé pendant une lecture. */
        private var playing = false

        /** Met à jour tous les widgets posés sur l'écran d'accueil. */
        fun update(context: Context, title: String?, podcast: String?, playing: Boolean) {
            this.playing = playing
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, NozcastWidgetProvider::class.java))
            if (ids.isEmpty()) return
            manager.updateAppWidget(ids, buildViews(context, title, podcast, playing))
        }

        private fun buildViews(context: Context, title: String?, podcast: String?, playing: Boolean): RemoteViews {
            val views = RemoteViews(context.packageName, R.layout.widget_player)
            views.setTextViewText(
                R.id.widget_title,
                title?.takeIf { it.isNotBlank() } ?: context.getString(R.string.app_name),
            )
            views.setTextViewText(
                R.id.widget_podcast,
                podcast?.takeIf { it.isNotBlank() } ?: context.getString(R.string.widget_idle),
            )
            views.setImageViewResource(
                R.id.widget_play,
                if (playing) R.drawable.ic_pause else R.drawable.ic_play,
            )
            views.setContentDescription(
                R.id.widget_play,
                context.getString(if (playing) R.string.action_pause else R.string.action_play),
            )
            val openApp = PendingIntent.getActivity(
                context,
                0,
                Intent(context, MainActivity::class.java)
                    .setAction(MainActivity.ACTION_OPEN_PLAYER)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            views.setOnClickPendingIntent(R.id.widget_body, openApp)
            views.setOnClickPendingIntent(R.id.widget_play, broadcast(context, 1, ACTION_TOGGLE_PLAY))
            views.setOnClickPendingIntent(R.id.widget_back, broadcast(context, 2, ACTION_SKIP_BACK))
            views.setOnClickPendingIntent(R.id.widget_forward, broadcast(context, 3, ACTION_SKIP_FORWARD))
            return views
        }

        private fun broadcast(context: Context, code: Int, action: String) = PendingIntent.getBroadcast(
            context,
            code,
            Intent(context, NozcastWidgetProvider::class.java).setAction(action),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
    }
}
