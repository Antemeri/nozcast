package io.github.antemeri.nozcast.player

import android.os.SystemClock
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import kotlin.math.abs
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.startPosition

/**
 * Suit le lecteur et note la position : toutes les 3 s sur le téléphone, toutes les 15 s sur le
 * serveur, et tout de suite après une pause, un saut, un changement d'épisode ou la fin.
 *
 * @param onUnsent appelé quand une position n'a pas pu partir à l'arrêt de la lecture.
 * @param onFinished appelé quand un épisode a été écouté jusqu'au bout.
 */
@OptIn(UnstableApi::class)
class ProgressRecorder(
    private val player: Player,
    private val scope: CoroutineScope,
    private val progress: ProgressRepository,
    private val onUnsent: () -> Unit,
    private val onFinished: suspend (server: String, episodeId: Long) -> Unit,
    private val autoCompletePercent: () -> Int = { AccountRepository.DEFAULT_AUTO_COMPLETE },
) : Player.Listener {
    private var ticking: Job? = null

    /** Épisode réellement écouté. Un épisode seulement affiché ne doit rien enregistrer. */
    private var heard: String? = null

    /** Épisode écouté jusqu'au bout, encore affiché par le lecteur. */
    private var finished: String? = null

    /** Moment du dernier appui sur lecture. */
    private var resumedAt = 0L

    /** Saut demandé par [follow] : ce n'est pas une écoute, il ne doit pas être enregistré. */
    private var following = false

    /**
     * Suit l'écoute faite ailleurs, dans l'interface web par exemple : un lecteur resté en pause
     * repartirait sinon de son ancienne position et écraserait la plus récente.
     */
    suspend fun follow(): Nothing = progress.received.collect { row ->
        val item = player.currentMediaItem ?: return@collect
        if (item.server != row.server || item.mediaId != row.episodeId.toString()) return@collect
        // Jamais de saut au milieu d'une écoute : seulement en pause, ou juste après la reprise.
        val justResumed = SystemClock.elapsedRealtime() - resumedAt < FOLLOW_WITHIN_MS
        if (player.playWhenReady && !justResumed) return@collect
        val position = startPosition(row, remote = null, fallbackMs = 0)
        if (abs(position - player.currentPosition) < 2_000) return@collect
        following = true
        player.seekTo(position)
        following = false
    }

    /** Arrête la boucle d'enregistrement périodique quand le service se ferme. */
    fun stop() {
        ticking?.cancel()
        ticking = null
    }

    override fun onIsPlayingChanged(isPlaying: Boolean) {
        ticking?.cancel()
        val item = player.currentMediaItem ?: return
        if (isPlaying) {
            heard = item.mediaId
            finished = null
            ticking = scope.launch {
                var ticks = 0
                while (true) {
                    delay(SAVE_EVERY)
                    save()
                    // Dans une coroutine à part : un serveur lent ne doit pas retarder les notes locales.
                    if (++ticks % SAVES_PER_PUSH == 0) scope.launch { progress.tryPush() }
                }
            }
        } else if (item.mediaId == heard) {
            save()
            push()
        }
    }

    override fun onPlaybackStateChanged(playbackState: Int) {
        if (playbackState == Player.STATE_ENDED) finishCurrent()
    }

    /** Minuteur « fin de l'épisode » : le lecteur s'arrête au bout, alors qu'un autre suit. */
    override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
        if (reason == Player.PLAY_WHEN_READY_CHANGE_REASON_END_OF_MEDIA_ITEM) finishCurrent()
        if (playWhenReady) {
            resumedAt = SystemClock.elapsedRealtime()
            scope.launch { progress.trySync() }
        }
    }

    private fun finishCurrent() {
        val item = player.currentMediaItem ?: return
        if (item.mediaId == heard) finish(item, player.currentPosition, duration(item))
    }

    private fun finish(item: MediaItem, positionMs: Long, durationMs: Long) {
        finished = item.mediaId
        save(item, positionMs, durationMs, played = true)
        val server = item.server ?: return
        val id = item.mediaId.toLongOrNull() ?: return
        scope.launch {
            if (!progress.tryPush()) onUnsent()
            onFinished(server, id)
        }
    }

    override fun onPositionDiscontinuity(
        oldPosition: Player.PositionInfo,
        newPosition: Player.PositionInfo,
        reason: Int,
    ) {
        if (following) return
        val old = oldPosition.mediaItem
        val new = newPosition.mediaItem
        if (old != null && old.mediaId != new?.mediaId) {
            if (old.mediaId != heard) return
            if (reason == Player.DISCONTINUITY_REASON_AUTO_TRANSITION) {
                // La file enchaîne : le son continue, sur un autre épisode.
                finish(old, oldPosition.positionMs, oldPosition.positionMs)
                heard = new?.mediaId
            } else {
                heard = null
                save(old, oldPosition.positionMs, old.durationMs, played = false)
                push()
            }
        } else if (new != null && reason == Player.DISCONTINUITY_REASON_SEEK) {
            heard = new.mediaId
            finished = null
            save(new, newPosition.positionMs, duration(new), played = false)
            if (!player.isPlaying) push()
        }
    }

    private fun save() {
        val item = player.currentMediaItem ?: return
        val pos = player.currentPosition
        val dur = duration(item)
        if (item.mediaId != finished && shouldSkipOutro(pos, dur, item.skipIntroMs, item.skipOutroMs)) {
            finish(item, dur, dur)
            if (player.hasNextMediaItem()) {
                player.seekToNextMediaItem()
            } else {
                player.pause()
                player.seekTo(dur)
            }
            return
        }
        if (item.mediaId != finished && AccountRepository.shouldAutoComplete(pos, dur, autoCompletePercent())) {
            finish(item, pos, dur)
            return
        }
        save(item, pos, dur, played = item.mediaId == finished)
    }

    private fun save(item: MediaItem, positionMs: Long, durationMs: Long, played: Boolean) {
        val server = item.server ?: return
        val id = item.mediaId.toLongOrNull() ?: return
        scope.launch { progress.save(server, id, positionMs, durationMs, played) }
    }

    private fun push() {
        scope.launch { if (!progress.tryPush()) onUnsent() }
    }

    /** Durée mesurée dans le fichier, ou celle annoncée par le flux si elle n'est pas encore connue. */
    private fun duration(item: MediaItem) =
        player.duration.takeIf { it != C.TIME_UNSET } ?: item.durationMs

    private companion object {
        val SAVE_EVERY = 3.seconds
        const val SAVES_PER_PUSH = 5
        const val FOLLOW_WITHIN_MS = 5_000L
    }
}

/** Applique le saut d'intro sur un épisode qui démarre à 0 s (sauf si l'intro dépasse la durée). */
internal fun applyIntroSkip(startMs: Long, durationMs: Long, skipIntroMs: Long): Long {
    if (startMs > 0L || skipIntroMs <= 0L) return startMs
    if (durationMs > 0L && skipIntroMs >= durationMs - 5_000L) return startMs
    return skipIntroMs
}

/** Vrai quand la lecture atteint la zone de fin à sauter (skip outro) pour ce podcast. */
internal fun shouldSkipOutro(positionMs: Long, durationMs: Long, skipIntroMs: Long, skipOutroMs: Long): Boolean {
    if (skipOutroMs <= 0L) return false
    if (durationMs <= skipIntroMs + skipOutroMs + 5_000L) return false
    return positionMs >= durationMs - skipOutroMs
}
