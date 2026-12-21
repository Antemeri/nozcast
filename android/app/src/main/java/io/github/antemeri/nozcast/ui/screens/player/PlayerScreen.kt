package io.github.antemeri.nozcast.ui.screens.player

import androidx.annotation.DrawableRes
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.NozcastCard
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.PebbleButton
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.WavyProgressBar
import io.github.antemeri.nozcast.ui.components.currentChapterIndex
import io.github.antemeri.nozcast.ui.components.deepTint
import io.github.antemeri.nozcast.ui.components.message
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.components.rememberCoverTint
import io.github.antemeri.nozcast.ui.format.durationText
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.format.isWebLink
import io.github.antemeri.nozcast.ui.format.speedText
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PlayerUiState
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/**
 * @param positionMs fonction et non nombre : la position change sans cesse, et seule la barre de
 * progression doit alors se redessiner.
 */
@Composable
fun PlayerScreen(
    state: PlayerUiState,
    positionMs: () -> Long,
    timerSeconds: Int?,
    timerAuto: Boolean,
    onCollapse: () -> Unit,
    onOpenTimer: () -> Unit,
    onTogglePlaying: () -> Unit,
    onSkip: (Int) -> Unit,
    onSeek: (Long) -> Unit,
    onNextSpeed: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: () -> Unit,
    onPhone: Boolean,
    onOpenQueue: () -> Unit,
    onOpenMenu: () -> Unit,
    chapters: List<Chapter> = emptyList(),
    onOpenChapters: (() -> Unit)? = null,
    onShare: (() -> Unit)? = null,
    onAddBookmark: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val episode = state.episode
    val tint = rememberCoverTint(episode.cover)
    val scroll = rememberScrollState()

    Surface(modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Box {
            // Défile seulement si tout ne tient pas : petit écran ou grande police.
            Column(
                Modifier
                    .verticalScroll(scroll)
                    .organicBackground(OrganicBlob.Player, tint)
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .padding(horizontal = 20.dp, vertical = 16.dp),
            ) {
                TopBar(timerSeconds, timerAuto, onCollapse, onOpenTimer, onOpenMenu)
                CoverArt(
                    episode.cover, MaterialTheme.shapes.extraLarge, tagSize = 112.dp,
                    Modifier
                        .align(Alignment.CenterHorizontally)
                        .padding(start = 10.dp, top = 20.dp, end = 10.dp)
                        .widthIn(max = 420.dp)
                        .fillMaxWidth()
                        .aspectRatio(330f / 310f),
                    tagAlignment = Alignment.BottomStart,
                    tagPadding = PaddingValues(start = 26.dp, bottom = 20.dp),
                    blobs = CoverBlobs.Two,
                    title = episode.podcastTitle,
                    large = true,
                )
                EpisodeTitle(episode, onOpenEpisode, Modifier.padding(top = 22.dp))
                if (chapters.isNotEmpty() && onOpenChapters != null) {
                    CurrentChapterBanner(
                        chapters = chapters,
                        positionMs = positionMs,
                        color = tint.deepTint(),
                        onOpenChapters = onOpenChapters,
                        modifier = Modifier.padding(top = 10.dp),
                    )
                }
                Progress(state, positionMs, onSeek)
                Controls(
                    state = state,
                    timerActive = timerSeconds != null,
                    onTogglePlaying = onTogglePlaying,
                    onSkip = onSkip,
                    onNextSpeed = onNextSpeed,
                    onOpenTimer = onOpenTimer,
                    modifier = Modifier.padding(top = 8.dp),
                )
                StatusRow(state, onPhone, onOpenQueue, onShare, onAddBookmark, Modifier.padding(top = 2.dp))
                UpNext(state.upNext, tint.deepTint(), onPlay, onOpenQueue, Modifier.padding(top = 4.dp))
            }
            StatusBarScrim(visible = scroll.canScrollBackward)
        }
    }
}

@Composable
private fun TopBar(
    timerSeconds: Int?,
    timerAuto: Boolean,
    onCollapse: () -> Unit,
    onOpenTimer: () -> Unit,
    onOpenMenu: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        ActionIcon(
            R.drawable.ic_chevron_down, stringResource(R.string.action_collapse_player), onCollapse,
            iconSize = 24.dp,
        )
        Surface(
            onClick = onOpenTimer,
            shape = MaterialTheme.shapes.small,
            color = NozcastColors.SageContainer,
            contentColor = NozcastColors.OnSageContainer,
        ) {
            Row(
                Modifier.heightIn(min = 34.dp).padding(horizontal = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp),
            ) {
                Icon(painterResource(R.drawable.ic_moon), contentDescription = null, Modifier.size(15.dp))
                Text(
                    if (timerSeconds != null) {
                        stringResource(
                            if (timerAuto) R.string.player_timer_auto else R.string.player_timer_active,
                            formatClock(timerSeconds),
                        )
                    } else {
                        stringResource(R.string.player_timer_inactive)
                    },
                    style = MaterialTheme.typography.labelMedium.tabularNumbers(),
                    fontWeight = FontWeight.Bold,
                )
            }
        }
        ActionIcon(R.drawable.ic_more, stringResource(R.string.action_more), onOpenMenu)
    }
}

@Composable
private fun EpisodeTitle(episode: EpisodeUi, onOpen: () -> Unit, modifier: Modifier) {
    Row(
        modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(
            Modifier
                .weight(1f)
                .clip(MaterialTheme.shapes.small)
                .clickable(onClickLabel = stringResource(R.string.action_open_episode), onClick = onOpen),
        ) {
            Text(
                episode.title,
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.headlineSmall,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                episode.podcastTitle,
                Modifier.padding(top = 3.dp),
                style = MaterialTheme.typography.bodyMedium.copy(fontSize = 15.sp),
                color = NozcastColors.OnTintSecondary,
            )
        }
        if (episode.downloaded) {
            // Sans description : « Téléchargé sur ton serveur » est écrit plus bas.
            Box(
                Modifier.size(34.dp).background(NozcastColors.Sage, Pebbles.A),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    painterResource(R.drawable.ic_check), contentDescription = null,
                    Modifier.size(18.dp), tint = NozcastColors.OnSage,
                )
            }
        }
    }
}

@Composable
private fun Progress(state: PlayerUiState, positionMs: () -> Long, onSeek: (Long) -> Unit) {
    val duration = state.episode.durationSeconds
    val haptics = LocalHapticFeedback.current
    // Pendant le glissement, la barre suit le doigt et non la lecture.
    var target by remember(state.episode.id) { mutableStateOf<Float?>(null) }
    val position = target?.let { (it * duration).toInt() }
        ?: (positionMs() / 1000).toInt().coerceIn(0, duration.coerceAtLeast(0))

    Column {
        WavyProgressBar(
            progress = { target ?: if (duration > 0) positionMs() / 1000f / duration else 0f },
            moving = state.moving,
            valueText = stringResource(R.string.player_position, formatClock(position), formatClock(duration)),
            onSeek = { target = it },
            onSeekFinished = {
                target?.let { onSeek((it * duration * 1000).toLong()) }
                target = null
                haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
            },
        )
        Row(Modifier.fillMaxWidth().offset(y = (-6).dp)) {
            val style = MaterialTheme.typography.bodySmall.tabularNumbers()
            Text(
                formatClock(position),
                Modifier.weight(1f),
                color = NozcastColors.OnTintSecondary,
                style = style,
            )
            Text(
                "−${formatClock(duration - position)}",
                color = NozcastColors.OnTintSecondary,
                style = style,
            )
        }
    }
}

@Composable
private fun Controls(
    state: PlayerUiState,
    timerActive: Boolean,
    onTogglePlaying: () -> Unit,
    onSkip: (Int) -> Unit,
    onNextSpeed: () -> Unit,
    onOpenTimer: () -> Unit,
    modifier: Modifier,
) {
    val haptics = LocalHapticFeedback.current
    Row(
        modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        SpeedButton(state.speed, onNextSpeed)
        SkipButton(
            R.drawable.ic_skip_back, state.skipBackSeconds,
            stringResource(R.string.action_skip_back, state.skipBackSeconds),
            onClick = { onSkip(-state.skipBackSeconds) },
        )
        PebbleButton(
            icon = painterResource(if (state.playing) R.drawable.ic_pause else R.drawable.ic_play),
            contentDescription = stringResource(
                if (state.playing) R.string.action_pause else R.string.action_play
            ),
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                onTogglePlaying()
            },
            size = 76.dp,
            containerColor = NozcastColors.Text,
            contentColor = NozcastColors.Background,
        )
        SkipButton(
            R.drawable.ic_skip_forward, state.skipForwardSeconds,
            stringResource(R.string.action_skip_forward, state.skipForwardSeconds),
            onClick = { onSkip(state.skipForwardSeconds) },
        )
        Box {
            ActionIcon(
                R.drawable.ic_moon, stringResource(R.string.sleep_timer), onOpenTimer,
                iconSize = 24.dp, tint = NozcastColors.Sage,
            )
            if (timerActive) {
                Box(
                    Modifier
                        .align(Alignment.BottomCenter)
                        .padding(bottom = 4.dp)
                        .size(5.dp)
                        .background(NozcastColors.Sage, CircleShape)
                )
            }
        }
    }
}

@Composable
private fun SpeedButton(speed: Float, onClick: () -> Unit) {
    val text = speedText(speed)
    val description = stringResource(R.string.action_speed, text)
    TextButton(
        onClick,
        Modifier.size(width = 52.dp, height = 48.dp).semantics { contentDescription = description },
        contentPadding = PaddingValues(0.dp),
    ) {
        Text(
            text,
            Modifier.clearAndSetSemantics {},
            color = NozcastColors.Text,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.ExtraBold,
            maxLines = 1,
            softWrap = false,
        )
    }
}

/** Flèche circulaire avec le nombre de secondes au milieu. */
@Composable
private fun SkipButton(
    @DrawableRes icon: Int,
    seconds: Int,
    description: String,
    onClick: () -> Unit,
) {
    IconButton(onClick, Modifier.size(56.dp).semantics { contentDescription = description }) {
        Box(contentAlignment = Alignment.Center) {
            Icon(painterResource(icon), contentDescription = null, Modifier.size(34.dp))
            // Le nombre fait partie de l'icône : sa taille ne suit pas la police du système.
            val size = with(LocalDensity.current) { 9.5.dp.toSp() }
            Text(
                "$seconds",
                Modifier.padding(top = 1.dp).clearAndSetSemantics {},
                style = MaterialTheme.typography.labelSmall.copy(fontSize = size, lineHeight = size),
                fontWeight = FontWeight.ExtraBold,
            )
        }
    }
}

@Composable
private fun StatusRow(
    state: PlayerUiState,
    onPhone: Boolean,
    onOpenQueue: () -> Unit,
    onShare: (() -> Unit)?,
    onAddBookmark: (() -> Unit)?,
    modifier: Modifier,
) {
    val message = state.status.message()
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (message != null) {
                Text(
                    stringResource(message),
                    // TalkBack l'annonce dès qu'il apparaît.
                    Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.Bold,
                    color = NozcastColors.Terracotta,
                )
            } else if (onPhone || state.episode.downloaded) {
                Icon(
                    painterResource(if (onPhone) R.drawable.ic_phone else R.drawable.ic_download),
                    contentDescription = null,
                    Modifier.size(14.dp), tint = NozcastColors.OnSageContainer,
                )
                Text(
                    stringResource(if (onPhone) R.string.phone_title else R.string.downloaded_on_server),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.Bold,
                    color = NozcastColors.OnSageContainer,
                )
            }
        }
        if (onAddBookmark != null) {
            ActionIcon(R.drawable.ic_bookmark, stringResource(R.string.bookmark_add_title), onAddBookmark, iconSize = 20.dp)
        }
        if (onShare != null) {
            ActionIcon(R.drawable.ic_share, stringResource(R.string.action_share), onShare, iconSize = 20.dp)
        }
        ActionIcon(R.drawable.ic_queue, stringResource(R.string.action_queue), onOpenQueue, iconSize = 20.dp)
    }
}

private const val UP_NEXT_SHOWN = 3

/** Chapitre en cours dans le lecteur plein écran : miniature, titre, lien et ouverture de la liste. */
@Composable
private fun CurrentChapterBanner(
    chapters: List<Chapter>,
    positionMs: () -> Long,
    color: Color,
    onOpenChapters: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val index = currentChapterIndex(chapters, (positionMs() / 1000L).toInt())
    val current = chapters.getOrNull(index)
    val image = current?.imageUrl?.takeIf(::isWebLink)
    val link = current?.url?.takeIf(::isWebLink)
    val browser = LocalUriHandler.current
    NozcastCard(
        modifier.fillMaxWidth(),
        color = color,
        contentPadding = PaddingValues(0.dp),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(onClickLabel = stringResource(R.string.action_open_chapters), onClick = onOpenChapters)
                .heightIn(min = 48.dp)
                .padding(horizontal = 14.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (image != null) {
                AsyncImage(
                    model = image,
                    contentDescription = null,
                    modifier = Modifier.size(34.dp).clip(RoundedCornerShape(8.dp)),
                    contentScale = ContentScale.Crop,
                )
            }
            Column(Modifier.weight(1f)) {
                Text(
                    if (index >= 0) {
                        stringResource(R.string.player_chapter_counter, index + 1, chapters.size)
                    } else {
                        pluralStringResource(R.plurals.chapters_count, chapters.size, chapters.size)
                    },
                    style = MaterialTheme.typography.labelSmall,
                    color = NozcastColors.TerracottaLight,
                )
                Text(
                    current?.title ?: stringResource(R.string.episode_chapters),
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (link != null) {
                ActionIcon(
                    R.drawable.ic_open_in_new,
                    stringResource(R.string.action_open_chapter_link),
                    onClick = {
                        try {
                            browser.openUri(link)
                        } catch (_: Exception) {
                        }
                    },
                    iconSize = 18.dp,
                    tint = NozcastColors.TextSecondary,
                )
            }
            Icon(
                painterResource(R.drawable.ic_chevron_right), contentDescription = null,
                Modifier.size(16.dp), tint = NozcastColors.TextSecondary,
            )
        }
    }
}

/** Les premiers épisodes de la file. Le titre ouvre la file entière. */
@Composable
private fun UpNext(
    episodes: List<EpisodeUi>,
    color: Color,
    onPlay: (EpisodeUi) -> Unit,
    onOpenQueue: () -> Unit,
    modifier: Modifier,
) {
    if (episodes.isEmpty()) return
    NozcastCard(
        modifier.fillMaxWidth(),
        color = color,
        contentPadding = PaddingValues(top = 4.dp, bottom = 4.dp),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .clickable(onClickLabel = stringResource(R.string.action_queue), onClick = onOpenQueue)
                .heightIn(min = 48.dp)
                .padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                stringResource(R.string.player_up_next),
                Modifier.weight(1f).semantics { heading() },
                style = MaterialTheme.typography.titleMedium.copy(fontSize = 16.sp),
            )
            if (episodes.size > UP_NEXT_SHOWN) {
                Text(
                    pluralStringResource(R.plurals.episode_count, episodes.size, episodes.size),
                    Modifier.padding(end = 6.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Icon(
                painterResource(R.drawable.ic_chevron_right), contentDescription = null,
                Modifier.size(16.dp), tint = NozcastColors.TextSecondary,
            )
        }
        episodes.take(UP_NEXT_SHOWN).forEach { episode ->
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable(onClickLabel = stringResource(R.string.action_play)) { onPlay(episode) }
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 18.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    episode.title,
                    Modifier.weight(1f),
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    durationText(episode.remainingSeconds),
                    style = MaterialTheme.typography.bodyMedium.tabularNumbers(),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun PlayerPreview() {
    NozcastTheme { PlayerScreen(SampleData.player, { 2_472_000 }, 1122, true, {}, {}, {}, {}, {}, {}, {}, {}, false, {}, {}) }
}
