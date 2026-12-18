package io.github.antemeri.nozcast.ui.screens.timer

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ChoiceRow
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.PebbleButton
import io.github.antemeri.nozcast.ui.components.drawPebble
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.TimerDuration
import io.github.antemeri.nozcast.ui.model.TimerOption
import io.github.antemeri.nozcast.ui.model.TimerUiState
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/** Panneau du minuteur. */
@Composable
fun SleepTimerSheet(
    state: TimerUiState,
    onDismiss: () -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onExtend: () -> Unit,
    onChooseDuration: (TimerDuration) -> Unit,
    onOpenSettings: () -> Unit,
) {
    NozcastSheet(onDismiss) { close ->
        SleepTimerContent(
            state = state,
            onClose = close,
            onStart = onStart,
            onStop = onStop,
            onExtend = onExtend,
            onChooseDuration = onChooseDuration,
            onOpenSettings = onOpenSettings,
        )
    }
}

@Composable
private fun SleepTimerContent(
    state: TimerUiState,
    onClose: () -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onExtend: () -> Unit,
    onChooseDuration: (TimerDuration) -> Unit,
    onOpenSettings: () -> Unit,
) {
    Column(
        Modifier
            .verticalScroll(rememberScrollState())
            .padding(start = 20.dp, top = 12.dp, end = 20.dp, bottom = 20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                stringResource(R.string.sleep_timer),
                Modifier.weight(1f).semantics { heading() },
                style = MaterialTheme.typography.headlineSmall,
            )
            PebbleButton(
                painterResource(R.drawable.ic_close), stringResource(R.string.action_close), onClose,
                size = 44.dp,
                iconSize = 18.dp,
                containerColor = NozcastColors.SurfaceHigh,
                contentColor = NozcastColors.Text,
            )
        }
        TimerCard(state, onStart, onStop, onExtend)
        Durations(state.duration, onChooseDuration)
        // Les options (plage, secousse, fondu…) vivent dans les réglages : on ferme le panneau pour y aller.
        ChoiceRow(
            R.string.timer_settings_link,
            onClick = {
                onClose()
                onOpenSettings()
            },
        )
    }
}

@Composable
private fun TimerCard(
    state: TimerUiState,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onExtend: () -> Unit,
) {
    val remaining = state.remainingSeconds
    Surface(
        Modifier.fillMaxWidth(),
        shape = bubbleShape(32.dp, 10.dp),
        color = NozcastColors.SageContainer,
        contentColor = NozcastColors.OnSageContainer,
    ) {
        Row(
            Modifier
                .drawBehind {
                    drawPebble(
                        Pebbles.B,
                        NozcastColors.Sage.copy(alpha = 0.08f),
                        topLeft = Offset(size.width - 230.dp.toPx(), -40.dp.toPx()),
                        size = Size(120.dp.toPx(), 110.dp.toPx()),
                    )
                }
                .padding(start = 20.dp, top = 12.dp, end = 16.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Column(Modifier.weight(1f)) {
                // « Arrêté » et « 1:17:28 » sont plus larges que « 18:42 ».
                val style = if (remaining != null && remaining < 3600 && !state.waiting) {
                    MaterialTheme.typography.displayMedium
                } else {
                    MaterialTheme.typography.displaySmall
                }
                Text(
                    when {
                        remaining == null -> stringResource(R.string.timer_off)
                        state.waiting -> stringResource(R.string.timer_waiting)
                        else -> formatClock(remaining)
                    },
                    style = style.tabularNumbers(),
                    color = NozcastColors.SageBright,
                    maxLines = 1,
                )
                Text(
                    when {
                        remaining == null -> stringResource(R.string.timer_off_hint)
                        state.waiting -> stringResource(R.string.timer_waiting_hint)
                        state.fading -> stringResource(R.string.timer_fading)
                        state.endOfEpisode -> stringResource(R.string.timer_ends_with_episode, state.endsAt)
                        TimerOption.Fade in state.options -> stringResource(R.string.timer_ends_at_fade, state.endsAt)
                        else -> stringResource(R.string.timer_ends_at, state.endsAt)
                    },
                    Modifier.padding(top = 8.dp),
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
            // IntrinsicSize.Max : les deux boutons prennent la largeur du plus large.
            Column(
                Modifier.width(IntrinsicSize.Max),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                if (remaining != null) {
                    if (!state.endOfEpisode) {
                        PillButton(stringResource(R.string.timer_extend), onExtend, bubbleShape(21.dp, 8.dp))
                    }
                    PillButton(
                        stringResource(R.string.timer_stop), onStop,
                        bubbleShape(21.dp, 8.dp, PinchedCorner.TopEnd),
                        filled = false,
                    )
                } else {
                    PillButton(stringResource(R.string.timer_start), onStart, bubbleShape(21.dp, 8.dp))
                }
            }
        }
    }
}

/** Bouton de texte de la carte sauge, plein ou seulement bordé. */
@Composable
private fun PillButton(text: String, onClick: () -> Unit, shape: Shape, filled: Boolean = true) {
    val haptics = LocalHapticFeedback.current
    val border = BorderStroke(1.5.dp, NozcastColors.OnSageContainer.copy(alpha = 0.3f))
    Surface(
        onClick = {
            haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
            onClick()
        },
        modifier = Modifier.fillMaxWidth(),
        shape = shape,
        color = if (filled) NozcastColors.OnSageContainer else Color.Transparent,
        contentColor = if (filled) NozcastColors.OnSage else NozcastColors.OnSageContainer,
        border = if (filled) null else border,
    ) {
        Box(
            Modifier.heightIn(min = 42.dp).padding(horizontal = 16.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text,
                style = MaterialTheme.typography.labelLarge,
                fontWeight = if (filled) FontWeight.ExtraBold else FontWeight.Bold,
                maxLines = 1,
            )
        }
    }
}

@Composable
private fun Durations(selected: TimerDuration, onChoose: (TimerDuration) -> Unit) {
    val corners = listOf(
        PinchedCorner.BottomStart, PinchedCorner.TopEnd, PinchedCorner.BottomEnd, PinchedCorner.TopStart,
    )
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            stringResource(R.string.timer_duration),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        // FlowRow passe à la ligne quand les puces ne tiennent plus en largeur.
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            TimerDuration.entries.forEachIndexed { index, duration ->
                NozcastChip(
                    label = duration.minutes?.let { stringResource(R.string.duration_minutes, it) }
                        ?: stringResource(R.string.timer_end_of_episode),
                    selected = duration == selected,
                    onClick = { onChoose(duration) },
                    shape = bubbleShape(20.dp, 7.dp, corners[index % corners.size]),
                    selectedColor = NozcastColors.OnSageContainer,
                    selectedContentColor = NozcastColors.OnSage,
                    textStyle = MaterialTheme.typography.labelLarge,
                    minHeight = 40.dp,
                    horizontalPadding = 16.dp,
                )
            }
        }
    }
}

@Preview(widthDp = 390)
@Composable
private fun SleepTimerPreview() {
    NozcastTheme {
        Surface { SleepTimerContent(SampleData.timer, {}, {}, {}, {}, {}, {}) }
    }
}

@Preview(widthDp = 390)
@Composable
private fun SleepTimerOffPreview() {
    NozcastTheme {
        Surface { SleepTimerContent(SampleData.timer.copy(remainingSeconds = null), {}, {}, {}, {}, {}, {}) }
    }
}
