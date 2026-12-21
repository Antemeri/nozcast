package io.github.antemeri.nozcast.ui.screens.stats

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import kotlin.math.roundToInt
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.ListeningStats
import io.github.antemeri.nozcast.data.api.StatsPodcast
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.durationText
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

@Composable
fun StatsScreen(
    state: StatsUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChoosePeriod: (StatsPeriod) -> Unit,
    onRefresh: () -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val scroll = rememberScrollState()
    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(scroll)
                .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                .statusBarsPadding()
                .padding(contentPadding)
                .padding(horizontal = 18.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            ActionIcon(
                R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                Modifier.offset(x = (-12).dp),
            )
            Text(
                stringResource(R.string.stats_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.headlineMedium,
            )
            Row(
                Modifier.horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                StatsPeriod.entries.forEach { period ->
                    NozcastChip(
                        label = stringResource(period.label),
                        selected = period == state.period,
                        onClick = { onChoosePeriod(period) },
                    )
                }
            }
            when {
                state.error != null && state.stats == null -> ErrorPanel(state.error, onRefresh, onOpenSettings)
                state.loading && state.stats == null -> LoadingPanel()
                state.stats != null -> StatsContent(state.stats, onOpenPodcast)
            }
        }
        StatusBarScrim(visible = scroll.canScrollBackward)
    }
}

@Composable
private fun StatsContent(stats: ListeningStats, onOpenPodcast: (Long) -> Unit) {
    val listenedLabel = formatDurationOrZero(stats.listenedSeconds)
    val avgLabel = formatDurationOrZero(stats.avgActiveDaySeconds)
    val streakLabel = pluralStringResource(R.plurals.stats_days, stats.currentStreakDays, stats.currentStreakDays)
    val bestLabel = pluralStringResource(R.plurals.stats_days, stats.longestStreakDays, stats.longestStreakDays)

    StatsPanel {
        KpiPair(
            R.string.stats_listened to listenedLabel,
            R.string.stats_finished to stats.episodesFinished.toString(),
        )
        KpiPair(
            R.string.stats_sessions to stats.sessions.toString(),
            R.string.stats_active_days to stats.activeDays.toString(),
        )
        KpiPair(
            R.string.stats_streak to streakLabel,
            R.string.stats_longest_streak to bestLabel,
        )
        KpiPair(
            R.string.stats_avg_day to avgLabel,
            R.string.stats_all_time_finished to stats.allTimeFinished.toString(),
        )
        if (stats.webSeconds > 0 || stats.apiSeconds > 0) {
            Text(
                stringResource(
                    R.string.stats_sources,
                    formatDurationOrZero(stats.webSeconds),
                    formatDurationOrZero(stats.apiSeconds),
                ),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }

    if (stats.topPodcasts.isEmpty()) {
        StatsPanel {
            Text(stringResource(R.string.stats_empty), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    } else {
        StatsPanel(title = R.string.stats_top_podcasts) {
            val maxSec = stats.topPodcasts.maxOf { it.listenedSeconds }.coerceAtLeast(1.0)
            stats.topPodcasts.forEach { pod ->
                BarRow(
                    label = pod.title,
                    detail = formatDurationOrZero(pod.listenedSeconds),
                    fraction = (pod.listenedSeconds / maxSec).toFloat().coerceIn(0f, 1f),
                    onClick = { onOpenPodcast(pod.podcastId) },
                )
            }
        }
    }

    val weekdayLabels = listOf(
        R.string.weekday_mon, R.string.weekday_tue, R.string.weekday_wed,
        R.string.weekday_thu, R.string.weekday_fri, R.string.weekday_sat, R.string.weekday_sun,
    )
    if (stats.byWeekdaySeconds.size == 7 && stats.byWeekdaySeconds.any { it > 0 }) {
        StatsPanel(title = R.string.stats_by_weekday) {
            val maxDay = stats.byWeekdaySeconds.max().coerceAtLeast(1.0)
            stats.byWeekdaySeconds.forEachIndexed { idx, secs ->
                BarRow(
                    label = stringResource(weekdayLabels[idx]),
                    detail = if (secs > 0) formatDurationOrZero(secs) else "—",
                    fraction = (secs / maxDay).toFloat().coerceIn(0f, 1f),
                )
            }
        }
    }

    val activeHours = stats.byHourSeconds.mapIndexedNotNull { h, secs -> if (secs > 0) h to secs else null }
    if (activeHours.isNotEmpty()) {
        StatsPanel(title = R.string.stats_by_hour) {
            val maxHour = activeHours.maxOf { it.second }.coerceAtLeast(1.0)
            activeHours.forEach { (hour, secs) ->
                BarRow(
                    label = stringResource(R.string.stats_hour_label, hour),
                    detail = formatDurationOrZero(secs),
                    fraction = (secs / maxHour).toFloat().coerceIn(0f, 1f),
                )
            }
        }
    }
}

@Composable
private fun StatsPanel(title: Int? = null, content: @Composable () -> Unit) {
    Surface(
        Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surface,
    ) {
        Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            if (title != null) {
                Text(
                    stringResource(title),
                    Modifier.semantics { heading() },
                    style = MaterialTheme.typography.titleMedium,
                )
            }
            content()
        }
    }
}

@Composable
private fun KpiPair(left: Pair<Int, String>, right: Pair<Int, String>) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        KpiTile(left.first, left.second, Modifier.weight(1f))
        KpiTile(right.first, right.second, Modifier.weight(1f))
    }
}

@Composable
private fun KpiTile(label: Int, value: String, modifier: Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(
            stringResource(label),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            value,
            style = MaterialTheme.typography.titleLarge.tabularNumbers(),
            fontWeight = FontWeight.Bold,
        )
    }
}

@Composable
private fun BarRow(
    label: String,
    detail: String,
    fraction: Float,
    onClick: (() -> Unit)? = null,
) {
    Column(
        Modifier
            .fillMaxWidth()
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(
                label,
                Modifier.weight(1f),
                style = MaterialTheme.typography.bodyMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                detail,
                style = MaterialTheme.typography.bodySmall.tabularNumbers(),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        LinearProgressIndicator(
            progress = { fraction },
            modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(3.dp)),
            color = NozcastColors.Terracotta,
            trackColor = NozcastColors.SurfaceHigh,
        )
    }
}

@Composable
private fun formatDurationOrZero(seconds: Double): String {
    val rounded = seconds.roundToInt()
    return if (rounded <= 0) stringResource(R.string.duration_minutes, 0) else durationText(rounded)
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun StatsPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            StatsScreen(
                state = StatsUiState(
                    period = StatsPeriod.Days30,
                    stats = ListeningStats(
                        period = "30d", listenedSeconds = 18_400.0, sessions = 14, episodesFinished = 6,
                        allTimeFinished = 42, activeDays = 10, currentStreakDays = 4, longestStreakDays = 9,
                        avgActiveDaySeconds = 1840.0, webSeconds = 3600.0, apiSeconds = 14_800.0,
                        topPodcasts = listOf(StatsPodcast(1, "L'Heure du Phare", 12_000.0, 9, 4)),
                        byWeekdaySeconds = listOf(2400.0, 1800.0, 3200.0, 0.0, 4000.0, 5000.0, 2000.0),
                    ),
                    loading = false,
                ),
                contentPadding = PaddingValues(0.dp),
                onBack = {}, onChoosePeriod = {}, onRefresh = {}, onOpenPodcast = {}, onOpenSettings = {},
            )
        }
    }
}
