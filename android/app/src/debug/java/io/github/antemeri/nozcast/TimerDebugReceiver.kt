package io.github.antemeri.nozcast

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Raccourcit les minuteurs pendant le développement, par exemple « 10 min » en 70 secondes :
 *
 *     adb shell am broadcast -n io.github.antemeri.nozcast/.TimerDebugReceiver --ei seconds 7
 *
 * « seconds » est la longueur d'une minute de minuteur. Tout redevient normal quand l'appli
 * redémarre. Ce fichier est dans « src/debug » : la version finale ne le contient pas.
 */
class TimerDebugReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val seconds = intent.getIntExtra("seconds", 60).coerceIn(1, 60)
        (context.applicationContext as NozcastApplication).container.sleepTimer.minuteMs = seconds * 1000L
    }
}
