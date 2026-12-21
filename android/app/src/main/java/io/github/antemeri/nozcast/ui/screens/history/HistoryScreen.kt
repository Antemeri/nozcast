package io.github.antemeri.nozcast.ui.screens.history

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.SwipeableEpisodeRow
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

private const val LOAD_AHEAD = 10

@Composable
fun HistoryScreen(
    state: HistoryUiState,
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseTab: (HistoryTab) -> Unit,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onTogglePlayed: (EpisodeUi) -> Unit,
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
                        stringResource(R.string.history_title),
                        Modifier.padding(top = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    Row(
                        Modifier.padding(top = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        HistoryTab.entries.forEach { tab ->
                            NozcastChip(
                                label = stringResource(tab.label),
                                selected = state.tab == tab,
                                onClick = { onChooseTab(tab) },
                            )
                        }
                    }
                }
            }
            itemsIndexed(state.episodes, key = { _, ep -> ep.id }) { index, episode ->
                val queued = shelf.isQueued(episode.id)
                SwipeableEpisodeRow(
                    episode = episode,
                    queued = queued,
                    onToggleQueue = { onToggleQueue(episode) },
                    onTogglePlayed = { onTogglePlayed(episode) },
                ) {
                    CoverEpisodeRow(
                        episode = episode,
                        index = index,
                        queued = queued,
                        copy = shelf.copy(episode.id),
                        onPlay = { onPlay(episode) },
                        onOpen = { onOpenEpisode(episode) },
                        onMenu = { onOpenMenu(episode) },
                        showPodcast = true,
                        playable = episode.playable,
                    )
                }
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
                            if (state.tab == HistoryTab.Played) R.string.history_empty_played
                            else R.string.history_empty_in_progress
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

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun HistoryPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            HistoryScreen(
                state = HistoryUiState(tab = HistoryTab.InProgress, episodes = SampleData.resume, loading = false),
                shelf = SampleData.shelf,
                contentPadding = PaddingValues(0.dp),
                onBack = {},
                onChooseTab = {},
                onRefresh = {},
                onLoadMore = {},
                onPlay = {},
                onOpenEpisode = {},
                onOpenMenu = {},
                onToggleQueue = {},
                onTogglePlayed = {},
                onOpenSettings = {},
            )
        }
    }
}
