package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.material3.LinearWavyProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import kotlin.math.roundToInt

private val Wavelength = 16.dp
private val ThumbSize = 16.dp

/**
 * Barre de progression ondulée, fondée sur l'indicateur de Material 3.
 *
 * [progress] est une fonction et non un nombre : quand la position avance, Compose redessine
 * la barre sans reconstruire tout l'écran autour.
 *
 * @param moving fait défiler l'onde (pendant la lecture). À l'arrêt, elle reste immobile.
 * @param onSeek rend la barre réglable au doigt : reçoit la fraction visée, de 0 à 1, pendant le
 * glissement, puis [onSeekFinished] au lever du doigt.
 * @param valueText position lue par TalkBack.
 */
@Composable
fun WavyProgressBar(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    moving: Boolean = false,
    color: Color = MaterialTheme.colorScheme.onSurface,
    trackColor: Color = NozcastColors.Track,
    valueText: String? = null,
    onSeek: ((Float) -> Unit)? = null,
    onSeekFinished: () -> Unit = {},
) {
    val density = LocalDensity.current
    val stroke = remember(density) {
        Stroke(width = with(density) { 4.dp.toPx() }, cap = StrokeCap.Round)
    }
    val description = stringResource(R.string.playback_progress)
    // Les gestes durent plus longtemps qu'un dessin : ils doivent toujours appeler la dernière version.
    val seek by rememberUpdatedState(onSeek)
    val finish by rememberUpdatedState(onSeekFinished)
    val touch = if (onSeek == null) Modifier else Modifier
        .systemGestureExclusion() // au bord gauche, glisser ne doit pas faire « retour »
        .pointerInput(Unit) {
            detectTapGestures { point ->
                seek?.invoke(fraction(point.x))
                finish()
            }
        }
        .pointerInput(Unit) {
            detectHorizontalDragGestures(
                onDragStart = { seek?.invoke(fraction(it.x)) },
                onDragEnd = { finish() },
                onDragCancel = { finish() },
            ) { change, _ ->
                change.consume()
                seek?.invoke(fraction(change.position.x))
            }
        }
        .clearAndSetSemantics {
            contentDescription = description
            if (valueText != null) stateDescription = valueText
            progressBarRangeInfo = ProgressBarRangeInfo(progress().coerceIn(0f, 1f), 0f..1f)
            setProgress { target ->
                seek?.invoke(target.coerceIn(0f, 1f))
                finish()
                true
            }
        }

    // Réglable au doigt, la barre occupe une zone tactile confortable ; le dessin garde sa taille.
    val height = if (onSeek == null) 20.dp else 48.dp
    Box(modifier.fillMaxWidth().height(height).then(touch), contentAlignment = Alignment.CenterStart) {
        LinearWavyProgressIndicator(
            progress = { progress().coerceIn(0f, 1f) },
            modifier = Modifier
                .fillMaxWidth()
                .height(12.dp) // trait de 4 dp + 4 dp d'onde de chaque côté
                .semantics { contentDescription = description },
            color = color,
            trackColor = trackColor,
            stroke = stroke,
            trackStroke = stroke,
            gapSize = 0.dp,
            stopSize = 0.dp,
            amplitude = { 1f },
            wavelength = Wavelength,
            waveSpeed = if (moving) Wavelength / 2 else 0.dp,
        )
        // Le galet suit la progression. On ne change que son placement, l'étape la moins coûteuse.
        Box(
            Modifier
                .layout { measurable, constraints ->
                    val thumb = measurable.measure(constraints.copy(minWidth = 0))
                    layout(constraints.maxWidth, thumb.height) {
                        val travel = constraints.maxWidth - thumb.width
                        thumb.place((travel * progress().coerceIn(0f, 1f)).roundToInt(), 0)
                    }
                }
                .size(ThumbSize)
                .background(color, Pebbles.A)
        )
    }
}

/** Le centre du galet va de la moitié de sa largeur à l'autre bord : on tient compte de cette marge. */
private fun PointerInputScope.fraction(x: Float): Float {
    val thumb = ThumbSize.toPx()
    return ((x - thumb / 2) / (size.width - thumb)).coerceIn(0f, 1f)
}

/** Petite onde décorative en bas du mini-lecteur : seule la partie lue est dessinée. */
@Composable
fun MiniWave(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    moving: Boolean = false,
    color: Color = MaterialTheme.colorScheme.onSurface,
) {
    val density = LocalDensity.current
    val stroke = remember(density) {
        Stroke(width = with(density) { 1.8.dp.toPx() }, cap = StrokeCap.Round)
    }
    LinearWavyProgressIndicator(
        progress = { progress().coerceIn(0f, 1f) },
        modifier = modifier
            .height(6.dp)
            .clearAndSetSemantics {},
        color = color,
        trackColor = Color.Transparent,
        stroke = stroke,
        trackStroke = stroke,
        gapSize = 0.dp,
        stopSize = 0.dp,
        amplitude = { 1f },
        wavelength = 12.dp,
        waveSpeed = if (moving) 6.dp else 0.dp,
    )
}

@Preview
@Composable
private fun WavyProgressBarPreview() {
    NozcastTheme {
        WavyProgressBar(progress = { 0.35f }, Modifier.padding(16.dp))
    }
}
