package io.github.antemeri.nozcast.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.widget.RemoteViews
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.player.NowPlaying
import io.github.antemeri.nozcast.player.togglePlaying
import io.github.antemeri.nozcast.player.withPlayer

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
                    playing = app.container.nowPlaying.value?.playing == true,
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
                withPlayer(app) { controller ->
                    when (action) {
                        ACTION_TOGGLE_PLAY -> controller.togglePlaying()
                        ACTION_SKIP_BACK -> controller.seekBack()
                        ACTION_SKIP_FORWARD -> controller.seekForward()
                    }
                }
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val ACTION_TOGGLE_PLAY = "io.github.antemeri.nozcast.widget.TOGGLE_PLAY"
        const val ACTION_SKIP_BACK = "io.github.antemeri.nozcast.widget.SKIP_BACK"
        const val ACTION_SKIP_FORWARD = "io.github.antemeri.nozcast.widget.SKIP_FORWARD"

        private val WidgetActions = setOf(ACTION_TOGGLE_PLAY, ACTION_SKIP_BACK, ACTION_SKIP_FORWARD)

        /** Met à jour tous les widgets posés sur l'écran d'accueil. */
        fun update(context: Context, now: NowPlaying?) {
            val manager = AppWidgetManager.getInstance(context)
            val ids = manager.getAppWidgetIds(ComponentName(context, NozcastWidgetProvider::class.java))
            if (ids.isEmpty()) return
            manager.updateAppWidget(ids, buildViews(context, now?.title, now?.podcast, now?.playing == true))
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
