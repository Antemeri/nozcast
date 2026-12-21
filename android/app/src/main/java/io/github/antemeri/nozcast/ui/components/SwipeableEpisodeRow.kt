package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/**
 * Enveloppe une ligne d'épisode avec deux gestes rapides (la ligne revient toujours en place) :
 * - glisser vers la droite : ajouter / retirer de la file d'attente ;
 * - glisser vers la gauche : marquer comme écouté / non écouté.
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
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val state = rememberSwipeToDismissBoxState()

    SwipeToDismissBox(
        state = state,
        modifier = modifier,
        enableDismissFromStartToEnd = canQueue,
        enableDismissFromEndToStart = true,
        onDismiss = { direction ->
            haptics.performHapticFeedback(HapticFeedbackType.LongPress)
            when (direction) {
                SwipeToDismissBoxValue.StartToEnd -> if (canQueue) onToggleQueue()
                SwipeToDismissBoxValue.EndToStart -> onTogglePlayed()
                SwipeToDismissBoxValue.Settled -> Unit
            }
            scope.launch { state.reset() }
        },
        backgroundContent = {
            val direction = state.dismissDirection
            val (bg, fg, icon, label, align) = when (direction) {
                SwipeToDismissBoxValue.StartToEnd -> SwipeVisual(
                    bg = NozcastColors.SageContainer,
                    fg = NozcastColors.OnSageContainer,
                    icon = if (queued) R.drawable.ic_close else R.drawable.ic_queue_add,
                    label = if (queued) R.string.swipe_queue_remove else R.string.swipe_queue_add,
                    align = Alignment.CenterStart,
                )
                SwipeToDismissBoxValue.EndToStart -> SwipeVisual(
                    bg = NozcastColors.SurfaceHigh,
                    fg = NozcastColors.TerracottaLight,
                    icon = R.drawable.ic_check,
                    label = if (played) R.string.swipe_mark_unplayed else R.string.swipe_mark_played,
                    align = Alignment.CenterEnd,
                )
                SwipeToDismissBoxValue.Settled -> SwipeVisual(
                    bg = MaterialTheme.colorScheme.background,
                    fg = NozcastColors.TextSecondary,
                    icon = R.drawable.ic_check,
                    label = R.string.swipe_mark_played,
                    align = Alignment.CenterStart,
                )
            }
            Box(
                Modifier
                    .fillMaxSize()
                    .background(bg)
                    .padding(horizontal = 24.dp),
                contentAlignment = align,
            ) {
                if (direction != SwipeToDismissBoxValue.Settled) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(painterResource(icon), contentDescription = null, Modifier.size(20.dp), tint = fg)
                        Text(
                            stringResource(label),
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.Bold,
                            color = fg,
                        )
                    }
                }
            }
        },
    ) {
        Box(Modifier.background(MaterialTheme.colorScheme.background)) {
            content()
        }
    }
}

private data class SwipeVisual(
    val bg: androidx.compose.ui.graphics.Color,
    val fg: androidx.compose.ui.graphics.Color,
    val icon: Int,
    val label: Int,
    val align: Alignment,
)
