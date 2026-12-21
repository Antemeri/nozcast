package io.github.antemeri.nozcast.ui.screens.stats

import androidx.annotation.StringRes
import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.api.ListeningStats
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.ui.container

enum class StatsPeriod(val api: String, @StringRes val label: Int) {
    Days7("7d", R.string.stats_period_7d),
    Days30("30d", R.string.stats_period_30d),
    Year("year", R.string.stats_period_year),
    All("all", R.string.stats_period_all),
}

@Immutable
data class StatsUiState(
    val period: StatsPeriod = StatsPeriod.Days30,
    val stats: ListeningStats? = null,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: LoadError? = null,
)

class StatsViewModel(private val repository: PodcastRepository) : ViewModel() {
    private val _state = MutableStateFlow(StatsUiState())
    val state = _state.asStateFlow()

    private var job: Job? = null

    init {
        load(refreshing = false)
    }

    fun choose(period: StatsPeriod) {
        if (period == _state.value.period) return
        _state.update { it.copy(period = period) }
        load(refreshing = false)
    }

    fun refresh() = load(refreshing = true)

    private fun load(refreshing: Boolean) {
        job?.cancel()
        _state.update { it.copy(loading = !refreshing, refreshing = refreshing, error = null) }
        job = viewModelScope.launch {
            val period = _state.value.period.api
            val data = loading(onError = { err ->
                _state.update { it.copy(loading = false, refreshing = false, error = err) }
            }) { repository.stats(period) } ?: return@launch
            _state.update { it.copy(stats = data, loading = false, refreshing = false) }
        }
    }

    companion object {
        val Factory = viewModelFactory {
            initializer { container().run { StatsViewModel(podcasts) } }
        }
    }
}
