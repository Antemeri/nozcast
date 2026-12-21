package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerInputScope
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

private val ScrubberEdgePadding = 8.dp
private val ScrubberSpring = spring<androidx.compose.ui.unit.Dp>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = Spring.StiffnessMedium,
)

/**
 * Barre de progression épurée (style Apple Music / Spotify) : piste droite aux bords arrondis,
 * curseur discret qui s'épaissit avec un halo subtil pendant le glissement, et repères de chapitres.
 *
 * [progress] est une fonction : la progression est lue uniquement dans [Canvas], sans jamais
 * recomposer l'écran pendant la lecture.
 */
@Composable
fun PlaybackProgressBar(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.onSurface,
    trackColor: Color = color.copy(alpha = 0.22f),
    chapterTickColor: Color = NozcastColors.Background.copy(alpha = 0.55f),
    chapterFractions: List<Float> = emptyList(),
    valueText: String? = null,
    onScrubbingChange: ((Boolean) -> Unit)? = null,
    onSeek: ((Float) -> Unit)? = null,
    onSeekFinished: () -> Unit = {},
) {
    val description = stringResource(R.string.playback_progress)
    val seek by rememberUpdatedState(onSeek)
    val finish by rememberUpdatedState(onSeekFinished)
    val scrubChange by rememberUpdatedState(onScrubbingChange)
    var dragging by remember { mutableStateOf(false) }

    val trackHeight by animateDpAsState(
        targetValue = if (dragging) 8.dp else 4.5.dp,
        animationSpec = ScrubberSpring,
        label = "scrubberTrackHeight",
    )
    val thumbRadius by animateDpAsState(
        targetValue = if (dragging) 8.dp else 5.5.dp,
        animationSpec = ScrubberSpring,
        label = "scrubberThumbRadius",
    )
    val haloRadius by animateDpAsState(
        targetValue = if (dragging) 15.dp else 0.dp,
        animationSpec = ScrubberSpring,
        label = "scrubberHaloRadius",
    )

    val touch = if (onSeek == null) Modifier else Modifier
        .systemGestureExclusion() // au bord gauche, glisser ne doit pas déclencher « retour »
        .pointerInput(Unit) {
            detectTapGestures { point ->
                seek?.invoke(scrubberFraction(point.x))
                finish()
            }
        }
        .pointerInput(Unit) {
            detectHorizontalDragGestures(
                onDragStart = { start ->
                    dragging = true
                    scrubChange?.invoke(true)
                    seek?.invoke(scrubberFraction(start.x))
                },
                onDragEnd = {
                    dragging = false
                    scrubChange?.invoke(false)
                    finish()
                },
                onDragCancel = {
                    dragging = false
                    scrubChange?.invoke(false)
                    finish()
                },
            ) { change, _ ->
                change.consume()
                seek?.invoke(scrubberFraction(change.position.x))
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

    val touchHeight = if (onSeek == null) 20.dp else 44.dp
    Box(
        modifier
            .fillMaxWidth()
            .height(touchHeight)
            .then(touch),
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.fillMaxSize()) {
            val edge = ScrubberEdgePadding.toPx()
            val trackLeft = edge
            val trackWidth = (size.width - edge * 2f).coerceAtLeast(1f)
            val centerY = size.height / 2f
            val barH = trackHeight.toPx()
            val barTop = centerY - barH / 2f
            val corner = CornerRadius(barH / 2f, barH / 2f)
            val fraction = progress().coerceIn(0f, 1f)
            val activeWidth = trackWidth * fraction

            // Piste complète en fond
            drawRoundRect(
                color = trackColor,
                topLeft = Offset(trackLeft, barTop),
                size = Size(trackWidth, barH),
                cornerRadius = corner,
            )

            // Partie déjà écoutée
            if (activeWidth > 0.5f) {
                drawRoundRect(
                    color = color,
                    topLeft = Offset(trackLeft, barTop),
                    size = Size(activeWidth.coerceAtLeast(barH), barH),
                    cornerRadius = corner,
                )
            }

            // Repères discrets des chapitres
            if (chapterFractions.isNotEmpty()) {
                val tickW = 2.dp.toPx()
                for (ch in chapterFractions) {
                    if (ch > 0.015f && ch < 0.985f) {
                        val x = trackLeft + trackWidth * ch - tickW / 2f
                        drawRect(
                            color = chapterTickColor,
                            topLeft = Offset(x, barTop),
                            size = Size(tickW, barH),
                        )
                    }
                }
            }

            // Halo et curseur
            val thumbCenter = Offset(trackLeft + activeWidth, centerY)
            val haloPx = haloRadius.toPx()
            if (haloPx > 0.5f) {
                drawCircle(
                    color = color.copy(alpha = 0.20f),
                    radius = haloPx,
                    center = thumbCenter,
                )
            }
            val thumbPx = thumbRadius.toPx()
            if (thumbPx > 0.5f) {
                drawCircle(
                    color = Color.Black.copy(alpha = 0.25f),
                    radius = thumbPx + 0.75.dp.toPx(),
                    center = thumbCenter + Offset(0f, 0.5.dp.toPx()),
                )
                drawCircle(
                    color = color,
                    radius = thumbPx,
                    center = thumbCenter,
                )
            }
        }
    }
}

private fun PointerInputScope.scrubberFraction(x: Float): Float {
    val edge = ScrubberEdgePadding.toPx()
    val width = (size.width - edge * 2f).coerceAtLeast(1f)
    return ((x - edge) / width).coerceIn(0f, 1f)
}

/** Barre fine et droite en bas du mini-lecteur (style Spotify / Apple Music). */
@Composable
fun MiniProgressBar(
    progress: () -> Float,
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.onSurface,
    trackColor: Color = color.copy(alpha = 0.16f),
) {
    Canvas(
        modifier
            .height(2.5.dp)
            .clearAndSetSemantics {},
    ) {
        val radius = CornerRadius(size.height / 2f, size.height / 2f)
        drawRoundRect(
            color = trackColor,
            topLeft = Offset.Zero,
            size = size,
            cornerRadius = radius,
        )
        val fillW = size.width * progress().coerceIn(0f, 1f)
        if (fillW > 0.5f) {
            drawRoundRect(
                color = color,
                topLeft = Offset.Zero,
                size = Size(fillW.coerceAtLeast(size.height), size.height),
                cornerRadius = radius,
            )
        }
    }
}

@Preview
@Composable
private fun PlaybackProgressBarPreview() {
    NozcastTheme {
        PlaybackProgressBar(
            progress = { 0.42f },
            chapterFractions = listOf(0.18f, 0.52f, 0.79f),
            modifier = Modifier.padding(16.dp),
            onSeek = {},
        )
    }
}
