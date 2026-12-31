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
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.startPosition

/**
 * Suit le lecteur et note la position : toutes les 3 s sur le téléphone, toutes les 15 s sur le
 * serveur, et tout de suite après une pause, un saut, un changement d'épisode ou la fin.
 *
 * @param onUnsent appelé quand une position n'a pas pu partir à l'arrêt de la lecture.
 * @param onFinished appelé quand un épisode compte comme écouté. Il peut rester une minute ou deux à entendre.
 * @param onLeft appelé quand un épisode écouté n'est plus lu.
 * @param rewindOnResume reculer un peu quand l'écoute reprend après une longue pause.
 * @param now horloge en millisecondes qui ne recule jamais (temps depuis l'allumage).
 */
@OptIn(UnstableApi::class)
class ProgressRecorder(
    private val player: Player,
    private val scope: CoroutineScope,
    private val progress: ProgressRepository,
    private val onUnsent: () -> Unit,
    private val onFinished: suspend (server: String, episodeId: Long) -> Unit,
    private val onLeft: suspend (server: String, episodeId: Long) -> Unit,
    private val autoCompletePercent: () -> Int = { AccountRepository.DEFAULT_AUTO_COMPLETE },
    private val rewindOnResume: () -> Boolean = { true },
    private val now: () -> Long = SystemClock::elapsedRealtime,
    private val serverOf: (MediaItem) -> String? = MediaItem::server,
    private val withServer: (MediaItem, String) -> MediaItem = { item, key -> item.withExtras { putString(KEY_SERVER, key) } },
) : Player.Listener {
    private var ticking: Job? = null

    /** Épisode réellement écouté. Un épisode seulement affiché ne doit rien enregistrer. */
    private var heard: String? = null

    private val end = EpisodeEnd()

    /** Épisode écouté que le lecteur tient encore. */
    private var leaving: MediaItem? = null

    /** Moment du dernier appui sur lecture. */
    private var resumedAt = 0L

    private val pause = LongPause(now)

    /**
     * Saut fait par cette classe : ce n'est ni un choix de l'utilisateur ni une écoute. Enregistré, il
     * passerait pour plus récent que ce qui a été écouté ailleurs, et l'effacerait.
     */
    private var jumping = false

    /**
     * Suit l'écoute faite ailleurs, dans l'interface web par exemple : un lecteur resté en pause
     * repartirait sinon de son ancienne position et écraserait la plus récente.
     */
    suspend fun follow(): Nothing = progress.received.collect { row ->
        val item = player.currentMediaItem ?: return@collect
        if (serverOf(item) != row.server || item.mediaId != row.episodeId.toString()) return@collect
        // Jamais de saut au milieu d'une écoute : seulement en pause, ou juste après la reprise.
        val justResumed = now() - resumedAt < FOLLOW_WITHIN_MS
        if (player.playWhenReady && !justResumed) return@collect
        val saved = startPosition(row, remote = null, fallbackMs = 0)
        // Le recul d'une longue pause se compte depuis cette écoute : maintenant, ou à la reprise.
        val position = if (player.playWhenReady && rewindOnResume()) rewound(saved, row.awayMs(), item.skipIntroMs) else saved
        pause.moved(row.awayMs())
        if (abs(position - player.currentPosition) < 2_000) return@collect
        jump(position)
    }

    private fun jump(positionMs: Long) {
        jumping = true
        player.seekTo(positionMs)
        jumping = false
    }

    /** Arrête la boucle d'enregistrement périodique quand le service se ferme. */
    fun stop() {
        ticking?.cancel()
        ticking = null
        leave()
    }

    /** Met à jour la clé serveur mémorisée si un rattachement se produit pendant la fin d'un épisode. */
    internal fun retagServer(from: String, to: String) {
        val held = leaving ?: return
        if (serverOf(held) == from) leaving = withServer(held, to)
    }

    override fun onIsPlayingChanged(isPlaying: Boolean) {
        ticking?.cancel()
        val item = player.currentMediaItem ?: return
        if (isPlaying) {
            heard = item.mediaId
            end.resumed()
            ticking = scope.launch {
                var ticks = 0
                while (true) {
                    delay(SAVE_EVERY)
                    save(maySkip = true)
                    // Dans une coroutine à part : un serveur lent ne doit pas retarder les notes locales.
                    if (++ticks % SAVES_PER_PUSH == 0) scope.launch { progress.tryPush() }
                }
            }
        } else if (item.mediaId == heard && !jumping) {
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
            resumedAt = now()
            resume()
            scope.launch { progress.trySync() }
        } else {
            pause.started()
        }
    }

    /** Un appel suspend la lecture sans appuyer sur pause, puis elle reprend toute seule. */
    override fun onPlaybackSuppressionReasonChanged(reason: Int) {
        if (reason != Player.PLAYBACK_SUPPRESSION_REASON_NONE) pause.started()
        else if (player.playWhenReady) resume()
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) = pause.forgotten()

    /** Recule un peu si la pause a été longue. Un épisode écouté n'a plus de fil à retrouver. */
    private fun resume() {
        val played = end.played // oublié dès que le son repart
        // Une fois les annonces en cours passées : le lecteur garderait celles du saut pour après, quand
        // [jumping] est déjà retombé.
        scope.launch(Dispatchers.Main) {
            val away = pause.ended()
            val item = player.currentMediaItem ?: return@launch
            if (item.mediaId == played || !rewindOnResume()) return@launch
            val position = player.currentPosition
            val target = rewound(position, away, item.skipIntroMs)
            if (target < position) jump(target)
        }
    }

    private fun finishCurrent() {
        val item = player.currentMediaItem ?: return
        if (item.mediaId != heard) return
        finish(item, player.currentPosition, duration(item))
        leave()
    }

    /** L'épisode écouté n'est plus lu. */
    private fun leave() {
        val item = leaving ?: return
        leaving = null
        val server = serverOf(item) ?: return
        val id = item.mediaId.toLongOrNull() ?: return
        scope.launch { onLeft(server, id) }
    }

    private fun finish(item: MediaItem, positionMs: Long, durationMs: Long) {
        end.reached(item.mediaId)
        leaving = item
        save(item, positionMs, durationMs, played = true)
        val server = serverOf(item) ?: return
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
        if (jumping) return
        val old = oldPosition.mediaItem
        val new = newPosition.mediaItem
        if (old != null && old.mediaId != new?.mediaId) {
            if (old.mediaId != heard) return leave()
            if (reason == Player.DISCONTINUITY_REASON_AUTO_TRANSITION) {
                // La file enchaîne : le son continue, sur un autre épisode.
                finish(old, oldPosition.positionMs, oldPosition.positionMs)
                heard = new?.mediaId
            } else if (old.mediaId == end.played) {
                // Écouté, puis quitté dans ses dernières minutes : il reste écouté.
                heard = null
                push()
            } else {
                heard = null
                save(old, oldPosition.positionMs, old.durationMs, played = false)
                push()
            }
            leave()
        } else if (new != null && reason == Player.DISCONTINUITY_REASON_SEEK) {
            heard = new.mediaId
            end.restarted()
            leaving = null
            pause.moved()
            save(new, newPosition.positionMs, duration(new), played = false)
            if (!player.isPlaying) push()
        }
    }

    /** @param maySkip faux quand l'utilisateur vient de mettre en pause : ce n'est pas le moment de sauter la fin. */
    private fun save(maySkip: Boolean = false) {
        val item = player.currentMediaItem ?: return
        val pos = player.currentPosition
        val dur = duration(item)
        val outro = if (maySkip) item.skipOutroMs else 0
        when (end.at(item.mediaId, pos, dur, item.skipIntroMs, outro, autoCompletePercent())) {
            EpisodeEnd.Step.Listening -> save(item, pos, dur, played = item.mediaId == end.played)
            EpisodeEnd.Step.Played -> finish(item, pos, dur)
            EpisodeEnd.Step.SkipOutro -> {
                finish(item, dur, dur)
                // Au bout du même épisode, et non au suivant : le lecteur finit comme d'habitude, avec le minuteur
                // « fin de l'épisode », la reprise du suivant là où il en était et l'arrêt s'il n'y en a pas.
                jump(dur)
            }
        }
    }

    private fun save(item: MediaItem, positionMs: Long, durationMs: Long, played: Boolean) {
        val server = serverOf(item) ?: return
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

/**
 * Départ de l'épisode suivant, préparé d'avance, quand sa position est relue : un début saute encore l'intro,
 * et un épisode laissé depuis [awayMs] recule un peu.
 */
internal fun nextStart(local: LocalProgress?, preparedMs: Long, durationMs: Long, skipIntroMs: Long, awayMs: Long = 0): Long {
    if (local == null) return preparedMs
    val saved = startPosition(local, remote = null, fallbackMs = 0)
    return rewound(applyIntroSkip(saved, durationMs, skipIntroMs), awayMs, skipIntroMs)
}

/** Vrai quand la lecture atteint la zone de fin à sauter (skip outro) pour ce podcast. */
internal fun shouldSkipOutro(positionMs: Long, durationMs: Long, skipIntroMs: Long, skipOutroMs: Long): Boolean {
    if (skipOutroMs <= 0L) return false
    if (durationMs <= skipIntroMs + skipOutroMs + 5_000L) return false
    return positionMs >= durationMs - skipOutroMs
}
