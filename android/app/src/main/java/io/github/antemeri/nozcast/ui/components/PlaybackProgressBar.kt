package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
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
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.lerp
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
import androidx.compose.ui.util.lerp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

private val ScrubberEdgePadding = 8.dp
private val ScrubberHalo = 15.dp
private val ScrubberSpring = spring<androidx.compose.ui.unit.Dp>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = Spring.StiffnessMedium,
)

// Forme du son. Un pas compte un bâtonnet et le vide qui le suit.
private val SoundBarStep = 4.4.dp
private const val SOUND_BAR_FILL = 0.6f
private val SoundBarMin = 3.dp
private val SoundBarMax = 32.dp
/** Étirement de la forme pendant le glissement. */
private const val SOUND_BAR_GRAB = 0.12f
/** Brun-gris de ce qui reste à écouter : la couleur des durées écrites dessous, estompée. */
private val SoundBarRest = NozcastColors.OnTintSecondary.copy(alpha = 0.30f)
/** Repère de chapitre, dans le blanc au-dessus des bâtonnets les plus hauts. */
private val SoundTickRadius = 1.5.dp

/**
 * Barre de progression épurée (style Apple Music / Spotify) : piste droite aux bords arrondis,
 * curseur discret qui s'épaissit avec un halo subtil pendant le glissement, et repères de chapitres.
 *
 * Avec [soundLevels] (le volume de l'épisode du début à la fin, de 0 à 100), la piste prend la forme du son et le
 * curseur ne se montre plus que pendant le glissement.
 *
 * [progress] est une fonction : la progression est lue uniquement au dessin, sans jamais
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
    soundLevels: List<Int> = emptyList(),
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
        targetValue = if (dragging) 8.dp else if (soundLevels.isEmpty()) 5.5.dp else 0.dp,
        animationSpec = ScrubberSpring,
        label = "scrubberThumbRadius",
    )
    val haloRadius by animateDpAsState(
        targetValue = if (dragging) ScrubberHalo else 0.dp,
        animationSpec = ScrubberSpring,
        label = "scrubberHaloRadius",
    )
    // La forme pousse depuis la piste droite, et s'y replie si l'épisode suivant n'en a pas : la dernière sert encore.
    val lastLevels = remember { mutableStateOf(soundLevels) }
    if (soundLevels.isNotEmpty()) lastLevels.value = soundLevels
    val growth by animateFloatAsState(
        targetValue = if (soundLevels.isEmpty()) 0f else 1f,
        animationSpec = tween(350),
        label = "soundBarGrowth",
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
        Spacer(
            Modifier.fillMaxSize().drawWithCache {
                val trackLeft = ScrubberEdgePadding.toPx()
                val trackWidth = (size.width - trackLeft * 2f).coerceAtLeast(1f)
                // Calculés ici et non à chaque dessin : ils ne changent qu'avec l'épisode ou la largeur.
                val bars = soundBars(lastLevels.value, room = (trackWidth / SoundBarStep.toPx()).toInt())
                val chapterMarks = chapterFractions.filter { it > 0.015f && it < 0.985f }
                onDrawBehind {
                    val centerY = size.height / 2f
                    val barH = trackHeight.toPx()
                    val barTop = centerY - barH / 2f
                    val fraction = progress().coerceIn(0f, 1f)
                    val activeWidth = trackWidth * fraction

                    if (growth > 0f && bars.isNotEmpty()) {
                        drawSound(
                            bars, growth, stretch = 1f + SOUND_BAR_GRAB * (haloRadius / ScrubberHalo),
                            left = trackLeft, width = trackWidth, lineHeight = barH, activeWidth = activeWidth,
                            color = color, restColor = lerp(trackColor, SoundBarRest, growth),
                        )
                        val radius = SoundTickRadius.toPx() * growth
                        for (ch in chapterMarks) {
                            drawCircle(
                                color = if (ch <= fraction) color else color.copy(alpha = 0.55f),
                                radius = radius,
                                center = Offset(trackLeft + trackWidth * ch, SoundTickRadius.toPx()),
                            )
                        }
                    } else {
                        val corner = CornerRadius(barH / 2f, barH / 2f)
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
                        val tickW = 2.dp.toPx()
                        for (ch in chapterMarks) {
                            drawRect(
                                color = chapterTickColor,
                                topLeft = Offset(trackLeft + trackWidth * ch - tickW / 2f, barTop),
                                size = Size(tickW, barH),
                            )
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
            },
        )
    }
}

/**
 * La forme du son. À [growth] 0, les bâtonnets se touchent et ont la hauteur de la piste droite ([lineHeight]) ; à 1,
 * ils ont leur hauteur et leur écart.
 */
private fun DrawScope.drawSound(
    bars: FloatArray,
    growth: Float,
    stretch: Float,
    left: Float,
    width: Float,
    lineHeight: Float,
    activeWidth: Float,
    color: Color,
    restColor: Color,
) {
    val step = width / bars.size
    val barW = step * lerp(1f, SOUND_BAR_FILL, growth)
    val corner = CornerRadius(barW / 2f * growth)
    val min = SoundBarMin.toPx()
    val max = SoundBarMax.toPx() * stretch
    fun bar(index: Int, color: Color) {
        val height = lerp(lineHeight, lerp(min, max, bars[index]), growth)
        drawRoundRect(
            color = color,
            topLeft = Offset(left + index * step + (step - barW) / 2f, (size.height - height) / 2f),
            size = Size(barW, height),
            cornerRadius = corner,
        )
    }
    // Celui que la lecture traverse est dessiné deux fois, coupé là où elle en est : il se remplit peu à peu.
    val heard = left + activeWidth
    val current = (activeWidth / step).toInt()
    for (i in 0 until current.coerceAtMost(bars.size)) bar(i, color)
    if (current < bars.size) {
        clipRect(left = heard) { bar(current, restColor) }
        clipRect(right = heard) { bar(current, color) }
    }
    for (i in current + 1 until bars.size) bar(i, restColor)
}

/**
 * Hauteurs des bâtonnets, de 0 à 1 : [room] au plus, et jamais plus que de mesures. Chacun garde le moment le plus
 * fort de ceux qu'il couvre, pour qu'un éclat de rire ne se perde pas dans une moyenne. Le carré creuse la forme :
 * une voix ordinaire reste basse, et ce qui en sort se voit.
 */
internal fun soundBars(levels: List<Int>, room: Int): FloatArray {
    val count = minOf(room, levels.size).coerceAtLeast(0)
    return FloatArray(count) { bar ->
        val from = bar * levels.size / count
        val until = (bar + 1) * levels.size / count
        val level = levels.subList(from, until).max().coerceIn(0, 100) / 100f
        level * level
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
        Column(Modifier.padding(16.dp)) {
            for (levels in listOf(emptyList(), SampleData.soundLevels)) {
                PlaybackProgressBar(
                    progress = { 0.42f },
                    chapterFractions = listOf(0.18f, 0.52f, 0.79f),
                    soundLevels = levels,
                    onSeek = {},
                )
            }
        }
    }
}
