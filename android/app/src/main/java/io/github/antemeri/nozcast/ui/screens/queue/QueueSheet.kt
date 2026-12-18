package io.github.antemeri.nozcast.ui.screens.queue

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyItemScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.format.durationText
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Panneau de la file d'attente : la voir, la réordonner avec la poignée, en retirer un épisode. */
@Composable
fun QueueSheet(
    queue: List<EpisodeUi>,
    onDismiss: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onRemove: (EpisodeUi) -> Unit,
    onReorder: (List<Long>) -> Unit,
) {
    NozcastSheet(onDismiss) { close ->
        Content(queue, onPlay = { onPlay(it); close() }, onRemove, onReorder)
    }
}

@Composable
private fun Content(
    queue: List<EpisodeUi>,
    onPlay: (EpisodeUi) -> Unit,
    onRemove: (EpisodeUi) -> Unit,
    onReorder: (List<Long>) -> Unit,
) {
    val listState = rememberLazyListState()
    val drag = remember(listState) { QueueDrag(listState, queue) }
    // La file de la base arrive ici, sauf pendant un glissement : le doigt a priorité.
    LaunchedEffect(queue) { if (drag.id == null) drag.items = queue }
    LaunchedEffect(drag.id) { drag.scrollAtEdges() }
    val items = drag.items

    Column(Modifier.fillMaxWidth().padding(top = 18.dp)) {
        Text(
            stringResource(R.string.action_queue),
            Modifier.padding(horizontal = 22.dp).semantics { heading() },
            style = MaterialTheme.typography.titleLarge,
        )
        Text(
            if (items.isEmpty()) {
                stringResource(R.string.queue_empty)
            } else {
                pluralStringResource(R.plurals.episode_count, items.size, items.size) + " · " +
                    durationText(items.sumOf { it.remainingSeconds })
            },
            Modifier.padding(start = 22.dp, top = 2.dp, end = 22.dp, bottom = if (items.isEmpty()) 28.dp else 8.dp),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        LazyColumn(state = listState, contentPadding = PaddingValues(bottom = 16.dp)) {
            items(items, key = { it.id }) { episode ->
                Row(dragStyle(drag, episode.id).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Episode(episode, onPlay = { onPlay(episode) }, Modifier.weight(1f))
                    ActionIcon(
                        R.drawable.ic_close, stringResource(R.string.action_queue_remove), { onRemove(episode) },
                        iconSize = 18.dp, tint = NozcastColors.TextSecondary,
                    )
                    Handle(episode, drag, onReorder)
                }
            }
        }
    }
}

@Composable
private fun Episode(episode: EpisodeUi, onPlay: () -> Unit, modifier: Modifier) {
    Row(
        modifier
            .clickable(onClickLabel = stringResource(R.string.action_play), onClick = onPlay)
            .padding(start = 22.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CoverArt(episode.cover, bubbleShape(13.dp, 5.dp), tagSize = 15.dp, Modifier.size(44.dp))
        Column(Modifier.weight(1f)) {
            Text(
                episode.title,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                "${episode.podcastTitle} · ${durationText(episode.remainingSeconds)}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** Poignée à glisser. TalkBack propose à la place « Monter » et « Descendre ». */
@Composable
private fun Handle(episode: EpisodeUi, drag: QueueDrag, onReorder: (List<Long>) -> Unit) {
    val haptics = LocalHapticFeedback.current
    val reorder by rememberUpdatedState(onReorder)
    val description = stringResource(R.string.action_queue_move, episode.title)
    val up = stringResource(R.string.action_move_up)
    val down = stringResource(R.string.action_move_down)

    fun shift(by: Int): Boolean {
        val ids = drag.items.map { it.id }.toMutableList()
        val from = ids.indexOf(episode.id)
        if (from < 0 || from + by !in ids.indices) return false
        ids.add(from + by, ids.removeAt(from))
        reorder(ids)
        return true
    }
    Box(
        Modifier
            .padding(end = 10.dp)
            .size(48.dp)
            .semantics {
                contentDescription = description
                customActions = listOf(
                    CustomAccessibilityAction(up) { shift(-1) },
                    CustomAccessibilityAction(down) { shift(1) },
                )
            }
            .pointerInput(episode.id) {
                detectDragGestures(
                    onDragStart = {
                        haptics.performHapticFeedback(HapticFeedbackType.GestureThresholdActivate)
                        drag.start(episode.id)
                    },
                    onDragEnd = {
                        drag.stop()
                        reorder(drag.items.map { it.id })
                    },
                    onDragCancel = drag::stop,
                ) { change, amount ->
                    change.consume() // sinon le panneau suivrait aussi le doigt
                    if (drag.move(amount.y)) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            painterResource(R.drawable.ic_drag), contentDescription = null,
            Modifier.size(22.dp), tint = NozcastColors.TextSecondary,
        )
    }
}

/** La ligne tenue se détache et suit le doigt ; les autres glissent pour lui laisser la place. */
private fun LazyItemScope.dragStyle(drag: QueueDrag, id: Long): Modifier =
    if (id != drag.id) {
        Modifier.animateItem()
    } else {
        Modifier
            .zIndex(1f)
            .graphicsLayer { translationY = drag.offset }
            .background(NozcastColors.SurfaceHigh, bubbleShape(18.dp, 7.dp))
    }

/** Glissement en cours dans la file. */
@Stable
private class QueueDrag(private val list: LazyListState, initial: List<EpisodeUi>) {
    var items by mutableStateOf(initial)

    /** Épisode tenu par le doigt. */
    var id by mutableStateOf<Long?>(null)
        private set

    /** Écart entre la place de la ligne dans la liste et celle du doigt. */
    var offset by mutableFloatStateOf(0f)
        private set

    private val held get() = list.layoutInfo.visibleItemsInfo.firstOrNull { it.key == id }

    fun start(id: Long) {
        offset = 0f
        this.id = id
    }

    fun stop() {
        id = null
        offset = 0f
    }

    /** Renvoie vrai si la ligne vient de prendre la place d'une autre. */
    fun move(by: Float): Boolean {
        offset += by
        val current = held ?: return false
        val center = current.offset + offset + current.size / 2
        val target = list.layoutInfo.visibleItemsInfo.firstOrNull {
            it.key != id && center >= it.offset && center <= it.offset + it.size
        } ?: return false
        val from = items.indexOfFirst { it.id == id }
        val to = items.indexOfFirst { it.id == target.key }
        // La liste n'a pas encore redessiné l'échange précédent : on attend.
        if (from != current.index || to != target.index) return false
        // Sans cela, la liste suivrait sa première ligne visible si c'est elle qui bouge.
        list.requestScrollToItem(list.firstVisibleItemIndex, list.firstVisibleItemScrollOffset)
        items = items.toMutableList().apply { add(to, removeAt(from)) }
        val place = if (to > from) target.offset + target.size - current.size else target.offset
        offset += current.offset - place
        return true
    }

    /** Fait défiler la liste quand la ligne tenue touche le haut ou le bas. */
    suspend fun scrollAtEdges() {
        while (id != null) {
            withFrameNanos {}
            val current = held ?: continue
            val top = current.offset + offset
            val above = top - list.layoutInfo.viewportStartOffset
            val below = top + current.size - list.layoutInfo.viewportEndOffset
            val scroll = if (above < 0) above else if (below > 0) below else continue
            move(list.scrollBy((scroll / 4).coerceIn(-18f, 18f)))
        }
    }
}

@Preview(widthDp = 390)
@Composable
private fun QueuePreview() {
    NozcastTheme { Surface { Content(SampleData.upNext, {}, {}, {}) } }
}
