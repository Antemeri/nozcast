package io.github.antemeri.nozcast.player

import android.content.Context
import android.os.SystemClock
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import java.util.Calendar
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.settings.TimerStore

/** Ce que les écrans montrent d'un minuteur en marche. */
data class TimerStatus(
    val remainingSeconds: Int,
    /** Heure d'arrêt prévue, en millisecondes depuis 1970. */
    val endsAtMs: Long,
    val auto: Boolean,
    val fading: Boolean,
    val endOfEpisode: Boolean,
)

/**
 * Le minuteur de sommeil. Il applique les règles de [SleepTimerPolicy] au lecteur du service :
 * il vit donc avec la lecture, écran éteint ou appli fermée. Tout se passe sur le fil principal.
 */
@OptIn(UnstableApi::class)
class SleepTimer(
    context: Context,
    private val store: TimerStore,
    private val scope: CoroutineScope,
) {
    private val policy = SleepTimerPolicy(SystemClock::elapsedRealtime, ::minuteOfDay)

    /** Pour les essais : voir TimerDebugReceiver, absent de la version finale. */
    var minuteMs by policy::minuteMs

    private val shake = ShakeSensor(context) { extend(SleepTimerPolicy.SHAKE_MINUTES) }
    private val _status = MutableStateFlow<TimerStatus?>(null)

    /** Null quand aucun minuteur ne tourne. */
    val status = _status.asStateFlow()

    private var player: ExoPlayer? = null
    private var ticking: Job? = null

    /** État déjà publié : l'heure d'arrêt n'est recalculée que s'il change. */
    private var shown: SleepTimerState? = null

    fun attach(player: ExoPlayer) {
        this.player = player
        player.addListener(listener)
    }

    fun detach() {
        player?.removeListener(listener)
        player = null
        policy.stop()
        refresh()
    }

    /** Lance le minuteur, ou le relance avec une autre durée. Null : fin de l'épisode. */
    fun start(minutes: Int?) {
        policy.start(minutes)
        refresh()
    }

    fun extend(minutes: Int) {
        policy.extend(minutes)
        refresh()
    }

    fun stop() {
        policy.stop()
        refresh()
    }

    private val listener = object : Player.Listener {
        private var idle = true

        override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
            when {
                playWhenReady -> started()
                reason == Player.PLAY_WHEN_READY_CHANGE_REASON_END_OF_MEDIA_ITEM -> ended()
                else -> suspended()
            }
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            if (mediaItem == null || player?.playWhenReady != true) return
            // La file a enchaîné toute seule : ce n'est pas un appui sur lecture.
            started(byUser = reason != Player.MEDIA_ITEM_TRANSITION_REASON_AUTO)
        }

        /** Un appel suspend la lecture sans appuyer sur pause, puis elle reprend toute seule. */
        override fun onPlaybackSuppressionReasonChanged(reason: Int) {
            if (reason != Player.PLAYBACK_SUPPRESSION_REASON_NONE) suspended()
            else if (player?.playWhenReady == true) started(byUser = false)
        }

        /** Réécoute d'un épisode terminé, ou nouvel essai après une erreur. */
        override fun onPlaybackStateChanged(playbackState: Int) {
            val wasIdle = idle
            idle = playbackState == Player.STATE_IDLE || playbackState == Player.STATE_ENDED
            if (playbackState == Player.STATE_ENDED) ended()
            else if (wasIdle && !idle && player?.playWhenReady == true) started()
        }
    }

    private fun started(byUser: Boolean = true) {
        scope.launch {
            val settings = store.current() // après un démarrage à froid, le fichier n'est pas encore lu
            if (player?.playWhenReady != true) return@launch
            policy.onPlaybackStarted(settings, byUser)
            refresh()
        }
    }

    private fun ended() {
        policy.onEpisodeEnded()
        refresh()
    }

    private fun suspended() {
        policy.onPlaybackSuspended()
        refresh()
    }

    /** Applique l'état tout de suite, puis à intervalles réguliers tant qu'il y a quelque chose à suivre. */
    private fun refresh() {
        ticking?.cancel()
        ticking = scope.launch {
            while (true) {
                val player = player
                val running = player != null && player.isRunning
                policy.fade = store.state.value?.fade != false
                if (policy.tick(running) && player != null) fallAsleep(player)
                val settled = player == null || applyVolume(player)
                // « Fin de l'épisode » : ne pas enchaîner sur le suivant de la file.
                player?.pauseAtEndOfMediaItems = policy.state is SleepTimerState.EndOfEpisode
                shake.listening = running && policy.listensToShake(store.state.value ?: TimerSettings())
                publish()
                if (policy.state == SleepTimerState.Off && settled) break
                delay(if (settled) 1_000 else VOLUME_STEP_MS)
            }
        }
    }

    /** Pause, puis recul immédiat : la position est enregistrée, et la reprise de demain sera la bonne. */
    private fun fallAsleep(player: Player) {
        player.pause()
        if (store.state.value?.rewind != false) {
            player.seekTo((player.currentPosition - REWIND_MS).coerceAtLeast(0))
        }
    }

    /** Renvoie vrai quand le volume est normal et n'a plus à bouger. */
    private fun applyVolume(player: Player): Boolean {
        if (policy.state is SleepTimerState.Fading) {
            player.volume = policy.volume()
            return false
        }
        if (player.volume >= 1f) return true
        // Après une secousse, le son revient en une seconde, sans sursaut.
        player.volume = if (player.isRunning) (player.volume + 0.1f).coerceAtMost(1f) else 1f
        return player.volume >= 1f
    }

    private fun publish() {
        val state = policy.state
        val remainingMs = when (state) {
            SleepTimerState.Off -> null
            is SleepTimerState.Countdown -> (state.endsAtMs - SystemClock.elapsedRealtime()).coerceAtLeast(0)
            is SleepTimerState.EndOfEpisode -> player?.remainingMs() ?: 0
            is SleepTimerState.Fading -> 0
        }
        val known = _status.value?.endsAtMs?.takeIf { state is SleepTimerState.Countdown && state == shown }
        shown = state
        _status.value = remainingMs?.let {
            TimerStatus(
                remainingSeconds = ((it + 999) / 1000).toInt(),
                endsAtMs = known ?: (System.currentTimeMillis() + it),
                auto = when (state) {
                    SleepTimerState.Off -> false
                    is SleepTimerState.Countdown -> state.auto
                    is SleepTimerState.EndOfEpisode -> state.auto
                    is SleepTimerState.Fading -> state.auto
                },
                fading = state is SleepTimerState.Fading,
                endOfEpisode = state is SleepTimerState.EndOfEpisode,
            )
        }
    }

    private companion object {
        const val VOLUME_STEP_MS = 100L
        const val REWIND_MS = 30_000L
    }
}

/** La lecture avance, ou attend seulement le réseau. Faux en pause, pendant un appel et à la fin. */
private val Player.isRunning
    get() = playWhenReady &&
        playbackSuppressionReason == Player.PLAYBACK_SUPPRESSION_REASON_NONE &&
        (playbackState == Player.STATE_READY || playbackState == Player.STATE_BUFFERING)

/** Temps réel avant la fin de l'épisode, vitesse comprise. */
private fun Player.remainingMs(): Long {
    val total = duration.takeIf { it != C.TIME_UNSET } ?: currentMediaItem?.durationMs ?: return 0
    return ((total - currentPosition).coerceAtLeast(0) / playbackParameters.speed).toLong()
}

private fun minuteOfDay(): Int =
    Calendar.getInstance().run { get(Calendar.HOUR_OF_DAY) * 60 + get(Calendar.MINUTE) }
