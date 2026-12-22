package io.github.antemeri.nozcast.player

import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_CACHED
import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND
import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_SERVICE
import android.app.ActivityManager.RunningAppProcessInfo.IMPORTANCE_VISIBLE
import org.junit.Assert.assertEquals
import org.junit.Test

/** Ce que montre la tuile des réglages rapides, et comment elle lance le son. */
class TileLookTest {
    private val storm = NowPlaying("La tempête de jeudi", "L'Heure du Phare", playing = true)

    @Test
    fun itIsOnWhileTheSoundIsOn() {
        assertEquals(TileLook(on = true, title = "La tempête de jeudi"), tileLook(storm, last = null))
        assertEquals(TileLook(on = false, title = "La tempête de jeudi"), tileLook(storm.copy(playing = false), last = null))
    }

    @Test
    fun withNothingLoadedItOffersTheLastEpisode() {
        assertEquals(TileLook(on = false, title = "Brume sur la baie"), tileLook(null, last = "Brume sur la baie"))
        assertEquals("ce qui est chargé d'abord", TileLook(on = true, title = "La tempête de jeudi"), tileLook(storm, last = "Brume sur la baie"))
    }

    @Test
    fun withNothingToResumeItSaysSo() {
        assertEquals(TileLook(on = false, title = null), tileLook(null, last = null))
        assertEquals("un titre vide ne se montre pas", TileLook(on = true, title = null), tileLook(storm.copy(title = " "), last = null))
    }

    // Android 12 : sans cela, le son lancé appli fermée s'arrête au bout d'une minute.

    @Test
    fun withTheAppClosedTheSoundNeedsAScreenToStart() {
        assertEquals("appli fermée", true, soundNeedsScreen(sdk = 31, playing = false, importance = IMPORTANCE_SERVICE))
        assertEquals("oubliée en arrière-plan", true, soundNeedsScreen(sdk = 37, playing = false, importance = IMPORTANCE_CACHED))
        assertEquals("pas encore au premier plan", true, soundNeedsScreen(sdk = 34, playing = false, importance = IMPORTANCE_VISIBLE))
    }

    @Test
    fun withTheAppInFrontOrStillInTheForegroundItStartsInPlace() {
        assertEquals("ouverte sous le volet", false, soundNeedsScreen(sdk = 34, playing = false, importance = IMPORTANCE_FOREGROUND))
        assertEquals("en pause depuis peu", false, soundNeedsScreen(sdk = 34, playing = false, importance = IMPORTANCE_FOREGROUND_SERVICE))
    }

    @Test
    fun aPauseNeverNeedsAScreen() {
        assertEquals(false, soundNeedsScreen(sdk = 34, playing = true, importance = IMPORTANCE_SERVICE))
    }

    @Test
    fun beforeAndroid12NothingIsRefused() {
        assertEquals(false, soundNeedsScreen(sdk = 30, playing = false, importance = IMPORTANCE_CACHED))
    }
}
