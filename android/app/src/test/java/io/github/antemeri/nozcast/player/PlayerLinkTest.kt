package io.github.antemeri.nozcast.player

import android.os.Bundle
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.lang.reflect.Proxy

/** Un appui sur la tuile ou le widget attend le son, et rien de plus : la tuile garde l'écran pendant ce temps. */
class PlayerLinkTest {
    private var playing = false
    private var wanted = true
    private var item: MediaItem? = null
    private var error: PlaybackException? = null
    private val storm = MediaItem.Builder().setMediaId("1").build()
    private val listeners = mutableListOf<Player.Listener>()

    /** Le lecteur, réduit à ce qui sert ici. */
    private val player = Proxy.newProxyInstance(Player::class.java.classLoader, arrayOf(Player::class.java)) { _, method, args ->
        when (method.name) {
            "isPlaying" -> playing
            "getPlayWhenReady" -> wanted
            "getCurrentMediaItem" -> item
            "getPlayerError" -> error
            "addListener" -> listeners += args[0] as Player.Listener
            "removeListener" -> listeners -= args[0] as Player.Listener
            else -> error("Appel inattendu : ${method.name}")
        }.let { if (method.returnType == Void.TYPE) null else it }
    } as Player

    private fun waiting(): Job = CoroutineScope(Dispatchers.Unconfined).launch { player.awaitSound() }

    /** Comme Media3 : il prévient une fois que tout a changé. */
    private fun changed() = listeners.toList().forEach { listener ->
        listener.onPlayWhenReadyChanged(wanted, Player.PLAY_WHEN_READY_CHANGE_REASON_USER_REQUEST)
        listener.onIsPlayingChanged(playing)
        error?.let(listener::onPlayerError)
    }

    @Test
    fun aSoundAlreadyThereIsNotWaitedFor() {
        playing = true
        assertTrue(waiting().isCompleted)
    }

    @Test
    fun itWaitsUntilTheSoundStarts() {
        val job = waiting()
        wanted = false // Media3 retrouve d'abord l'épisode : rien n'est encore chargé, ni demandé
        changed()
        assertFalse("rien de chargé : l'épisode arrive", job.isCompleted)
        item = storm
        wanted = true
        changed()
        assertFalse("il charge", job.isCompleted)
        playing = true
        changed()
        assertTrue(job.isCompleted)
        assertTrue("plus rien n'écoute", listeners.isEmpty())
    }

    @Test
    fun anErrorEndsTheWait() {
        val job = waiting()
        error = object : PlaybackException("hors ligne", null, ERROR_CODE_IO_NETWORK_CONNECTION_FAILED, Bundle(), 0) {}
        changed()
        assertTrue(job.isCompleted)
    }

    @Test
    fun aRefusalEndsTheWait() {
        val job = waiting()
        item = storm
        wanted = false // un appel en cours : Android refuse le son
        changed()
        assertTrue(job.isCompleted)
    }
}
