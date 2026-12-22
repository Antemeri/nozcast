package io.github.antemeri.nozcast.player

import android.os.Bundle
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.lang.reflect.Proxy

/** Un endroit choisi avant que l'épisode ne soit chargé : le lecteur refuse d'y aller tant qu'il n'est pas prêt. */
class PendingSeekTest {
    private var item: MediaItem? = item(1)
    private var seekable = false
    private val seeks = mutableListOf<Long>()
    private val listeners = mutableListOf<Player.Listener>()

    /** Le lecteur, réduit à ce qui sert ici. Comme le vrai, il laisse tomber un saut qu'il ne permet pas encore. */
    private val player = Proxy.newProxyInstance(Player::class.java.classLoader, arrayOf(Player::class.java)) { _, method, args ->
        when (method.name) {
            "getCurrentMediaItem" -> item
            "isCommandAvailable" -> seekable && args[0] == Player.COMMAND_SEEK_IN_CURRENT_MEDIA_ITEM
            "seekTo" -> if (seekable) seeks += args[0] as Long else Unit
            "addListener" -> listeners += args[0] as Player.Listener
            "removeListener" -> listeners -= args[0] as Player.Listener
            else -> error("Appel inattendu : ${method.name}")
        }.let { if (method.returnType == Void.TYPE) null else it }
    } as Player

    private val pending = PendingSeek()

    private fun item(id: Long) = MediaItem.Builder().setMediaId(id.toString()).build()

    private fun state(state: Int) {
        seekable = state == Player.STATE_READY
        listeners.toList().forEach { it.onPlaybackStateChanged(state) }
    }

    @Test
    fun aReadyEpisodeMovesAtOnce() {
        seekable = true
        pending.seek(player, 60_000)
        assertEquals(listOf(60_000L), seeks)
        assertNull(pending.targetMs)
    }

    @Test
    fun anEpisodeStillLoadingMovesOnceReady() {
        pending.seek(player, 60_000)
        state(Player.STATE_BUFFERING)
        assertEquals(emptyList<Long>(), seeks)
        assertEquals("déjà affiché", 60_000L, pending.targetMs)
        state(Player.STATE_READY)
        state(Player.STATE_BUFFERING)
        state(Player.STATE_READY)
        assertEquals("une seule fois", listOf(60_000L), seeks)
        assertNull(pending.targetMs)
        assertTrue(listeners.isEmpty())
    }

    @Test
    fun theLastPlaceChosenWins() {
        pending.seek(player, 60_000)
        pending.seek(player, 90_000)
        state(Player.STATE_READY)
        assertEquals(listOf(90_000L), seeks)
    }

    @Test
    fun anotherEpisodeForgetsIt() {
        pending.seek(player, 60_000)
        item = item(2)
        listeners.toList().forEach { it.onMediaItemTransition(item, Player.MEDIA_ITEM_TRANSITION_REASON_PLAYLIST_CHANGED) }
        assertNull(pending.targetMs)
        state(Player.STATE_READY)
        assertEquals(emptyList<Long>(), seeks)
    }

    @Test
    fun theSameEpisodeCompletedByTheServiceKeepsIt() {
        pending.seek(player, 60_000)
        item = item(1)
        listeners.toList().forEach { it.onMediaItemTransition(item, Player.MEDIA_ITEM_TRANSITION_REASON_PLAYLIST_CHANGED) }
        state(Player.STATE_READY)
        assertEquals(listOf(60_000L), seeks)
    }

    @Test
    fun anErrorForgetsIt() {
        pending.seek(player, 60_000)
        // L'heure est donnée : la lire demanderait un vrai Android.
        val error = object : PlaybackException("coupure", null, ERROR_CODE_UNSPECIFIED, Bundle.EMPTY, 0) {}
        listeners.toList().forEach { it.onPlayerError(error) }
        assertNull(pending.targetMs)
        state(Player.STATE_READY)
        assertEquals(emptyList<Long>(), seeks)
    }

    @Test
    fun aCancelForgetsIt() {
        pending.seek(player, 60_000)
        pending.cancel()
        assertNull(pending.targetMs)
        state(Player.STATE_READY)
        assertEquals(emptyList<Long>(), seeks)
    }

    @Test
    fun anEpisodeJustAskedForDoesNotTrustThePreviousOne() {
        seekable = true // le précédent est encore là
        pending.seek(player, 60_000, loading = true)
        assertEquals(emptyList<Long>(), seeks)
        state(Player.STATE_READY)
        assertEquals(listOf(60_000L), seeks)
    }
}
