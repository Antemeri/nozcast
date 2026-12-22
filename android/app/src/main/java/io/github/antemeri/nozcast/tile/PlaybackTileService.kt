package io.github.antemeri.nozcast.tile

import android.annotation.SuppressLint
import android.app.Activity
import android.app.ActivityManager
import android.app.PendingIntent
import android.content.Intent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.player.TileLook
import io.github.antemeri.nozcast.player.soundNeedsScreen
import io.github.antemeri.nozcast.player.tileLook
import io.github.antemeri.nozcast.player.togglePlaying
import io.github.antemeri.nozcast.player.withPlayer
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

/** Tuile des réglages rapides : lecture et pause sans ouvrir l'appli, comme le widget. */
class PlaybackTileService : TileService() {
    private val app get() = application as NozcastApplication
    private var watching: Job? = null

    /** La tuile devient visible : elle suit le lecteur, d'où que vienne le changement. */
    override fun onStartListening() {
        val container = app.container
        watching?.cancel()
        watching = container.mainScope.launch {
            container.nowPlaying.collectLatest { now ->
                show(tileLook(now, last = if (now == null) container.finder.last()?.title else null))
            }
        }
    }

    override fun onStopListening() {
        watching?.cancel()
    }

    override fun onClick() {
        val container = app.container
        // La portée de l'appli : le volet se referme souvent avant que le son ne démarre.
        container.mainScope.launch {
            val now = container.nowPlaying.value
            val self = ActivityManager.RunningAppProcessInfo().also(ActivityManager::getMyMemoryState)
            when {
                now == null && container.finder.last() == null -> open(MainActivity::class.java)
                soundNeedsScreen(Build.VERSION.SDK_INT, now?.playing == true, self.importance) -> open(StartSoundActivity::class.java)
                else -> withPlayer(app) { it.togglePlaying() }
            }
        }
    }

    private fun show(look: TileLook) {
        val tile = qsTile ?: return // déjà cachée
        tile.state = if (look.on) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) tile.subtitle = look.title ?: getString(R.string.resume_nothing)
        tile.updateTile()
    }

    @SuppressLint("StartActivityAndCollapseDeprecated") // refusée depuis Android 14, seule façon avant : lint ne voit pas le test
    private fun open(screen: Class<out Activity>) {
        val open = Intent(this, screen).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_IMMUTABLE))
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(open)
        }
    }
}
