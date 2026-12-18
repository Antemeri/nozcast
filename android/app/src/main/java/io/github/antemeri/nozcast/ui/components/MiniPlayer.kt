package io.github.antemeri.nozcast.ui.components

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.model.PlayerStatus
import io.github.antemeri.nozcast.ui.model.PlayerUiState
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.bubbleShape
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/** Bandeau de lecture posé au-dessus de la barre du bas. Un appui ouvre le lecteur. */
@Composable
fun MiniPlayer(
    state: PlayerUiState,
    positionMs: () -> Long,
    timerSeconds: Int?,
    onOpen: () -> Unit,
    onTogglePlaying: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val openLabel = stringResource(R.string.action_open_player)
    Surface(
        onClick = onOpen,
        modifier = modifier
            .fillMaxWidth()
            .semantics { onClick(label = openLabel, action = null) },
        shape = MaterialTheme.shapes.medium,
        color = rememberCoverTint(state.episode.cover),
        contentColor = NozcastColors.Text,
    ) {
        Box {
            Row(
                Modifier.heightIn(min = 62.dp).padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                CoverArt(
                    state.episode.cover, bubbleShape(14.dp, 5.dp), tagSize = 16.dp,
                    Modifier.size(46.dp),
                )
                Column(Modifier.weight(1f).padding(vertical = 8.dp)) {
                    Text(
                        state.episode.title,
                        style = MaterialTheme.typography.titleSmall.copy(fontSize = 14.sp, lineHeight = 18.sp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val message = state.status.message()
                    if (message != null) {
                        Subtitle(stringResource(message))
                    } else if (timerSeconds != null) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Icon(
                                painterResource(R.drawable.ic_moon),
                                contentDescription = null,
                                Modifier.size(12.dp),
                                tint = NozcastColors.OnSageContainer,
                            )
                            Subtitle(stringResource(R.string.timer_remaining, formatClock(timerSeconds)))
                        }
                    } else {
                        Subtitle(state.episode.podcastTitle)
                    }
                }
                ActionIcon(
                    if (state.playing) R.drawable.ic_pause else R.drawable.ic_play,
                    stringResource(if (state.playing) R.string.action_pause else R.string.action_play),
                    onTogglePlaying,
                    iconSize = 24.dp,
                )
            }
            MiniWave(
                progress = {
                    val duration = state.episode.durationSeconds
                    if (duration > 0) positionMs() / 1000f / duration else 0f
                },
                Modifier
                    .align(Alignment.BottomStart)
                    .fillMaxWidth()
                    .padding(start = 12.dp, end = 12.dp, bottom = 3.dp),
                moving = state.moving,
            )
        }
    }
}

/** Phrase à afficher quand la lecture attend ou échoue. */
@StringRes
fun PlayerStatus.message(): Int? = when (this) {
    PlayerStatus.Ok -> null
    PlayerStatus.Loading -> R.string.player_loading
    PlayerStatus.Reconnecting -> R.string.player_reconnecting
    PlayerStatus.Failed -> R.string.player_failed
}

@Composable
private fun Subtitle(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.bodySmall.tabularNumbers(),
        color = NozcastColors.OnTintSecondary,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
    )
}

@Preview
@Composable
private fun MiniPlayerPreview() {
    NozcastTheme { MiniPlayer(SampleData.player, { 2_472_000 }, timerSeconds = 1122, onOpen = {}, onTogglePlaying = {}) }
}
