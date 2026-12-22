package io.github.antemeri.nozcast.tile

import android.app.Activity
import android.os.Bundle
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.player.togglePlaying
import io.github.antemeri.nozcast.player.withPlayer
import kotlinx.coroutines.launch

/**
 * Passage invisible entre la tuile et le lecteur, voir [soundNeedsScreen][io.github.antemeri.nozcast.player.soundNeedsScreen].
 * Elle met l'appli à l'écran le temps que le son démarre, puis s'efface.
 */
class StartSoundActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState != null) return finish() // téléphone tourné entre-temps : le son est déjà demandé
        window.attributes = window.attributes.apply { alpha = 0f } // ne change même pas la couleur des barres d'Android
        val app = application as NozcastApplication
        // La portée de l'appli : le son démarre même si l'on touche l'écran avant.
        app.container.mainScope.launch {
            withPlayer(app) { it.togglePlaying() }
            finish()
        }
    }

    /** Un appui rend tout de suite l'écran à ce qui est dessous. */
    override fun onUserInteraction() = finish()
}
