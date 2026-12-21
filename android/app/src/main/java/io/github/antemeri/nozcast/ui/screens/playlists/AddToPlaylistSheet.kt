package io.github.antemeri.nozcast.ui.screens.playlists

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Playlist
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.screens.episode.Line
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Panneau pour ajouter un épisode à une playlist existante ou nouvellement créée. */
@Composable
fun AddToPlaylistSheet(
    playlists: List<Playlist>,
    loading: Boolean,
    onDismiss: () -> Unit,
    onSelect: (Long) -> Unit,
    onCreateAndAdd: (String) -> Unit,
) {
    var creating by rememberSaveable { mutableStateOf(false) }

    NozcastSheet(onDismiss) { close ->
        Column(Modifier.verticalScroll(rememberScrollState()).padding(top = 18.dp, bottom = 16.dp)) {
            Text(
                stringResource(R.string.playlist_add_to),
                Modifier.padding(horizontal = 24.dp).semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            HorizontalDivider(Modifier.padding(vertical = 12.dp), color = NozcastColors.Divider)
            if (loading && playlists.isEmpty()) {
                LoadingPanel()
            } else {
                playlists.forEach { playlist ->
                    Line(R.drawable.ic_queue, playlist.name) {
                        onSelect(playlist.id)
                        close()
                    }
                }
            }
            Line(R.drawable.ic_queue_add, stringResource(R.string.playlist_new)) {
                creating = true
            }
        }
        if (creating) {
            PlaylistNameDialog(
                title = R.string.playlist_create_title,
                initial = "",
                confirmLabel = R.string.playlist_create_action,
                onConfirm = { name ->
                    creating = false
                    onCreateAndAdd(name)
                    close()
                },
                onDismiss = { creating = false },
            )
        }
    }
}
