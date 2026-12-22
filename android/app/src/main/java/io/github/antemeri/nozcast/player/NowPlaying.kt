package io.github.antemeri.nozcast.player

import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
import android.os.Build

/** L'épisode que le lecteur a chargé. Le widget et la tuile le suivent sans se relier au service. */
data class NowPlaying(val title: String?, val podcast: String?, val playing: Boolean)

/** Ce que montre la tuile des réglages rapides. Sans titre, il n'y a rien à reprendre. */
internal data class TileLook(val on: Boolean, val title: String?)

/** [last] est le titre du dernier épisode à reprendre, montré tant que le lecteur n'a rien chargé. */
internal fun tileLook(now: NowPlaying?, last: String?) =
    TileLook(on = now?.playing == true, title = (if (now == null) last else now.title)?.takeIf { it.isNotBlank() })

/**
 * Depuis Android 12, un appui sur une tuile ne permet pas de lancer un service au premier plan : appli fermée, le son
 * s'arrête au bout d'une minute. Il faut alors une activité à l'écran. [importance] est celle qu'Android donne à l'appli.
 */
internal fun soundNeedsScreen(sdk: Int, playing: Boolean, importance: Int) =
    sdk >= Build.VERSION_CODES.S && !playing && importance > IMPORTANCE_FOREGROUND_SERVICE
