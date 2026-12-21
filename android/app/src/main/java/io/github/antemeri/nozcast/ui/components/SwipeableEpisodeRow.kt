package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.sign
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Zone morte d'accroche horizontale (plus ferme que le touchSlop 8 dp pour ignorer les dérives du pouce). */
private val SWIPE_LOCK_SLOP_DP = 18.dp
/** Ratio minimal |dx| / |dy| (~26,5°) pour engager un swipe au lieu du défilement vertical. */
internal const val SWIPE_MIN_AXIS_RATIO = 2.0f
/** Seuil franc (~28 % de l'écran) pour armer l'action : évite tout déclenchement accidentel. */
private val SWIPE_THRESHOLD_DP = 104.dp
private val SWIPE_EXTRA_MAX_DP = 44.dp
internal const val SWIPE_DISARM_RATIO = 0.7f

private val SwipeResetSpring = spring<Float>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = Spring.StiffnessMedium,
)

internal enum class SwipeAction { Queue, Played }

internal enum class SwipeIntent { Undecided, Horizontal, Vertical }

/**
 * Décide si le geste engagé est un vrai swipe horizontal ou un défilement vertical/diagonal.
 * Tant que ni |dx| ni |dy| n'atteint [lockSlop], on reste indécis sans bloquer les clics ni le scroll.
 */
internal fun decideSwipeIntent(dx: Float, dy: Float, lockSlop: Float): SwipeIntent {
    val ax = abs(dx)
    val ay = abs(dy)
    if (ax < lockSlop && ay < lockSlop) return SwipeIntent.Undecided
    return if (ax >= lockSlop && ax >= ay * SWIPE_MIN_AXIS_RATIO) {
        SwipeIntent.Horizontal
    } else {
        SwipeIntent.Vertical
    }
}

/**
 * Amortit le déplacement au-delà du seuil pour un effet élastique doux
 * sans jamais faire sortir la ligne de l'écran.
 */
internal fun dampSwipe(raw: Float, threshold: Float, extraMax: Float): Float {
    val magnitude = abs(raw)
    if (magnitude <= threshold || extraMax <= 0f) return raw
    val extra = magnitude - threshold
    val damped = threshold + extra / (1f + extra / extraMax)
    return sign(raw) * damped
}

/**
 * Calcule l'action armée avec hystérésis : on arme au seuil complet et on ne désarme
 * qu'en revenant nettement en arrière, ce qui évite les vibrations répétées si le doigt tremble.
 */
internal fun nextArmedAction(
    current: SwipeAction?,
    offset: Float,
    threshold: Float,
    canQueue: Boolean,
): SwipeAction? {
    val disarm = threshold * SWIPE_DISARM_RATIO
    return when {
        canQueue && offset >= threshold -> SwipeAction.Queue
        offset <= -threshold -> SwipeAction.Played
        current == SwipeAction.Queue && canQueue && offset >= disarm -> SwipeAction.Queue
        current == SwipeAction.Played && offset <= -disarm -> SwipeAction.Played
        else -> null
    }
}

/**
 * Enveloppe une ligne d'épisode avec deux gestes rapides sécurisés (la ligne revient toujours en place) :
 * - glisser franchement vers la droite : ajouter / retirer de la file d'attente ;
 * - glisser franchement vers la gauche : marquer comme écouté / non écouté.
 */
@Composable
fun SwipeableEpisodeRow(
    episode: EpisodeUi,
    queued: Boolean,
    onToggleQueue: () -> Unit,
    onTogglePlayed: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val canQueue = episode.playable || queued
    val played = episode.listening == Listening.Played
    val canQueueState by rememberUpdatedState(canQueue)
    val queuedState by rememberUpdatedState(queued)
    val playedState by rememberUpdatedState(played)
    val onToggleQueueState by rememberUpdatedState(onToggleQueue)
    val onTogglePlayedState by rememberUpdatedState(onTogglePlayed)

    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val lockSlopPx = with(density) { SWIPE_LOCK_SLOP_DP.toPx() }
    val thresholdPx = with(density) { SWIPE_THRESHOLD_DP.toPx() }
    val extraMaxPx = with(density) { SWIPE_EXTRA_MAX_DP.toPx() }

    val offset = remember(episode.id) { Animatable(0f) }
    var armed by remember(episode.id) { mutableStateOf<SwipeAction?>(null) }
    // Figés au début du geste pour éviter que le libellé ne bascule pendant le retour élastique.
    var queuedLabel by remember(episode.id) { mutableStateOf(queued) }
    var playedLabel by remember(episode.id) { mutableStateOf(played) }

    val currentOffset = offset.value
    val swiping = abs(currentOffset) > 0.5f
    val iconScale by animateFloatAsState(
        targetValue = if (armed != null) 1.05f else 0.92f,
        animationSpec = tween(120),
        label = "swipe-scale",
    )
    val labelAlpha by animateFloatAsState(
        targetValue = if (armed != null) 1f else 0.6f,
        animationSpec = tween(120),
        label = "swipe-alpha",
    )

    // Le geste est lu sur le conteneur fixe (jamais sur le calque translaté) pour éviter toute oscillation.
    Box(
        modifier = modifier
            .fillMaxWidth()
            .clipToBounds()
            .pointerInput(episode.id, lockSlopPx, thresholdPx, extraMaxPx) {
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    val pointerId = down.id
                    var totalX = 0f
                    var totalY = 0f
                    var intent = SwipeIntent.Undecided
                    var rawDrag = 0f
                    var armedAction: SwipeAction? = null
                    var settled = false

                    try {
                        while (true) {
                            val event = awaitPointerEvent()
                            val change = event.changes.firstOrNull { it.id == pointerId } ?: break
                            if (!change.pressed) {
                                if (intent == SwipeIntent.Horizontal) {
                                    val triggered = armedAction
                                    armedAction = null
                                    armed = null
                                    settled = true
                                    when (triggered) {
                                        SwipeAction.Queue -> onToggleQueueState()
                                        SwipeAction.Played -> onTogglePlayedState()
                                        null -> Unit
                                    }
                                    scope.launch { offset.animateTo(0f, SwipeResetSpring) }
                                }
                                break
                            }
                            if (change.isConsumed) break
                            val delta = change.positionChange()
                            if (intent == SwipeIntent.Undecided) {
                                totalX += delta.x
                                totalY += delta.y
                                intent = decideSwipeIntent(totalX, totalY, lockSlopPx)
                                when (intent) {
                                    SwipeIntent.Vertical -> break
                                    SwipeIntent.Horizontal -> {
                                        if (!canQueueState && totalX > 0f) break
                                        rawDrag = 0f
                                        armedAction = null
                                        armed = null
                                        queuedLabel = queuedState
                                        playedLabel = playedState
                                        scope.launch { offset.stop() }
                                        change.consume()
                                    }
                                    SwipeIntent.Undecided -> Unit
                                }
                            } else if (intent == SwipeIntent.Horizontal) {
                                val proposed = rawDrag + delta.x
                                rawDrag = if (!canQueueState && proposed > 0f) 0f else proposed
                                val damped = dampSwipe(rawDrag, thresholdPx, extraMaxPx)
                                val next = nextArmedAction(armedAction, damped, thresholdPx, canQueueState)
                                if (next != null && next != armedAction) {
                                    haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                                }
                                armedAction = next
                                armed = next
                                change.consume()
                                scope.launch { offset.snapTo(damped) }
                            }
                        }
                    } finally {
                        if (intent == SwipeIntent.Horizontal && !settled) {
                            armed = null
                            scope.launch { offset.animateTo(0f, SwipeResetSpring) }
                        }
                    }
                }
            },
    ) {
        if (swiping) {
            val visual = if (currentOffset > 0f) {
                SwipeVisual(
                    bg = NozcastColors.SageContainer,
                    fg = NozcastColors.OnSageContainer,
                    icon = if (queuedLabel) R.drawable.ic_close else R.drawable.ic_queue_add,
                    label = if (queuedLabel) R.string.swipe_queue_remove else R.string.swipe_queue_add,
                    align = Alignment.CenterStart,
                )
            } else {
                SwipeVisual(
                    bg = NozcastColors.SurfaceHigh,
                    fg = NozcastColors.TerracottaLight,
                    icon = R.drawable.ic_check,
                    label = if (playedLabel) R.string.swipe_mark_unplayed else R.string.swipe_mark_played,
                    align = Alignment.CenterEnd,
                )
            }
            Box(
                Modifier
                    .matchParentSize()
                    .background(visual.bg)
                    .padding(horizontal = 24.dp),
                contentAlignment = visual.align,
            ) {
                Row(
                    Modifier.graphicsLayer {
                        scaleX = iconScale
                        scaleY = iconScale
                        alpha = labelAlpha
                    },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(painterResource(visual.icon), contentDescription = null, Modifier.size(20.dp), tint = visual.fg)
                    Text(
                        stringResource(visual.label),
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = visual.fg,
                    )
                }
            }
        }
        Box(
            Modifier
                .fillMaxWidth()
                .graphicsLayer { translationX = offset.value }
                // Fond opaque uniquement pendant le glissement pour préserver la transparence organique au repos.
                .then(if (swiping) Modifier.background(MaterialTheme.colorScheme.background) else Modifier),
        ) {
            content()
        }
    }
}

private data class SwipeVisual(
    val bg: Color,
    val fg: Color,
    val icon: Int,
    val label: Int,
    val align: Alignment,
)
