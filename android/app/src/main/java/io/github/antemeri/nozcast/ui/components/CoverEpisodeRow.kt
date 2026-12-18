package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.format.episodeFacts
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Un épisode avec sa pochette, pour les listes qui mélangent plusieurs podcasts. */
@Composable
fun CoverEpisodeRow(
    episode: EpisodeUi,
    index: Int,
    queued: Boolean,
    copy: PhoneCopy?,
    onPlay: () -> Unit,
    onOpen: () -> Unit,
    onMenu: () -> Unit,
    showPodcast: Boolean = false,
    playable: Boolean = true,
) {
    val corners = PinchedCorner.entries
    Row(
        Modifier
            .fillMaxWidth()
            .combinedClickable(
                onClickLabel = stringResource(R.string.action_open_episode),
                onLongClickLabel = stringResource(R.string.action_more),
                onLongClick = onMenu,
                onClick = onOpen,
            )
            .padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(
            episode.cover, bubbleShape(17.dp, 6.dp, corners[index % corners.size]), tagSize = 18.dp,
            Modifier.size(56.dp),
        )
        Column(Modifier.weight(1f).padding(start = 12.dp)) {
            val dimmed = episode.listening == Listening.Played || !playable
            Text(
                episode.title,
                style = MaterialTheme.typography.titleSmall,
                color = if (dimmed) NozcastColors.TextTertiary else NozcastColors.Text,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (showPodcast) {
                Text(
                    episode.podcastTitle,
                    Modifier.padding(top = 2.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Text(
                episodeFacts(episode),
                Modifier.padding(top = 2.dp),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            EpisodeMarks(queued, copy, Modifier.padding(top = 3.dp))
            if (episode.listening == Listening.InProgress) {
                ListeningBar(episode.progress, Modifier.padding(top = 6.dp, end = 20.dp).fillMaxWidth())
            }
        }
        ActionIcon(
            R.drawable.ic_more, stringResource(R.string.action_more), onMenu,
            iconSize = 20.dp, tint = NozcastColors.TextSecondary,
        )
        if (playable) {
            PebbleButton(
                painterResource(R.drawable.ic_play), stringResource(R.string.action_play_episode, episode.title),
                onPlay,
                size = 44.dp, iconSize = 16.dp, shape = Pebbles.at(index % 3),
                containerColor = NozcastColors.Text, contentColor = NozcastColors.Background,
            )
        }
    }
}
