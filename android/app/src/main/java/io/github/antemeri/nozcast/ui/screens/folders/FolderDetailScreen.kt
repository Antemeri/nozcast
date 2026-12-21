package io.github.antemeri.nozcast.ui.screens.folders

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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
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
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.SwipeableEpisodeRow
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private const val LOAD_AHEAD = 10

@Composable
fun FolderDetailScreen(
    state: FolderDetailUiState,
    allPodcasts: List<PodcastUi>,
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onTogglePlayed: (EpisodeUi) -> Unit,
    onAddPodcast: (Long) -> Unit,
    onRemovePodcast: (Long) -> Unit,
    onRename: (String) -> Unit,
    onDelete: () -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    var renaming by rememberSaveable { mutableStateOf(false) }
    var deleting by rememberSaveable { mutableStateOf(false) }
    var pickingPodcast by rememberSaveable { mutableStateOf(false) }

    val available = remember(allPodcasts, state.podcasts) {
        val inFolder = state.podcasts.mapTo(HashSet()) { it.id }
        allPodcasts.filterNot { it.id in inFolder }
    }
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
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        ActionIcon(
                            R.drawable.ic_back,
                            stringResource(R.string.action_back),
                            onBack,
                            Modifier.offset(x = (-12).dp),
                        )
                        Row {
                            TextButton(onClick = { renaming = true }) {
                                Text(stringResource(R.string.action_rename))
                            }
                            TextButton(onClick = { deleting = true }) {
                                Text(stringResource(R.string.action_delete))
                            }
                        }
                    }
                    Text(
                        state.name.ifBlank { stringResource(R.string.folders_title) },
                        Modifier.padding(top = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                }
            }
            if (state.error != null) {
                item(key = "error") {
                    val modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp)
                    if (state.podcasts.isEmpty()) ErrorPanel(state.error, onRefresh, onOpenSettings, modifier)
                    else ErrorBanner(state.error, onRefresh, modifier)
                }
            }
            if (state.loading && state.podcasts.isEmpty()) {
                item(key = "loading") { LoadingPanel() }
            }
            item(key = "podcasts-header") {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(start = 18.dp, top = 8.dp, end = 10.dp, bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        stringResource(R.string.folder_podcasts_section),
                        Modifier.semantics { heading() },
                        style = MaterialTheme.typography.titleMedium,
                    )
                    if (available.isNotEmpty()) {
                        TextButton(onClick = { pickingPodcast = true }) {
                            Text(stringResource(R.string.folder_add_podcast))
                        }
                    }
                }
            }
            if (state.podcasts.isEmpty() && !state.loading) {
                item(key = "empty-podcasts") {
                    Text(
                        stringResource(R.string.folder_empty_podcasts),
                        Modifier.padding(horizontal = 18.dp, vertical = 8.dp),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            items(state.podcasts, key = { "pod-${it.id}" }) { podcast ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable { onOpenPodcast(podcast.id) }
                        .padding(start = 18.dp, top = 6.dp, end = 8.dp, bottom = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    CoverArt(podcast.cover, bubbleShape(14.dp, 5.dp), tagSize = 16.dp, Modifier.size(44.dp))
                    Text(
                        podcast.title,
                        Modifier.weight(1f),
                        style = MaterialTheme.typography.titleSmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    ActionIcon(
                        R.drawable.ic_close,
                        stringResource(R.string.folder_remove_podcast),
                        onClick = { onRemovePodcast(podcast.id) },
                        tint = NozcastColors.TextSecondary,
                    )
                }
            }
            if (state.episodes.isNotEmpty()) {
                item(key = "episodes-header") {
                    HorizontalDivider(Modifier.padding(vertical = 10.dp), color = NozcastColors.Divider)
                    Text(
                        stringResource(R.string.folder_episodes_section),
                        Modifier
                            .padding(horizontal = 18.dp, vertical = 6.dp)
                            .semantics { heading() },
                        style = MaterialTheme.typography.titleMedium,
                    )
                }
                itemsIndexed(state.episodes, key = { _, ep -> "ep-${ep.id}" }) { index, episode ->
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
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }

    if (renaming) {
        FolderNameDialog(
            title = stringResource(R.string.action_rename),
            initial = state.name,
            confirmLabel = stringResource(R.string.bookmark_save),
            onConfirm = { name -> renaming = false; onRename(name) },
            onDismiss = { renaming = false },
        )
    }
    if (deleting) {
        AlertDialog(
            onDismissRequest = { deleting = false },
            title = { Text(stringResource(R.string.folder_delete_title)) },
            text = { Text(stringResource(R.string.folder_delete_confirm)) },
            confirmButton = {
                TextButton(onClick = { deleting = false; onDelete() }) {
                    Text(stringResource(R.string.action_delete))
                }
            },
            dismissButton = {
                TextButton(onClick = { deleting = false }) {
                    Text(stringResource(R.string.action_cancel))
                }
            },
            containerColor = NozcastColors.SurfaceHigh,
        )
    }
    if (pickingPodcast) {
        NozcastSheet(onDismiss = { pickingPodcast = false }) { close ->
            Column(Modifier.padding(top = 18.dp, bottom = 16.dp)) {
                Text(
                    stringResource(R.string.folder_add_podcast),
                    Modifier.padding(horizontal = 24.dp, vertical = 6.dp).semantics { heading() },
                    style = MaterialTheme.typography.titleMedium,
                )
                HorizontalDivider(Modifier.padding(vertical = 8.dp), color = NozcastColors.Divider)
                LazyColumn {
                    items(available, key = { it.id }) { podcast ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clickable { onAddPodcast(podcast.id); close() }
                                .padding(horizontal = 24.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            CoverArt(podcast.cover, bubbleShape(12.dp, 4.dp), tagSize = 14.dp, Modifier.size(38.dp))
                            Text(
                                podcast.title,
                                style = MaterialTheme.typography.bodyLarge,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        }
    }
}
