package io.github.antemeri.nozcast.settings

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import io.github.antemeri.nozcast.player.TimerSettings

/** Garde les réglages du minuteur, dans le même fichier que la connexion. */
class TimerStore(context: Context, scope: CoroutineScope) {
    private val store = context.applicationContext.settings

    /** Null tant que le fichier n'est pas lu. */
    val state: StateFlow<TimerSettings?> = store.data.map(::read).stateIn(scope, SharingStarted.Eagerly, null)

    suspend fun current(): TimerSettings = state.filterNotNull().first()

    suspend fun update(change: (TimerSettings) -> TimerSettings) {
        store.edit {
            val new = change(read(it))
            it[MINUTES] = new.minutes ?: END_OF_EPISODE
            it[AUTO] = new.auto
            it[FROM] = new.fromMinute
            it[TO] = new.toMinute
            it[SHAKE] = new.shake
            it[FADE] = new.fade
            it[REWIND] = new.rewind
        }
    }

    private fun read(saved: Preferences): TimerSettings {
        val default = TimerSettings()
        return TimerSettings(
            minutes = (saved[MINUTES] ?: default.minutes).takeIf { it != END_OF_EPISODE },
            auto = saved[AUTO] ?: default.auto,
            fromMinute = saved[FROM] ?: default.fromMinute,
            toMinute = saved[TO] ?: default.toMinute,
            shake = saved[SHAKE] ?: default.shake,
            fade = saved[FADE] ?: default.fade,
            rewind = saved[REWIND] ?: default.rewind,
        )
    }

    private companion object {
        const val END_OF_EPISODE = 0
        val MINUTES = intPreferencesKey("timer_minutes")
        val AUTO = booleanPreferencesKey("timer_auto")
        val FROM = intPreferencesKey("timer_from")
        val TO = intPreferencesKey("timer_to")
        val SHAKE = booleanPreferencesKey("timer_shake")
        val FADE = booleanPreferencesKey("timer_fade")
        val REWIND = booleanPreferencesKey("timer_rewind")
    }
}
