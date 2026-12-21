package io.github.antemeri.nozcast.ui.screens.inbox

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.episodeFacts
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private const val LOAD_AHEAD = 10

@Composable
fun InboxScreen(
    state: InboxUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseTab: (InboxTab) -> Unit,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onQueue: (EpisodeUi) -> Unit,
    onDismissEpisode: (EpisodeUi) -> Unit,
    onRestoreEpisode: (EpisodeUi) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            info.totalItemsCount > 0 && last >= info.totalItemsCount - LOAD_AHEAD
        }
    }
    LaunchedEffect(nearEnd, state.hasMore, state.loading) {
        if (nearEnd && state.hasMore && !state.loading) onLoadMore()
    }

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item(key = "header") {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 10.dp),
                ) {
                    ActionIcon(
                        R.drawable.ic_back,
                        stringResource(R.string.action_back),
                        onBack,
                        Modifier.offset(x = (-12).dp),
                    )
                    Text(
                        stringResource(R.string.inbox_title),
                        Modifier.padding(top = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    Text(
                        stringResource(R.string.inbox_lead),
                        Modifier.padding(top = 4.dp),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Row(
                        Modifier.padding(top = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        InboxTab.entries.forEach { tab ->
                            val countSuffix = if (state.tab == tab && !state.loading) " (${state.total})" else ""
                            NozcastChip(
                                label = stringResource(tab.label) + countSuffix,
                                selected = state.tab == tab,
                                onClick = { onChooseTab(tab) },
                            )
                        }
                    }
                }
            }
            itemsIndexed(state.episodes, key = { _, ep -> ep.id }) { index, episode ->
                TriageRow(
                    episode = episode,
                    index = index,
                    dismissed = state.tab == InboxTab.Dismissed,
                    onOpen = { onOpenEpisode(episode) },
                    onPlay = { onPlay(episode) },
                    onQueue = { onQueue(episode) },
                    onDismiss = { onDismissEpisode(episode) },
                    onRestore = { onRestoreEpisode(episode) },
                )
            }
            item(key = "footer") {
                val modifier = Modifier.padding(horizontal = 18.dp, vertical = 16.dp)
                when {
                    state.error != null && state.episodes.isEmpty() ->
                        ErrorPanel(state.error, onRefresh, onOpenSettings, modifier)
                    state.error != null -> ErrorBanner(state.error, onRefresh, modifier)
                    state.loading -> LoadingPanel()
                    state.episodes.isEmpty() -> Text(
                        stringResource(
                            if (state.tab == InboxTab.Dismissed) R.string.inbox_empty_dismissed
                            else R.string.inbox_empty_to_triage
                        ),
                        modifier,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

@Composable
private fun TriageRow(
    episode: EpisodeUi,
    index: Int,
    dismissed: Boolean,
    onOpen: () -> Unit,
    onPlay: () -> Unit,
    onQueue: () -> Unit,
    onDismiss: () -> Unit,
    onRestore: () -> Unit,
) {
    val corner = PinchedCorner.entries[index % PinchedCorner.entries.size]
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onOpen)
            .padding(start = 18.dp, top = 10.dp, end = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CoverArt(episode.cover, bubbleShape(16.dp, 6.dp, corner), tagSize = 18.dp, Modifier.size(56.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                episode.title,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                episode.podcastTitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                episodeFacts(episode),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (dismissed) {
            TextButton(onClick = onRestore) {
                Text(stringResource(R.string.action_restore))
            }
        } else {
            if (episode.playable) {
                ActionIcon(
                    R.drawable.ic_queue_add,
                    stringResource(R.string.action_queue_add),
                    onQueue,
                    tint = NozcastColors.Sage,
                )
            }
            ActionIcon(
                R.drawable.ic_close,
                stringResource(R.string.action_dismiss_episode),
                onDismiss,
                tint = NozcastColors.TextSecondary,
            )
            if (episode.playable) {
                ActionIcon(
                    R.drawable.ic_play,
                    stringResource(R.string.action_play),
                    onPlay,
                    tint = NozcastColors.TerracottaLight,
                )
            }
        }
    }
}
