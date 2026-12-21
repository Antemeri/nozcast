package io.github.antemeri.nozcast.ui.screens.playlists

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.PebbleButton
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles

@Composable
fun PlaylistDetailScreen(
    state: PlaylistDetailUiState,
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onPlayAll: (List<EpisodeUi>) -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onMove: (Int, Int) -> Unit,
    onRemoveEpisode: (Long) -> Unit,
    onRename: (String) -> Unit,
    onDelete: () -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    var renaming by rememberSaveable { mutableStateOf(false) }
    var deleting by rememberSaveable { mutableStateOf(false) }
    val playable = state.episodes.filter { it.playable || shelf.copy(it.id)?.done == true }

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Podcast, NozcastColors.Tint)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        ActionIcon(
                            R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                            Modifier.offset(x = (-12).dp),
                        )
                        Spacer(Modifier.weight(1f))
                        TextButton(onClick = { renaming = true }) { Text(stringResource(R.string.playlist_rename)) }
                        TextButton(onClick = { deleting = true }) { Text(stringResource(R.string.playlist_delete)) }
                    }
                    Text(
                        state.name.ifBlank { stringResource(R.string.playlists_title) },
                        Modifier.semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            pluralStringResource(R.plurals.episode_count, state.episodes.size, state.episodes.size),
                            Modifier.weight(1f),
                            style = MaterialTheme.typography.bodyMedium,
                            color = NozcastColors.OnTintSecondary,
                        )
                        if (playable.isNotEmpty()) {
                            PebbleButton(
                                painterResource(R.drawable.ic_play),
                                stringResource(R.string.playlist_play_all),
                                onClick = { onPlayAll(playable) },
                                shape = Pebbles.C,
                            )
                        }
                    }
                }
            }
            when {
                state.error != null && state.episodes.isEmpty() -> item {
                    ErrorPanel(state.error, onRefresh, onOpenSettings, Modifier.padding(18.dp))
                }
                state.loading && state.episodes.isEmpty() -> item { LoadingPanel() }
                state.episodes.isEmpty() -> item {
                    Text(
                        stringResource(R.string.playlist_detail_empty),
                        Modifier.padding(horizontal = 18.dp, vertical = 16.dp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            itemsIndexed(state.episodes, key = { _, ep -> ep.id }) { index, ep ->
                val copy = shelf.copy(ep.id)
                Column {
                    CoverEpisodeRow(
                        episode = ep,
                        index = index,
                        queued = shelf.isQueued(ep.id),
                        copy = copy,
                        onPlay = { onPlay(ep) },
                        onOpen = { onOpenEpisode(ep) },
                        onMenu = { onOpenMenu(ep) },
                        showPodcast = true,
                        playable = ep.playable || copy?.done == true,
                    )
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 18.dp),
                        horizontalArrangement = Arrangement.End,
                    ) {
                        if (index > 0) {
                            TextButton(onClick = { onMove(index, index - 1) }) {
                                Text(stringResource(R.string.action_move_up))
                            }
                        }
                        if (index < state.episodes.lastIndex) {
                            TextButton(onClick = { onMove(index, index + 1) }) {
                                Text(stringResource(R.string.action_move_down))
                            }
                        }
                        TextButton(onClick = { onRemoveEpisode(ep.id) }) {
                            Text(stringResource(R.string.action_remove))
                        }
                    }
                    HorizontalDivider(Modifier.padding(horizontal = 18.dp), color = NozcastColors.Divider)
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }

    if (renaming) {
        PlaylistNameDialog(
            title = R.string.playlist_rename_title,
            initial = state.name,
            confirmLabel = R.string.action_ok,
            onConfirm = { newName -> renaming = false; onRename(newName) },
            onDismiss = { renaming = false },
        )
    }
    if (deleting) {
        AlertDialog(
            onDismissRequest = { deleting = false },
            title = { Text(stringResource(R.string.playlist_delete_title)) },
            text = { Text(stringResource(R.string.playlist_delete_text, state.name)) },
            confirmButton = {
                TextButton(onClick = { deleting = false; onDelete() }) {
                    Text(stringResource(R.string.playlist_delete))
                }
            },
            dismissButton = {
                TextButton(onClick = { deleting = false }) { Text(stringResource(R.string.action_cancel)) }
            },
            containerColor = NozcastColors.SurfaceHigh,
        )
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun PlaylistDetailPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            PlaylistDetailScreen(
                state = PlaylistDetailUiState(
                    id = 1, name = "Course du matin", episodes = SampleData.resume, loading = false,
                ),
                shelf = SampleData.shelf,
                contentPadding = PaddingValues(0.dp),
                onBack = {}, onRefresh = {}, onPlayAll = {}, onPlay = {}, onOpenEpisode = {},
                onOpenMenu = {}, onMove = { _, _ -> }, onRemoveEpisode = {}, onRename = {}, onDelete = {},
                onOpenSettings = {},
            )
        }
    }
}
