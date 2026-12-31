package io.github.antemeri.nozcast.ui.screens.episode

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.ui.components.ActionButton
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.AddBookmarkDialog
import io.github.antemeri.nozcast.ui.components.ChapterRow
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.ListeningBar
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.SideButton
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.actionText
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.components.rememberCoverTint
import io.github.antemeri.nozcast.ui.components.text
import io.github.antemeri.nozcast.ui.format.descriptionText
import io.github.antemeri.nozcast.ui.format.episodeFacts
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.format.isWebLink
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Page d'un épisode : où en est l'écoute, et la description écrite par l'auteur. */
@Composable
fun EpisodeScreen(
    state: EpisodePageState,
    shelf: ShelfUi,
    /** Cet épisode est en cours de lecture. */
    playing: Boolean,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onPause: () -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onToggleDownload: (EpisodeUi) -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit,
    /** Lit l'épisode à ce moment (en secondes) : un chapitre, un passage de la transcription. */
    onPlayAt: (EpisodeUi, Int) -> Unit,
    onShowTranscript: () -> Unit,
    onAddBookmark: ((Double, String) -> Unit)? = null,
    onDeleteBookmark: ((Long) -> Unit)? = null,
    showChapterImages: Boolean = false,
) {
    val episode = state.episode
    val scroll = rememberScrollState()
    val tint = episode?.let { rememberCoverTint(it.cover) } ?: NozcastColors.Tint
    var addingBookmark by rememberSaveable { mutableStateOf(false) }
    Box(Modifier.fillMaxSize()) {
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(scroll)
                .organicBackground(OrganicBlob.Podcast, tint)
                .statusBarsPadding()
                .padding(contentPadding)
                .padding(horizontal = 20.dp, vertical = 16.dp),
        ) {
            ActionIcon(
                R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                Modifier.offset(x = (-12).dp),
            )
            if (episode != null) {
                Header(episode, onOpenPodcast)
                Listening(episode, playing, onPlay, onPause)
                if (episode.playable) {
                    SideActions(
                        shelf.isQueued(episode.id), shelf.copy(episode.id),
                        onToggleQueue = { onToggleQueue(episode) },
                        onToggleDownload = { onToggleDownload(episode) },
                        canDownload = episode.downloaded || shelf.copy(episode.id) != null,
                    )
                }
            }
            val error = state.error
            val modifier = Modifier.padding(top = 20.dp)
            when {
                error != null && episode == null -> ErrorPanel(error, onRetry, onOpenSettings, modifier)
                error != null -> ErrorBanner(error, onRetry, modifier)
            }
            if (episode != null && state.chapters.isNotEmpty()) {
                Chapters(state.chapters, enabled = episode.playable, showImages = showChapterImages) { onPlayAt(episode, it) }
            }
            if (episode != null && (state.bookmarks.isNotEmpty() || onAddBookmark != null)) {
                BookmarksSection(
                    bookmarks = state.bookmarks,
                    enabled = episode.playable,
                    onPlayAt = { onPlayAt(episode, it) },
                    onRequestAdd = if (onAddBookmark != null) { { addingBookmark = true } } else null,
                    onDelete = onDeleteBookmark,
                )
            }
            when {
                state.description != null -> Description(
                    html = state.description,
                    maxSeconds = episode?.durationSeconds ?: 0,
                    onSeek = if (episode?.playable == true) { secs -> onPlayAt(episode, secs) } else null,
                )
                state.loading -> LoadingPanel()
            }
            if (episode != null && episode.hasTranscript) {
                Transcript(
                    state.transcript, enabled = episode.playable, onShow = onShowTranscript, onRetry = onShowTranscript,
                ) { onPlayAt(episode, it) }
            }
        }
        StatusBarScrim(visible = scroll.canScrollBackward)
    }
    if (addingBookmark && episode != null && onAddBookmark != null) {
        val pos = episode.positionSeconds.coerceAtLeast(0)
        AddBookmarkDialog(
            positionSeconds = pos,
            onConfirm = { note ->
                addingBookmark = false
                onAddBookmark(pos.toDouble(), note)
            },
            onDismiss = { addingBookmark = false },
        )
    }
}

@Composable
private fun Header(episode: EpisodeUi, onOpenPodcast: (Long) -> Unit) {
    Row(
        Modifier.padding(top = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        CoverArt(
            episode.cover, bubbleShape(28.dp, 10.dp), tagSize = 44.dp, Modifier.size(112.dp),
            blobs = CoverBlobs.One,
        )
        Box(
            Modifier
                .weight(1f)
                .clip(MaterialTheme.shapes.small)
                .clickable(onClickLabel = stringResource(R.string.action_open_podcast)) {
                    onOpenPodcast(episode.podcastId)
                }
                .heightIn(min = 48.dp),
            contentAlignment = Alignment.CenterStart,
        ) {
            Text(
                episode.podcastTitle,
                style = MaterialTheme.typography.titleMedium,
                color = NozcastColors.OnTintSecondary,
            )
        }
    }
    Text(
        episode.title,
        Modifier.padding(top = 18.dp).semantics { heading() },
        style = MaterialTheme.typography.headlineSmall,
    )
    Text(
        episodeFacts(episode),
        Modifier.padding(top = 6.dp),
        style = MaterialTheme.typography.bodyMedium,
        color = NozcastColors.OnTintSecondary,
    )
}

@Composable
private fun Listening(
    episode: EpisodeUi,
    playing: Boolean,
    onPlay: (EpisodeUi) -> Unit,
    onPause: () -> Unit,
) {
    if (episode.listening == Listening.InProgress) {
        ListeningBar(episode.progress, Modifier.padding(top = 14.dp).fillMaxWidth())
    }
    if (!episode.playable) {
        Text(
            stringResource(R.string.episode_not_downloaded_hint),
            Modifier.padding(top = 16.dp),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        return
    }
    ActionButton(
        when {
            playing -> stringResource(R.string.action_pause)
            episode.listening == Listening.InProgress ->
                stringResource(R.string.action_resume_at, formatClock(episode.positionSeconds))
            episode.listening == Listening.Played -> stringResource(R.string.action_replay)
            else -> stringResource(R.string.action_play)
        },
        onClick = { if (playing) onPause() else onPlay(episode) },
        Modifier.padding(top = 16.dp).fillMaxWidth(),
    )
    if (!episode.downloaded) {
        Text(
            stringResource(R.string.episode_streaming_hint),
            Modifier.padding(top = 10.dp),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** « FlowRow » passe à la ligne si les deux boutons ne tiennent pas côte à côte. */
@Composable
private fun SideActions(
    queued: Boolean,
    copy: PhoneCopy?,
    onToggleQueue: () -> Unit,
    onToggleDownload: () -> Unit,
    canDownload: Boolean,
) {
    FlowRow(
        Modifier.padding(top = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        // Le téléphone copie le fichier du serveur : il faut que celui-ci l'ait en entier.
        if (canDownload) {
            SideButton(
                if (copy?.done == true) R.drawable.ic_phone else R.drawable.ic_download,
                copy?.text() ?: stringResource(R.string.action_phone_download),
                active = copy?.done == true,
                actionLabel = copy.actionText(),
                onToggleDownload,
            )
        }
        SideButton(
            if (queued) R.drawable.ic_queue else R.drawable.ic_queue_add,
            stringResource(if (queued) R.string.queue_queued else R.string.action_queue_add),
            active = queued,
            actionLabel = stringResource(if (queued) R.string.action_queue_remove else R.string.action_queue_add),
            onToggleQueue,
        )
    }
}

@Composable
private fun BookmarksSection(
    bookmarks: List<Bookmark>,
    enabled: Boolean,
    onPlayAt: (Int) -> Unit,
    onRequestAdd: (() -> Unit)?,
    onDelete: ((Long) -> Unit)?,
) {
    Row(
        Modifier.fillMaxWidth().padding(top = 26.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            stringResource(R.string.episode_bookmarks),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleLarge,
        )
        if (onRequestAdd != null) {
            TextButton(onClick = onRequestAdd) {
                Text(stringResource(R.string.bookmark_add_action))
            }
        }
    }
    if (bookmarks.isEmpty()) {
        Text(
            stringResource(R.string.bookmarks_empty),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        return
    }
    bookmarks.forEach { bm ->
        val secs = bm.positionSeconds.toInt().coerceAtLeast(0)
        Row(
            Modifier
                .fillMaxWidth()
                .clip(MaterialTheme.shapes.small)
                .clickable(enabled = enabled) { onPlayAt(secs) }
                .padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(
                formatClock(secs),
                style = MaterialTheme.typography.labelLarge,
                color = NozcastColors.TerracottaLight,
                fontWeight = FontWeight.Bold,
            )
            Text(
                bm.note.ifBlank { stringResource(R.string.bookmark_no_note) },
                Modifier.weight(1f),
                style = MaterialTheme.typography.bodyMedium,
                color = if (bm.note.isBlank()) MaterialTheme.colorScheme.onSurfaceVariant else NozcastColors.Text,
            )
            if (onDelete != null) {
                ActionIcon(
                    R.drawable.ic_delete,
                    stringResource(R.string.action_delete_bookmark),
                    onClick = { onDelete(bm.id) },
                    iconSize = 18.dp,
                    tint = NozcastColors.TextSecondary,
                )
            }
        }
    }
}

@Composable
private fun Chapters(chapters: List<Chapter>, enabled: Boolean, showImages: Boolean, onPlayAt: (Int) -> Unit) {
    Text(
        stringResource(R.string.episode_chapters),
        Modifier.padding(top = 26.dp, bottom = 4.dp).semantics { heading() },
        style = MaterialTheme.typography.titleLarge,
    )
    chapters.forEach { chapter ->
        ChapterRow(chapter = chapter, enabled = enabled, onPlayAt = onPlayAt, showImages = showImages)
    }
}

/** Passages affichés d'un coup : une transcription d'une heure en compte plusieurs milliers. */
private const val TRANSCRIPT_STEP = 150

@Composable
private fun Transcript(
    state: TranscriptState,
    enabled: Boolean,
    onShow: () -> Unit,
    onRetry: () -> Unit,
    onPlayAt: (Int) -> Unit,
) {
    Text(
        stringResource(R.string.episode_transcript),
        Modifier.padding(top = 26.dp, bottom = 8.dp).semantics { heading() },
        style = MaterialTheme.typography.titleLarge,
    )
    when (state) {
        TranscriptState.Hidden -> TextButton(onShow) { Text(stringResource(R.string.episode_transcript_show)) }
        TranscriptState.Loading -> LoadingPanel()
        is TranscriptState.Failed -> {
            Text(stringResource(R.string.episode_transcript_failed), color = MaterialTheme.colorScheme.onSurfaceVariant)
            TextButton(onRetry) { Text(stringResource(R.string.action_retry)) }
        }
        is TranscriptState.Ready -> {
            var shown by rememberSaveable { mutableIntStateOf(TRANSCRIPT_STEP) }
            if (state.segments.isEmpty()) {
                Text(stringResource(R.string.episode_transcript_empty), color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            state.segments.take(shown).forEach { segment ->
                val start = segment.startSeconds?.toInt()
                Column(
                    Modifier
                        .fillMaxWidth()
                        .clickable(enabled = enabled && start != null) { start?.let(onPlayAt) }
                        .padding(vertical = 6.dp),
                ) {
                    val label = listOfNotNull(start?.let(::formatClock), segment.speaker?.takeIf { it.isNotBlank() })
                        .joinToString(" · ")
                    if (label.isNotEmpty()) {
                        Text(label, style = MaterialTheme.typography.labelMedium, color = NozcastColors.TerracottaLight)
                    }
                    Text(
                        segment.text, style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            if (state.segments.size > shown) {
                TextButton({ shown += TRANSCRIPT_STEP }) { Text(stringResource(R.string.episode_transcript_more)) }
            }
        }
    }
}

@Composable
private fun Description(html: String, maxSeconds: Int = 0, onSeek: ((Int) -> Unit)? = null) {
    Text(
        stringResource(R.string.episode_description),
        Modifier.padding(top = 26.dp, bottom = 8.dp).semantics { heading() },
        style = MaterialTheme.typography.titleLarge,
    )
    val browser = LocalUriHandler.current
    val text = remember(html, maxSeconds, onSeek != null) {
        val link = SpanStyle(
            color = NozcastColors.TerracottaLight,
            fontWeight = FontWeight.Medium,
            textDecoration = TextDecoration.Underline,
        )
        descriptionText(
            html = html,
            styles = TextLinkStyles(link),
            onOpen = { url ->
                // Sans navigateur installé, openUri échoue : il n'y a alors rien à ouvrir.
                if (isWebLink(url)) {
                    try {
                        browser.openUri(url)
                    } catch (_: IllegalArgumentException) {
                    }
                }
            },
            maxSeconds = maxSeconds,
            onSeek = onSeek,
        )
    }
    if (text.isEmpty()) {
        Text(
            stringResource(R.string.episode_no_description),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    } else {
        Text(text, style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun EpisodePreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            EpisodeScreen(
                EpisodePageState(
                    episode = SampleData.player.episode.copy(listening = Listening.InProgress),
                    description = "<p>Une sortie longue, <b>trois erreurs</b> et un ravitaillement.</p>" +
                        "<p>Notes : <a href=\"https://example.com\">example.com</a></p>",
                    loading = false,
                    chapters = listOf(
                        Chapter(0.0, "Introduction"), Chapter(312.0, "Le ravitaillement"), Chapter(1804.0, "Trois erreurs"),
                    ),
                ),
                SampleData.shelf,
                playing = false, PaddingValues(0.dp), {}, {}, {}, {}, {}, {}, {}, {}, { _, _ -> }, {},
            )
        }
    }
}
