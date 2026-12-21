package io.github.antemeri.nozcast.ui.screens.episode

import androidx.annotation.DrawableRes
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.actionText
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Panneau ouvert par « ⋯ » ou par un appui long : tout ce qu'on peut faire d'un épisode. */
@Composable
fun EpisodeSheet(
    episode: EpisodeUi,
    shelf: ShelfUi,
    onDismiss: () -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onToggleDownload: (EpisodeUi) -> Unit,
    onTogglePlayed: ((EpisodeUi) -> Unit)? = null,
    onToggleDismiss: ((EpisodeUi) -> Unit)? = null,
    onMarkOlderPlayed: ((EpisodeUi) -> Unit)? = null,
    onAddToPlaylist: ((EpisodeUi) -> Unit)? = null,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onShare: ((EpisodeUi) -> Unit)? = null,
) {
    var confirmOlder by rememberSaveable { mutableStateOf(false) }
    NozcastSheet(onDismiss) { close ->
        Content(
            episode, shelf,
            onToggleQueue = { onToggleQueue(episode); close() },
            onToggleDownload = { onToggleDownload(episode); close() },
            onTogglePlayed = onTogglePlayed?.let { toggle -> { toggle(episode); close() } },
            onToggleDismiss = onToggleDismiss?.let { toggle -> { toggle(episode); close() } },
            onMarkOlderPlayed = onMarkOlderPlayed?.let { { confirmOlder = true } },
            onAddToPlaylist = onAddToPlaylist?.let { add -> { add(episode); close() } },
            onOpenEpisode = { onOpenEpisode(episode); close() },
            onOpenPodcast = { onOpenPodcast(episode.podcastId); close() },
            onShare = onShare?.let { share -> { share(episode); close() } },
        )
        if (confirmOlder && onMarkOlderPlayed != null) {
            AlertDialog(
                onDismissRequest = { confirmOlder = false },
                title = { Text(stringResource(R.string.action_mark_older_played)) },
                text = { Text(stringResource(R.string.mark_older_confirm)) },
                confirmButton = {
                    TextButton(onClick = { confirmOlder = false; onMarkOlderPlayed(episode); close() }) {
                        Text(stringResource(R.string.action_confirm))
                    }
                },
                dismissButton = {
                    TextButton(onClick = { confirmOlder = false }) {
                        Text(stringResource(R.string.action_cancel))
                    }
                },
                containerColor = NozcastColors.SurfaceHigh,
            )
        }
    }
}

@Composable
private fun Content(
    episode: EpisodeUi,
    shelf: ShelfUi,
    onToggleQueue: () -> Unit,
    onToggleDownload: () -> Unit,
    onTogglePlayed: (() -> Unit)? = null,
    onToggleDismiss: (() -> Unit)? = null,
    onMarkOlderPlayed: (() -> Unit)? = null,
    onAddToPlaylist: (() -> Unit)? = null,
    onOpenEpisode: () -> Unit,
    onOpenPodcast: () -> Unit,
    onShare: (() -> Unit)? = null,
) {
    Column(Modifier.verticalScroll(rememberScrollState()).padding(top = 18.dp, bottom = 12.dp)) {
        Row(
            Modifier.padding(horizontal = 22.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            CoverArt(episode.cover, bubbleShape(16.dp, 6.dp), tagSize = 18.dp, Modifier.size(54.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    episode.title,
                    Modifier.semantics { heading() },
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    episode.podcastTitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        HorizontalDivider(Modifier.padding(vertical = 12.dp), color = NozcastColors.Divider)
        val queued = shelf.isQueued(episode.id)
        val copy = shelf.copy(episode.id)
        // Le serveur ne peut pas donner un audio qu'il n'a pas. Retirer reste toujours possible.
        if (episode.playable || queued) {
            Line(
                if (queued) R.drawable.ic_close else R.drawable.ic_queue_add,
                stringResource(if (queued) R.string.action_queue_remove else R.string.action_queue_add),
                onToggleQueue,
            )
        }
        if (episode.downloaded || copy != null) {
            Line(
                if (copy?.done == true) R.drawable.ic_phone else R.drawable.ic_download,
                copy.actionText(), onToggleDownload,
            )
        }
        if (onTogglePlayed != null) {
            val played = episode.listening == Listening.Played
            Line(
                R.drawable.ic_check,
                stringResource(if (played) R.string.action_mark_unplayed else R.string.action_mark_played),
                onTogglePlayed,
            )
        }
        if (onToggleDismiss != null) {
            Line(
                if (episode.dismissed) R.drawable.ic_check else R.drawable.ic_close,
                stringResource(if (episode.dismissed) R.string.action_restore else R.string.action_dismiss_episode),
                onToggleDismiss,
            )
        }
        if (onMarkOlderPlayed != null) {
            Line(R.drawable.ic_check, stringResource(R.string.action_mark_older_played), onMarkOlderPlayed)
        }
        if (onAddToPlaylist != null) {
            Line(R.drawable.ic_queue, stringResource(R.string.playlist_add_to), onAddToPlaylist)
        }
        Line(R.drawable.ic_chevron_right, stringResource(R.string.action_open_episode), onOpenEpisode)
        Line(R.drawable.ic_library, stringResource(R.string.action_open_podcast), onOpenPodcast)
        if (onShare != null) {
            Line(R.drawable.ic_share, stringResource(R.string.action_share), onShare)
        }
    }
}

@Composable
internal fun Line(@DrawableRes icon: Int, text: String, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button, onClick = onClick)
            .heightIn(min = 54.dp)
            .padding(horizontal = 24.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(18.dp),
    ) {
        Icon(painterResource(icon), contentDescription = null, Modifier.size(22.dp), NozcastColors.TextSecondary)
        Text(text, style = MaterialTheme.typography.bodyLarge)
    }
}

/** Seule la copie du téléphone disparaît : on le dit avant, pour ne laisser aucun doute. */
@Composable
fun RemoveCopyDialog(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.phone_remove_title)) },
        text = { Text(stringResource(R.string.phone_remove_text)) },
        confirmButton = { TextButton(onConfirm) { Text(stringResource(R.string.action_remove)) } },
        dismissButton = { TextButton(onDismiss) { Text(stringResource(R.string.action_cancel)) } },
        containerColor = NozcastColors.SurfaceHigh,
    )
}

@Preview(widthDp = 390)
@Composable
private fun EpisodeSheetPreview() {
    NozcastTheme {
        Surface {
            Content(
                episode = SampleData.resume[1],
                shelf = SampleData.shelf,
                onToggleQueue = {},
                onToggleDownload = {},
                onTogglePlayed = {},
                onToggleDismiss = {},
                onMarkOlderPlayed = {},
                onAddToPlaylist = {},
                onOpenEpisode = {},
                onOpenPodcast = {},
            )
        }
    }
}
