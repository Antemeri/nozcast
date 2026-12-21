package io.github.antemeri.nozcast.ui.screens.playlists

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Playlist
import io.github.antemeri.nozcast.ui.components.ActionButton
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

@Composable
fun PlaylistsScreen(
    state: PlaylistsUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onCreate: (String) -> Unit,
    onOpenPlaylist: (Long) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    var creating by rememberSaveable { mutableStateOf(false) }

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        ActionIcon(
                            R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                            Modifier.offset(x = (-12).dp),
                        )
                        Spacer(Modifier.weight(1f))
                        ActionButton(stringResource(R.string.playlist_new), onClick = { creating = true })
                    }
                    Text(
                        stringResource(R.string.playlists_title),
                        Modifier.semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                }
            }
            when {
                state.error != null && state.playlists.isEmpty() -> item {
                    ErrorPanel(state.error, onRefresh, onOpenSettings, Modifier.padding(18.dp))
                }
                state.loading && state.playlists.isEmpty() -> item { LoadingPanel() }
                state.playlists.isEmpty() -> item {
                    Text(
                        stringResource(R.string.playlists_empty),
                        Modifier.padding(horizontal = 18.dp, vertical = 16.dp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            items(state.playlists, key = { it.id }) { playlist ->
                PlaylistRow(playlist, onClick = { onOpenPlaylist(playlist.id) })
                HorizontalDivider(Modifier.padding(horizontal = 18.dp), color = NozcastColors.Divider)
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }

    if (creating) {
        PlaylistNameDialog(
            title = R.string.playlist_create_title,
            initial = "",
            confirmLabel = R.string.playlist_create_action,
            onConfirm = { name -> creating = false; onCreate(name) },
            onDismiss = { creating = false },
        )
    }
}

@Composable
private fun PlaylistRow(playlist: Playlist, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .heightIn(min = 60.dp)
            .padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Icon(
            painterResource(R.drawable.ic_queue),
            contentDescription = null,
            Modifier.size(22.dp),
            tint = NozcastColors.TerracottaLight,
        )
        Column(Modifier.weight(1f)) {
            Text(
                playlist.name,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                pluralStringResource(R.plurals.episode_count, playlist.episodeCount, playlist.episodeCount),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Icon(
            painterResource(R.drawable.ic_chevron_right),
            contentDescription = null,
            Modifier.size(16.dp),
            tint = NozcastColors.TextSecondary,
        )
    }
}

@Composable
internal fun PlaylistNameDialog(
    title: Int,
    initial: String,
    confirmLabel: Int,
    onConfirm: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    var text by rememberSaveable { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(title)) },
        text = {
            OutlinedTextField(
                value = text,
                onValueChange = { text = it },
                singleLine = true,
                placeholder = { Text(stringResource(R.string.playlist_name_hint)) },
            )
        },
        confirmButton = {
            TextButton(onClick = { onConfirm(text) }, enabled = text.trim().isNotEmpty()) {
                Text(stringResource(confirmLabel))
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) }
        },
        containerColor = NozcastColors.SurfaceHigh,
    )
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun PlaylistsPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            PlaylistsScreen(
                state = PlaylistsUiState(
                    playlists = listOf(Playlist(1, "Course du matin", 6), Playlist(2, "Trajets", 3)),
                ),
                contentPadding = PaddingValues(0.dp),
                onBack = {}, onRefresh = {}, onCreate = {}, onOpenPlaylist = {}, onOpenSettings = {},
            )
        }
    }
}
