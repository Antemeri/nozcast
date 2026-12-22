package io.github.antemeri.nozcast.ui.screens.player

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.settings.Sound
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.OptionRow
import io.github.antemeri.nozcast.ui.format.speedText
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.tabularNumbers
import kotlin.math.abs
import kotlin.math.roundToInt

private const val SPEED_MIN = 0.5f
private const val SPEED_MAX = 3.0f
private val SPEED_PRESETS = listOf(0.8f, 1.0f, 1.2f, 1.5f, 1.8f, 2.0f)

private fun snapTenth(value: Float): Float =
    ((value.coerceIn(SPEED_MIN, SPEED_MAX) * 10f).roundToInt() / 10f)

/** Vitesse (curseur fin par 0,1× et raccourcis) et son du podcast en cours. */
@Composable
fun SpeedSheet(
    speed: Float,
    sound: Sound,
    podcastTitle: String,
    onSelectSpeed: (Float) -> Unit,
    onChangeSound: ((Sound) -> Sound) -> Unit,
    onDismiss: () -> Unit,
) {
    val haptics = LocalHapticFeedback.current
    var liveSpeed by remember(speed) { mutableFloatStateOf(snapTenth(speed)) }

    NozcastSheet(onDismiss) { _ ->
        Column(
            Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()) // téléphone couché
                .padding(start = 22.dp, top = 16.dp, end = 22.dp, bottom = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            val isDefault = abs(liveSpeed - 1.0f) <= 0.01f
            val resetAlpha by animateFloatAsState(
                targetValue = if (isDefault) 0f else 1f,
                animationSpec = tween(160),
                label = "speedResetAlpha",
            )
            // Hauteur fixe pour que la feuille ne saute jamais quand « Rétablir à 1× » apparaît/disparaît.
            Row(
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = 48.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(Modifier.weight(1f)) {
                    Text(
                        stringResource(R.string.speed_sheet_title),
                        Modifier.semantics { heading() },
                        style = MaterialTheme.typography.titleMedium,
                    )
                    Text(
                        stringResource(R.string.speed_sheet_podcast, podcastTitle),
                        style = MaterialTheme.typography.bodySmall,
                        color = NozcastColors.TextSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                TextButton(
                    onClick = {
                        liveSpeed = 1.0f
                        haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                        onSelectSpeed(1.0f)
                    },
                    enabled = !isDefault,
                    modifier = Modifier.graphicsLayer { alpha = resetAlpha },
                ) {
                    Text(
                        stringResource(R.string.speed_reset),
                        color = NozcastColors.TerracottaLight,
                        style = MaterialTheme.typography.labelLarge,
                    )
                }
            }

            // Affichage grand format de la vitesse courante
            Text(
                text = speedText(liveSpeed),
                modifier = Modifier.padding(top = 18.dp, bottom = 8.dp),
                style = MaterialTheme.typography.displaySmall.tabularNumbers().copy(
                    fontSize = 44.sp,
                    fontWeight = FontWeight.Bold,
                ),
                color = NozcastColors.Text,
            )

            // Boutons -0,1× / Curseur précis / +0,1×
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                StepCircleButton(
                    symbol = "−",
                    description = stringResource(R.string.speed_decrease),
                    enabled = liveSpeed > SPEED_MIN + 0.01f,
                    onClick = {
                        val next = snapTenth(liveSpeed - 0.1f)
                        liveSpeed = next
                        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        onSelectSpeed(next)
                    },
                )
                Slider(
                    value = liveSpeed,
                    onValueChange = { raw ->
                        val snapped = snapTenth(raw)
                        if (abs(snapped - liveSpeed) > 0.01f) {
                            liveSpeed = snapped
                            haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onSelectSpeed(snapped)
                        }
                    },
                    valueRange = SPEED_MIN..SPEED_MAX,
                    steps = 24,
                    modifier = Modifier.weight(1f),
                    colors = SliderDefaults.colors(
                        thumbColor = NozcastColors.Text,
                        activeTrackColor = NozcastColors.Terracotta,
                        inactiveTrackColor = NozcastColors.Track,
                        activeTickColor = NozcastColors.Background.copy(alpha = 0.25f),
                        inactiveTickColor = NozcastColors.TextSecondary.copy(alpha = 0.22f),
                    ),
                )
                StepCircleButton(
                    symbol = "+",
                    description = stringResource(R.string.speed_increase),
                    enabled = liveSpeed < SPEED_MAX - 0.01f,
                    onClick = {
                        val next = snapTenth(liveSpeed + 0.1f)
                        liveSpeed = next
                        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                        onSelectSpeed(next)
                    },
                )
            }

            // Bornes discrètes sous le curseur
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 54.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    speedText(SPEED_MIN),
                    style = MaterialTheme.typography.labelSmall.tabularNumbers(),
                    color = NozcastColors.TextTertiary,
                )
                Text(
                    speedText(SPEED_MAX),
                    style = MaterialTheme.typography.labelSmall.tabularNumbers(),
                    color = NozcastColors.TextTertiary,
                )
            }

            // Raccourcis en une touche
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(top = 20.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                SPEED_PRESETS.forEach { preset ->
                    val selected = abs(liveSpeed - preset) < 0.01f
                    val bg by animateColorAsState(
                        if (selected) NozcastColors.Terracotta else NozcastColors.SurfaceHigh,
                        tween(160),
                        label = "speedPresetBg",
                    )
                    val fg by animateColorAsState(
                        if (selected) NozcastColors.Background else NozcastColors.Text,
                        tween(160),
                        label = "speedPresetFg",
                    )
                    Surface(
                        onClick = {
                            liveSpeed = preset
                            haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                            onSelectSpeed(preset)
                        },
                        modifier = Modifier
                            .weight(1f)
                            .height(40.dp),
                        shape = CircleShape,
                        color = bg,
                        contentColor = fg,
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Text(
                                speedText(preset),
                                style = MaterialTheme.typography.labelLarge.tabularNumbers(),
                                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false,
                            )
                        }
                    }
                }
            }

            Column(Modifier.padding(top = 16.dp)) {
                OptionRow(R.string.sound_trim_silence, R.string.sound_trim_silence_hint, sound.trimSilence) {
                    onChangeSound { it.copy(trimSilence = !it.trimSilence) }
                }
                OptionRow(R.string.sound_boost_voice, R.string.sound_boost_voice_hint, sound.boostVoice) {
                    onChangeSound { it.copy(boostVoice = !it.boostVoice) }
                }
            }
        }
    }
}

@Composable
private fun StepCircleButton(
    symbol: String,
    description: String,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    Box(
        Modifier
            .size(40.dp)
            .clip(CircleShape)
            .background(NozcastColors.SurfaceHigh.copy(alpha = if (enabled) 1f else 0.45f))
            .clickable(enabled = enabled, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Text(
            symbol,
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Medium,
            color = if (enabled) NozcastColors.Text else NozcastColors.TextTertiary,
        )
    }
}

@Preview
@Composable
private fun SpeedSheetPreview() {
    NozcastTheme {
        SpeedSheet(
            speed = 1.2f,
            sound = Sound(trimSilence = true),
            podcastTitle = "L'Heure du Phare",
            onSelectSpeed = {},
            onChangeSound = {},
            onDismiss = {},
        )
    }
}
