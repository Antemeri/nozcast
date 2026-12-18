package io.github.antemeri.nozcast.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.player.SleepTimer
import io.github.antemeri.nozcast.player.TimerSettings
import io.github.antemeri.nozcast.player.TimerStatus
import io.github.antemeri.nozcast.settings.TimerStore
import io.github.antemeri.nozcast.ui.model.TimerDuration
import io.github.antemeri.nozcast.ui.model.TimerOption
import io.github.antemeri.nozcast.ui.model.TimerUiState
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** Relie l'écran du minuteur au vrai minuteur, qui vit dans le service de lecture. */
class TimerViewModel(private val timer: SleepTimer, private val store: TimerStore) : ViewModel() {
    val state: StateFlow<TimerUiState> = combine(timer.status, store.state) { status, settings ->
        uiState(status, settings ?: TimerSettings())
    }.stateIn(viewModelScope, SharingStarted.Eagerly, uiState(null, TimerSettings()))

    fun start() = timer.start(state.value.duration.minutes)

    /** Lance le minuteur, et retient la durée pour les prochaines fois. */
    fun choose(duration: TimerDuration) {
        timer.start(duration.minutes)
        save { it.copy(minutes = duration.minutes) }
    }

    /** Retient la durée pour les prochaines fois, sans lancer le minuteur (réglages). */
    fun setDuration(duration: TimerDuration) = save { it.copy(minutes = duration.minutes) }

    fun extend() = timer.extend(EXTEND_MINUTES)

    fun stop() = timer.stop()

    fun toggleOption(option: TimerOption) {
        save {
            when (option) {
                TimerOption.Auto -> it.copy(auto = !it.auto)
                TimerOption.Shake -> it.copy(shake = !it.shake)
                TimerOption.Fade -> it.copy(fade = !it.fade)
                TimerOption.Rewind -> it.copy(rewind = !it.rewind)
            }
        }
    }

    fun setFrom(minuteOfDay: Int) = save { it.copy(fromMinute = minuteOfDay) }

    fun setTo(minuteOfDay: Int) = save { it.copy(toMinute = minuteOfDay) }

    private fun save(change: (TimerSettings) -> TimerSettings) {
        viewModelScope.launch { store.update(change) }
    }

    companion object {
        private const val EXTEND_MINUTES = 5

        val Factory = viewModelFactory {
            initializer { container().run { TimerViewModel(sleepTimer, timerStore) } }
        }
    }
}

private fun uiState(status: TimerStatus?, settings: TimerSettings) = TimerUiState(
    remainingSeconds = status?.remainingSeconds,
    endsAt = status?.let { SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(it.endsAtMs)) }.orEmpty(),
    auto = status?.auto == true,
    fading = status?.fading == true,
    endOfEpisode = status?.endOfEpisode == true,
    duration = TimerDuration.entries.firstOrNull { it.minutes == settings.minutes } ?: TimerDuration.Min20,
    options = buildSet {
        if (settings.auto) add(TimerOption.Auto)
        if (settings.shake) add(TimerOption.Shake)
        if (settings.fade) add(TimerOption.Fade)
        if (settings.rewind) add(TimerOption.Rewind)
    },
    fromMinute = settings.fromMinute,
    toMinute = settings.toMinute,
)
