package io.github.antemeri.nozcast.player

/** Réglages du minuteur. Les heures sont en minutes depuis minuit : 22:00 = 1320. */
data class TimerSettings(
    /** Durée en minutes, ou null pour « fin de l'épisode ». */
    val minutes: Int? = 20,
    val auto: Boolean = true,
    val fromMinute: Int = 22 * 60,
    val toMinute: Int = 6 * 60,
    val shake: Boolean = true,
    /** Baisser le son pendant 30 s avant la pause. */
    val fade: Boolean = true,
    val rewind: Boolean = true,
) {
    /** Début compris, fin exclue. Deux heures égales couvrent toute la journée. */
    fun isInRange(minuteOfDay: Int): Boolean =
        if (fromMinute < toMinute) minuteOfDay in fromMinute until toMinute
        else minuteOfDay >= fromMinute || minuteOfDay < toMinute
}

/** [auto] : lancé tout seul par la plage horaire, et non à la main. */
sealed interface SleepTimerState {
    data object Off : SleepTimerState
    data class Countdown(val endsAtMs: Long, val auto: Boolean) : SleepTimerState
    data class EndOfEpisode(val auto: Boolean) : SleepTimerState
    data class Fading(val sinceMs: Long, val auto: Boolean) : SleepTimerState
}

/**
 * Les règles du minuteur de sommeil, sans rien d'Android : elles se testent sans téléphone.
 *
 * @param now horloge en millisecondes qui ne recule jamais (temps depuis l'allumage).
 * @param minuteOfDay heure affichée au téléphone, en minutes depuis minuit.
 */
class SleepTimerPolicy(private val now: () -> Long, private val minuteOfDay: () -> Int) {
    var state: SleepTimerState = SleepTimerState.Off
        private set

    /** Longueur d'une minute de minuteur. Raccourcie seulement pour les essais. */
    var minuteMs = 60_000L

    /** Fondu avant la pause. Mis à jour avant chaque [tick] : le réglage peut changer en route. */
    var fade = true

    /** Arrêté à la main : une simple reprise après un appel ne doit pas le relancer. */
    private var dismissed = false

    fun start(minutes: Int?, auto: Boolean = false) {
        dismissed = false
        state = if (minutes == null) SleepTimerState.EndOfEpisode(auto)
        else SleepTimerState.Countdown(now() + minutes * minuteMs, auto)
    }

    fun stop() {
        dismissed = true
        state = SleepTimerState.Off
    }

    /** Prolonge, et annule le fondu s'il a commencé. Sans effet en « fin de l'épisode ». */
    fun extend(minutes: Int) {
        val extra = minutes * minuteMs
        when (val current = state) {
            is SleepTimerState.Countdown ->
                state = current.copy(endsAtMs = maxOf(current.endsAtMs, now()) + extra)
            is SleepTimerState.Fading -> state = SleepTimerState.Countdown(now() + extra, current.auto)
            else -> Unit
        }
    }

    /** [byUser] : appui sur lecture. Faux pour une reprise toute seule, après un appel par exemple. */
    fun onPlaybackStarted(settings: TimerSettings, byUser: Boolean = true) {
        tick(running = false) // oublie un minuteur arrivé à échéance pendant la pause
        if (byUser) dismissed = false
        if (state != SleepTimerState.Off || dismissed) return
        if (settings.auto && settings.isInRange(minuteOfDay())) {
            start(settings.minutes, auto = true)
        }
    }

    /** Une pause pendant le fondu termine le minuteur ; sinon le compte à rebours continue. */
    fun onPlaybackSuspended() {
        if (state is SleepTimerState.Fading) state = SleepTimerState.Off
    }

    fun onEpisodeEnded() {
        if (state is SleepTimerState.EndOfEpisode) state = SleepTimerState.Off
    }

    /** Fait avancer le minuteur. Renvoie vrai quand il faut mettre la lecture en pause. */
    fun tick(running: Boolean): Boolean {
        when (val current = state) {
            is SleepTimerState.Countdown -> if (now() >= current.endsAtMs) {
                if (running && !fade) {
                    // Sans fondu : pause à l'échéance pile.
                    state = SleepTimerState.Off
                    return true
                }
                state = if (running) SleepTimerState.Fading(now(), current.auto) else SleepTimerState.Off
            }
            is SleepTimerState.Fading -> if (!running) {
                state = SleepTimerState.Off
            } else if (now() - current.sinceMs >= FADE_MS) {
                state = SleepTimerState.Off
                return true
            }
            else -> Unit
        }
        return false
    }

    /** Volume entre 0 et 1. Le carré suit mieux l'oreille qu'une baisse en ligne droite. */
    fun volume(): Float {
        val fading = state as? SleepTimerState.Fading ?: return 1f
        val left = (1f - (now() - fading.sinceMs) / FADE_MS.toFloat()).coerceIn(0f, 1f)
        return left * left
    }

    /** Secouer ne compte que pendant la dernière minute et le fondu. */
    fun listensToShake(settings: TimerSettings): Boolean = settings.shake && when (val current = state) {
        is SleepTimerState.Countdown -> current.endsAtMs - now() <= LAST_MINUTE_MS
        is SleepTimerState.Fading -> true
        else -> false
    }

    companion object {
        const val FADE_MS = 30_000L
        const val LAST_MINUTE_MS = 60_000L
        const val SHAKE_MINUTES = 10
    }
}
