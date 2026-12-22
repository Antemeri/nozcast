package io.github.antemeri.nozcast.alerts

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.widget.Toast
import androidx.compose.ui.graphics.toArgb
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.text.bold
import androidx.core.text.buildSpannedString
import coil3.SingletonImageLoader
import coil3.request.ImageRequest
import coil3.request.allowHardware
import coil3.toBitmap
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.player.playEpisode
import io.github.antemeri.nozcast.player.withPlayer
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

private const val CHANNEL = "new_episodes"

/** Un seul numéro, donc une seule notification pour tous les épisodes. Media3 a pris 1001 pour la lecture. */
private const val ID = 1

private const val ACTION_LISTEN = "io.github.antemeri.nozcast.alerts.LISTEN"
private const val ACTION_QUEUE = "io.github.antemeri.nozcast.alerts.QUEUE"

private val Context.notifications get() = getSystemService(NotificationManager::class.java)

/** Android ne montrerait rien : permission refusée, ou notifications coupées dans ses réglages. */
internal fun Context.alertsBlocked(): Boolean {
    val manager = NotificationManagerCompat.from(this)
    return !manager.areNotificationsEnabled() ||
        manager.getNotificationChannelCompat(CHANNEL)?.importance == NotificationManagerCompat.IMPORTANCE_NONE
}

internal fun Context.isNewsShown(): Boolean = notifications.activeNotifications.any { it.id == ID }

/** Annonce ces épisodes. Déjà affichée, la notification change sans sonner ; une liste vide la retire. */
internal suspend fun Context.showNews(episodes: List<EpisodeCard>) {
    if (episodes.isEmpty()) return notifications.cancel(ID)
    // Refait à chaque fois : son nom suit la langue de l'appli.
    NotificationManagerCompat.from(this).createNotificationChannel(
        NotificationChannelCompat.Builder(CHANNEL, NotificationManagerCompat.IMPORTANCE_DEFAULT)
            .setName(getString(R.string.alerts_episodes)).build()
    )
    notifications.notify(ID, newsNotification(episodes))
}

private suspend fun Context.newsNotification(episodes: List<EpisodeCard>): Notification {
    val builder = NotificationCompat.Builder(this, CHANNEL)
        .setSmallIcon(R.drawable.ic_tile)
        .setColor(NozcastColors.Sage.toArgb())
        .setContentIntent(
            PendingIntent.getActivity(
                this, 0,
                Intent(this, MainActivity::class.java).setAction(MainActivity.ACTION_NEWS)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
        )
        .setAutoCancel(true)
        .setOnlyAlertOnce(true)
    val alone = episodes.singleOrNull()
    if (alone != null) {
        builder.setContentTitle(alone.podcastTitle)
            .setContentText(alone.title)
            .setStyle(NotificationCompat.BigTextStyle().bigText(alone.title))
            .setLargeIcon(cover(alone))
            .addAction(R.drawable.ic_play, getString(R.string.alerts_listen), button(ACTION_LISTEN))
            .addAction(R.drawable.ic_queue_add, getString(R.string.action_queue_add), button(ACTION_QUEUE))
    } else {
        val title = resources.getQuantityString(R.plurals.alerts_count, episodes.size, episodes.size)
        val list = NotificationCompat.InboxStyle()
        val lines = shownLines(episodes.size)
        episodes.take(lines).forEach { list.addLine(buildSpannedString { bold { append(it.podcastTitle) }.append("  ").append(it.title) }) }
        val more = episodes.size - lines
        if (more > 0) list.addLine(resources.getQuantityString(R.plurals.alerts_more, more, more))
        builder.setContentTitle(title)
            .setContentText(episodes.map { it.podcastTitle }.distinct().joinToString())
            .setStyle(list)
    }
    return builder.build()
}

/** Android montre sept lignes au plus. Au-delà de six épisodes, la dernière dit combien il en reste. */
internal fun shownLines(count: Int): Int = if (count <= 6) count else 5

/** Sans réponse au bout de dix secondes, la notification part sans pochette. */
private suspend fun Context.cover(episode: EpisodeCard): Bitmap? = withTimeoutOrNull(10.seconds) {
    val request = ImageRequest.Builder(this@cover).data(episode.smallImage).size(256).allowHardware(false).build()
    SingletonImageLoader.get(this@cover).execute(request).image?.toBitmap()
}

private fun Context.button(action: String) = PendingIntent.getBroadcast(
    this, 0, Intent(this, AlertReceiver::class.java).setAction(action),
    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
)

/** Les boutons de la notification, sans ouvrir l'appli. L'épisode est celui qu'elle a annoncé, relu ici. */
class AlertReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as NozcastApplication
        val container = app.container
        val pending = goAsync()
        container.mainScope.launch {
            try {
                val news = container.news.current() ?: return@launch
                val episode = news.episodes.singleOrNull() ?: return@launch
                app.notifications.cancel(ID) // Android la laisse en place après un bouton
                when (intent.action) {
                    ACTION_LISTEN -> withPlayer(app) { it.playEpisode(episode) }
                    ACTION_QUEUE -> {
                        Toast.makeText(app, R.string.queue_added, Toast.LENGTH_SHORT).show()
                        // Enregistré d'abord sur le téléphone. L'envoi au serveur finit après, s'il est lent.
                        val adding = container.mainScope.launch { container.queue.add(news.server, episode) }
                        withTimeoutOrNull(8.seconds) { adding.join() }
                    }
                }
            } finally {
                pending.finish()
            }
        }
    }
}
