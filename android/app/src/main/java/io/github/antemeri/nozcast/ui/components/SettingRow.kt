package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.TimePickerDefaults
import androidx.compose.material3.TimePickerDialog
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.format.formatTime
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/** Toute la ligne est cliquable : plus facile à viser dans le noir que l'interrupteur seul. */
@Composable
fun OptionRow(title: Int, subtitle: Int?, checked: Boolean, onToggle: () -> Unit) {
    val haptics = LocalHapticFeedback.current
    Row(
        Modifier
            .fillMaxWidth()
            .toggleable(
                value = checked,
                role = Role.Switch,
                onValueChange = {
                    haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                    onToggle()
                },
            )
            .heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(Modifier.weight(1f).padding(vertical = 4.dp)) {
            Text(
                stringResource(title),
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.Bold,
            )
            if (subtitle != null) {
                Text(
                    stringResource(subtitle),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        PebbleSwitch(checked)
    }
}

/** Dessin de l'interrupteur, avec un galet comme bouton. C'est la ligne qui reçoit l'appui. */
@Composable
private fun PebbleSwitch(checked: Boolean) {
    val track by animateColorAsState(
        if (checked) NozcastColors.Sage else NozcastColors.Handle, tween(200), label = "rail",
    )
    val knob by animateColorAsState(
        if (checked) NozcastColors.OnSage else NozcastColors.TextSecondary, tween(200), label = "galet",
    )
    val x by animateDpAsState(if (checked) 26.dp else 4.dp, tween(200), label = "position")
    Box(
        Modifier.size(width = 54.dp, height = 32.dp).background(track, CircleShape),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            Modifier
                .offset { IntOffset(x.roundToPx(), 0) }
                .size(24.dp)
                .background(knob, Pebbles.A)
        )
    }
}

/**
 * Ligne qui ouvre autre chose : un panneau de choix, ou une autre page.
 * [value] est le choix actuel, affiché à droite ; vide, la ligne n'est qu'un lien.
 */
@Composable
fun ChoiceRow(title: Int, onClick: () -> Unit, value: String = "", subtitle: Int? = null) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button, onClick = onClick)
            .heightIn(min = 56.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        NameAndValue(
            Modifier.weight(1f).padding(vertical = 4.dp),
            name = {
                Column {
                    Text(
                        stringResource(title),
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.Bold,
                    )
                    if (subtitle != null) {
                        Text(
                            stringResource(subtitle),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            },
            value = {
                if (value.isEmpty()) {
                    Spacer(Modifier) // rien à lire pour TalkBack
                } else {
                    Text(value, style = MaterialTheme.typography.bodyMedium, color = NozcastColors.TextSecondary)
                }
            },
        )
        // Décoratif : la ligne entière est déjà annoncée comme un bouton.
        Icon(
            painterResource(R.drawable.ic_chevron_right), contentDescription = null,
            Modifier.size(18.dp), tint = NozcastColors.TextTertiary,
        )
    }
}

/**
 * Un nom à gauche, sa valeur à droite. Le nom garde au moins les trois cinquièmes de la ligne, ou
 * ce qu'il lui faut s'il est plus court. Si la valeur ne tient pas dans le reste, elle passe
 * dessous : sinon elle couperait les mots du nom sur un écran étroit ou avec une grande police.
 */
@Composable
fun NameAndValue(modifier: Modifier, name: @Composable () -> Unit, value: @Composable () -> Unit) {
    Layout({ name(); value() }, modifier) { (nameBox, valueBox), constraints ->
        val width = constraints.maxWidth
        val gap = 12.dp.roundToPx()
        val nameWidth = minOf(nameBox.maxIntrinsicWidth(Constraints.Infinity), width * 3 / 5)
        val beside = nameWidth + gap + valueBox.maxIntrinsicWidth(Constraints.Infinity) <= width
        val right = valueBox.measure(Constraints(maxWidth = width))
        val left = nameBox.measure(Constraints(maxWidth = if (beside) width - gap - right.width else width))
        val height = if (beside) maxOf(left.height, right.height) else left.height + right.height
        layout(width, height) {
            if (beside) {
                left.placeRelative(0, (height - left.height) / 2)
                right.placeRelative(width - right.width, (height - right.height) / 2)
            } else {
                left.placeRelative(0, 0)
                right.placeRelative(0, left.height)
            }
        }
    }
}

/** Un choix d'un panneau [ChoiceSheet] : la valeur, son libellé, et une précision facultative. */
data class ChoiceOption<T>(val value: T, val label: String, val hint: String? = null)

/**
 * Panneau de choix à sélection unique. Un appui enregistre le choix et ferme le panneau.
 * Chaque option est annoncée comme un bouton radio, coché ou non.
 */
@Composable
fun <T> ChoiceSheet(
    title: String,
    options: List<ChoiceOption<T>>,
    selected: T,
    onSelect: (T) -> Unit,
    onDismiss: () -> Unit,
) {
    val haptics = LocalHapticFeedback.current
    NozcastSheet(onDismiss) { close ->
        Column(
            Modifier
                .verticalScroll(rememberScrollState())
                .padding(start = 20.dp, top = 12.dp, end = 20.dp, bottom = 20.dp),
        ) {
            Text(
                title,
                Modifier.padding(bottom = 8.dp).semantics { heading() },
                style = MaterialTheme.typography.headlineSmall,
            )
            options.forEach { option ->
                val isSelected = option.value == selected
                Row(
                    Modifier
                        .fillMaxWidth()
                        .selectable(
                            selected = isSelected,
                            role = Role.RadioButton,
                            onClick = {
                                haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                                onSelect(option.value)
                                close()
                            },
                        )
                        .heightIn(min = 56.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Column(Modifier.weight(1f).padding(vertical = 4.dp)) {
                        Text(
                            option.label,
                            style = MaterialTheme.typography.bodyLarge,
                            fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium,
                        )
                        if (option.hint != null) {
                            Text(
                                option.hint,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    // La coche seule porte le choix pour les yeux ; TalkBack lit l'état « sélectionné ».
                    if (isSelected) {
                        Icon(
                            painterResource(R.drawable.ic_check), contentDescription = null,
                            Modifier.size(20.dp), tint = NozcastColors.Sage,
                        )
                    }
                }
            }
        }
    }
}

/** Une heure, par exemple de début ou de fin. Un appui ouvre l'horloge, sous le titre [title], pour la changer. */
@Composable
fun TimeField(
    label: Int,
    minuteOfDay: Int,
    onChange: (Int) -> Unit,
    corner: PinchedCorner,
    modifier: Modifier,
    title: Int = if (label == R.string.timer_from) R.string.timer_from_title else R.string.timer_to_title,
) {
    var choosing by rememberSaveable { mutableStateOf(false) }
    if (choosing) {
        TimeDialog(
            title = title,
            minuteOfDay = minuteOfDay,
            onDismiss = { choosing = false },
            onConfirm = {
                choosing = false
                onChange(it)
            },
        )
    }
    Surface(
        onClick = { choosing = true },
        modifier = modifier,
        shape = bubbleShape(22.dp, 8.dp, corner),
        color = NozcastColors.SurfaceHigh,
        contentColor = NozcastColors.Text,
    ) {
        Row(
            Modifier.heightIn(min = 48.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
        ) {
            Text(
                stringResource(label),
                style = MaterialTheme.typography.labelLarge,
                fontWeight = FontWeight.Normal,
                color = NozcastColors.TextSecondary,
            )
            Text(
                formatTime(minuteOfDay),
                style = MaterialTheme.typography.labelLarge.tabularNumbers(),
                fontWeight = FontWeight.ExtraBold,
            )
        }
    }
}

/** Horloge de Material, aux couleurs de Nozcast. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun TimeDialog(title: Int, minuteOfDay: Int, onDismiss: () -> Unit, onConfirm: (Int) -> Unit) {
    val time = rememberTimePickerState(minuteOfDay / 60, minuteOfDay % 60, is24Hour = true)
    TimePickerDialog(
        onDismissRequest = onDismiss,
        title = {
            Text(
                stringResource(title),
                Modifier.padding(bottom = 16.dp),
                style = MaterialTheme.typography.titleMedium,
            )
        },
        confirmButton = {
            TextButton(onClick = { onConfirm(time.hour * 60 + time.minute) }) {
                Text(stringResource(R.string.action_ok))
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) }
        },
        containerColor = NozcastColors.Tile,
    ) {
        TimePicker(
            time,
            colors = TimePickerDefaults.colors(
                clockDialColor = NozcastColors.Background,
                clockDialSelectedContentColor = NozcastColors.OnSage,
                clockDialContentColor = NozcastColors.Text,
                selectorColor = NozcastColors.Sage,
                timeSelectorSelectedContainerColor = NozcastColors.SageContainer,
                timeSelectorSelectedContentColor = NozcastColors.SageBright,
                timeSelectorContainerColor = NozcastColors.Background,
                timeSelectorContentColor = NozcastColors.Text,
            ),
        )
    }
}

@Preview(widthDp = 390)
@Composable
private fun SettingRowsPreview() {
    NozcastTheme {
        Surface {
            Column(Modifier.padding(20.dp)) {
                OptionRow(R.string.timer_shake_title, R.string.timer_shake_subtitle, true) {}
                ChoiceRow(R.string.timer_duration, {}, value = "20 min")
            }
        }
    }
}
