package io.github.antemeri.nozcast.ui.screens.podcast

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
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
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.data.api.Group
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.EpisodeMarks
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.ListeningBar
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.PebbleButton
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.SwipeableEpisodeRow
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.components.rememberCoverTint
import io.github.antemeri.nozcast.ui.format.episodeFacts
import io.github.antemeri.nozcast.ui.format.podcastFacts
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private val ScreenPadding = 20.dp

private val FilterCorners = listOf(
    PinchedCorner.BottomStart, PinchedCorner.TopEnd, PinchedCorner.BottomEnd, PinchedCorner.TopStart,
)

/** La page suivante est demandée quand il reste ce nombre de lignes sous l'écran. */
private const val LOAD_AHEAD = 15

@Composable
fun PodcastScreen(
    state: PodcastUiState,
    /** Ce que la liste savait déjà du podcast, montré en attendant la réponse du serveur. */
    preview: PodcastUi?,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseFilter: (EpisodeFilter) -> Unit,
    onChooseGroup: (Long?) -> Unit,
    onChooseSeason: (Int?) -> Unit,
    onOpenSearch: () -> Unit,
    onCloseSearch: () -> Unit,
    onQueryChange: (String) -> Unit,
    /** Réglages du serveur, pour un administrateur seulement. */
    actions: PodcastActions?,
    onLoadMore: () -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    shelf: ShelfUi,
    onOpenMenu: (EpisodeUi) -> Unit,
    onEnqueue: (EpisodeUi) -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit = onEnqueue,
    onTogglePlayed: (EpisodeUi) -> Unit = {},
    onToggleFavorite: (() -> Unit)? = null,
    onSaveSkip: ((Int, Int) -> Unit)? = null,
    folders: List<Folder> = emptyList(),
    onToggleFolder: ((Long, Boolean) -> Unit)? = null,
    onCreateFolder: ((String) -> Unit)? = null,
    alert: PodcastAlert? = null,
    onAlert: (PodcastAlert?) -> Unit = {},
) {
    val podcast = state.podcast ?: preview
    val episodes = remember(state.episodes, state.season) {
        val chosen = state.season
        if (chosen == null) state.episodes else state.episodes.filter { it.season == chosen }
    }
    var menuOpen by rememberSaveable { mutableStateOf(false) }
    val listState = rememberLazyListState()
    val focus = LocalFocusManager.current

    // derivedStateOf : le calcul suit le défilement, mais l'écran n'est prévenu que si la
    // réponse change.
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            last >= info.totalItemsCount - LOAD_AHEAD
        }
    }
    LaunchedEffect(nearEnd, episodes.size, state.episodes.size, state.hasMore, state.season, state.loading) {
        if (state.hasMore && !state.loading && (nearEnd || (state.season != null && episodes.size < LOAD_AHEAD))) {
            onLoadMore()
        }
    }
    LaunchedEffect(listState.isScrollInProgress) {
        if (listState.isScrollInProgress && state.searching) focus.clearFocus()
    }

    val tint = podcast?.let { rememberCoverTint(it.cover) } ?: NozcastColors.Tint
    RefreshBox(refreshing = state.refreshing, onRefresh) {
        // LazyColumn ne crée que les lignes visibles : fluide même avec 1 400 épisodes.
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Podcast, tint)
                        .statusBarsPadding()
                        .padding(start = ScreenPadding, top = 16.dp, end = ScreenPadding),
                ) {
                    TopBar(
                        canSearch = podcast != null && podcast.episodeCount > 0,
                        searching = state.searching,
                        isFavorite = podcast?.isFavorite == true,
                        onBack = onBack,
                        onToggleFavorite = if (podcast != null) onToggleFavorite else null,
                        onToggleSearch = { if (state.searching) onCloseSearch() else onOpenSearch() },
                    )
                    if (state.searching) {
                        PodcastSearchField(
                            query = state.query,
                            onQueryChange = onQueryChange,
                            onClose = onCloseSearch,
                            onSearch = { focus.clearFocus() },
                        )
                    }
                    if (podcast != null) {
                        Summary(podcast)
                        Actions(
                            canPlay = state.next != null,
                            onPlayNext = { state.next?.let(onPlay) },
                            onQueueNext = { state.next?.let(onEnqueue) },
                            onOpenMenu = { menuOpen = true },
                        )
                        if (podcast.episodeCount > 0) Filters(state.filter, onChooseFilter)
                        if (state.groups.isNotEmpty()) {
                            Groups(state.groups, state.group, podcast.episodeCount, onChooseGroup)
                        }
                        if (state.seasons.size >= 2) {
                            Seasons(state.seasons, state.season, onChooseSeason)
                        }
                    }
                }
            }
            // Sans réseau, la liste de la dernière fois reste lisible : on le dit avant elle.
            state.error?.takeIf { state.stale }?.let { error ->
                item {
                    ErrorBanner(error, onRetry, Modifier.padding(horizontal = ScreenPadding, vertical = 8.dp))
                }
            }
            itemsIndexed(episodes, key = { _, episode -> episode.id }) { index, episode ->
                val queued = shelf.isQueued(episode.id)
                SwipeableEpisodeRow(
                    episode = episode,
                    queued = queued,
                    onToggleQueue = { onToggleQueue(episode) },
                    onTogglePlayed = { onTogglePlayed(episode) },
                ) {
                    EpisodeRow(
                        episode, index, queued, shelf.copy(episode.id),
                        onPlay = { onPlay(episode) },
                        onOpen = { onOpenEpisode(episode) },
                        onMenu = { onOpenMenu(episode) },
                    )
                }
            }
            val error = state.error
            item {
                val modifier = Modifier.padding(horizontal = ScreenPadding, vertical = 16.dp)
                when {
                    error != null && episodes.isEmpty() -> ErrorPanel(error, onRetry, onOpenSettings, modifier)
                    state.stale -> Unit // déjà dit en haut de la liste
                    error != null -> ErrorBanner(error, onRetry, modifier)
                    state.loading -> LoadingPanel()
                    episodes.isEmpty() -> Text(
                        stringResource(
                            if (podcast?.paused == true && podcast.episodeCount == 0) {
                                R.string.podcast_empty_paused
                            } else {
                                R.string.filter_empty
                            }
                        ),
                        modifier,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
    if (menuOpen && podcast != null) {
        PodcastMenu(
            podcast = podcast,
            autoDelete = state.autoDelete,
            pendingDeletion = state.pendingDeletion,
            actions = actions,
            onDismiss = { menuOpen = false },
            onSaveSkip = onSaveSkip,
            folders = folders,
            onToggleFolder = onToggleFolder,
            onCreateFolder = onCreateFolder,
            alert = alert,
            onAlert = onAlert,
        )
    } else if (state.pendingDeletion != null && actions != null) {
        DeletionConfirmDialog(state.pendingDeletion, actions.onConfirmDeletion, actions.onCancelDeletion)
    }
}

@Composable
private fun TopBar(
    canSearch: Boolean,
    searching: Boolean,
    isFavorite: Boolean,
    onBack: () -> Unit,
    onToggleFavorite: (() -> Unit)?,
    onToggleSearch: () -> Unit,
) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        // Décalée vers le bord : c'est l'icône, pas sa zone tactile, qui s'aligne sur le texte.
        ActionIcon(
            R.drawable.ic_back, stringResource(R.string.action_back), onBack,
            Modifier.offset(x = (-12).dp),
        )
        Spacer(Modifier.weight(1f))
        if (onToggleFavorite != null) {
            ActionIcon(
                if (isFavorite) R.drawable.ic_star else R.drawable.ic_star_outline,
                stringResource(if (isFavorite) R.string.action_unfavorite else R.string.action_favorite),
                onToggleFavorite,
                Modifier.offset(x = if (canSearch) 4.dp else 12.dp),
                tint = if (isFavorite) NozcastColors.TerracottaLight else NozcastColors.Text,
            )
        }
        if (canSearch) {
            ActionIcon(
                if (searching) R.drawable.ic_close else R.drawable.ic_search,
                stringResource(if (searching) R.string.action_close else R.string.action_search_episodes),
                onToggleSearch,
                Modifier.offset(x = 12.dp),
            )
        }
    }
}

@Composable
private fun PodcastSearchField(
    query: String,
    onQueryChange: (String) -> Unit,
    onClose: () -> Unit,
    onSearch: () -> Unit,
) {
    val requester = remember { FocusRequester() }
    LaunchedEffect(Unit) { requester.requestFocus() }
    OutlinedTextField(
        value = query,
        onValueChange = onQueryChange,
        modifier = Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 6.dp).focusRequester(requester),
        placeholder = { Text(stringResource(R.string.action_search_episodes)) },
        leadingIcon = { Icon(painterResource(R.drawable.ic_search), contentDescription = null, Modifier.size(20.dp)) },
        trailingIcon = {
            ActionIcon(
                R.drawable.ic_close,
                stringResource(if (query.isEmpty()) R.string.action_close else R.string.action_clear),
                onClick = { if (query.isEmpty()) onClose() else onQueryChange("") },
                iconSize = 18.dp,
            )
        },
        singleLine = true,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        keyboardActions = KeyboardActions(onSearch = { onSearch() }),
        shape = bubbleShape(26.dp, 12.dp, PinchedCorner.TopEnd),
        colors = OutlinedTextFieldDefaults.colors(
            focusedContainerColor = NozcastColors.SurfaceHigh,
            unfocusedContainerColor = NozcastColors.SurfaceHigh,
            focusedBorderColor = NozcastColors.Terracotta,
            unfocusedBorderColor = Color.Transparent,
            focusedLeadingIconColor = NozcastColors.TextSecondary,
            unfocusedLeadingIconColor = NozcastColors.TextSecondary,
            focusedPlaceholderColor = NozcastColors.TextSecondary,
            unfocusedPlaceholderColor = NozcastColors.TextSecondary,
        ),
    )
}

@Composable
private fun Summary(podcast: PodcastUi) {
    CoverArt(
        podcast.cover, bubbleShape(36.dp, 12.dp), tagSize = 70.dp,
        Modifier.padding(top = 6.dp).size(176.dp),
        tagAlignment = Alignment.BottomStart,
        tagPadding = PaddingValues(start = 16.dp, bottom = 10.dp),
        blobs = CoverBlobs.One,
        large = true,
    )
    Text(
        podcast.title,
        Modifier.padding(top = 18.dp).semantics { heading() },
        style = MaterialTheme.typography.headlineLarge,
    )
    Text(
        podcastFacts(podcast).replaceFirstChar { it.uppercase() },
        Modifier.padding(top = 6.dp),
        style = MaterialTheme.typography.bodyMedium,
        color = NozcastColors.OnTintSecondary,
    )
    if (podcast.downloadedCount > 0) {
        Row(
            Modifier.padding(top = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Icon(
                painterResource(if (podcast.allDownloaded) R.drawable.ic_check else R.drawable.ic_download),
                contentDescription = null,
                Modifier.size(14.dp), tint = NozcastColors.OnSageContainer,
            )
            Text(
                if (podcast.allDownloaded) {
                    stringResource(R.string.podcast_all_downloaded)
                } else {
                    pluralStringResource(
                        R.plurals.downloaded_count, podcast.downloadedCount, podcast.downloadedCount,
                    )
                },
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Bold,
                color = NozcastColors.OnSageContainer,
            )
        }
    }
}

@Composable
private fun Actions(canPlay: Boolean, onPlayNext: () -> Unit, onQueueNext: () -> Unit, onOpenMenu: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(top = 14.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.offset(x = (-13).dp)) {
            ActionIcon(R.drawable.ic_queue_add, stringResource(R.string.action_queue_add_next), onQueueNext)
            ActionIcon(R.drawable.ic_more, stringResource(R.string.action_more), onOpenMenu)
        }
        Spacer(Modifier.weight(1f))
        // Rien à lire : pas de bouton qui ne ferait rien.
        if (canPlay) {
            PebbleButton(
                painterResource(R.drawable.ic_play), stringResource(R.string.action_play_next), onPlayNext,
                shape = Pebbles.C,
            )
        }
    }
}

@Composable
private fun Filters(selected: EpisodeFilter, onChoose: (EpisodeFilter) -> Unit) {
    Row(
        Modifier.padding(top = 5.dp).horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        EpisodeFilter.entries.forEachIndexed { index, it ->
            NozcastChip(
                stringResource(it.label), selected == it, onClick = { onChoose(it) },
                shape = bubbleShape(17.dp, 6.dp, FilterCorners[index]),
            )
        }
    }
}

/** Les groupes du podcast : un seul à la fois, ou tous. « Sans groupe » n'apparaît que s'il reste des épisodes à part. */
@Composable
private fun Groups(groups: List<Group>, selected: Long?, episodeCount: Int, onChoose: (Long?) -> Unit) {
    Row(
        Modifier.padding(top = 8.dp).horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        NozcastChip(
            stringResource(R.string.filter_all_groups), selected == null, onClick = { onChoose(null) },
            shape = bubbleShape(17.dp, 6.dp, FilterCorners[0]),
        )
        groups.forEachIndexed { index, group ->
            NozcastChip(
                group.name, selected == group.id, onClick = { onChoose(group.id) },
                shape = bubbleShape(17.dp, 6.dp, FilterCorners[(index + 1) % FilterCorners.size]),
            )
        }
        if (groups.sumOf { it.episodes } < episodeCount) {
            NozcastChip(
                stringResource(R.string.filter_no_group), selected == ApiValues.NO_GROUP,
                onClick = { onChoose(ApiValues.NO_GROUP) },
                shape = bubbleShape(17.dp, 6.dp, FilterCorners[1]),
            )
        }
    }
}

/** Saisons repérées dans le podcast : toutes, ou une saison précise. */
@Composable
private fun Seasons(seasons: List<Int>, selected: Int?, onChoose: (Int?) -> Unit) {
    Row(
        Modifier.padding(top = 8.dp).horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        NozcastChip(
            stringResource(R.string.filter_all_seasons), selected == null, onClick = { onChoose(null) },
            shape = bubbleShape(17.dp, 6.dp, FilterCorners[0]),
        )
        seasons.forEachIndexed { index, season ->
            NozcastChip(
                stringResource(R.string.episode_season, season), selected == season,
                onClick = { onChoose(season) },
                shape = bubbleShape(17.dp, 6.dp, FilterCorners[(index + 1) % FilterCorners.size]),
            )
        }
    }
}

@Composable
private fun EpisodeRow(
    episode: EpisodeUi,
    index: Int,
    queued: Boolean,
    copy: PhoneCopy?,
    onPlay: () -> Unit,
    onOpen: () -> Unit,
    onMenu: () -> Unit,
) {
    Column {
        // Toute la ligne ouvre la page de l'épisode ; seul le bouton lance la lecture.
        Row(
            Modifier
                .combinedClickable(
                    onClickLabel = stringResource(R.string.action_open_episode),
                    onLongClickLabel = stringResource(R.string.action_more),
                    onLongClick = onMenu,
                    onClick = onOpen,
                )
                .padding(horizontal = ScreenPadding, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                val dimmed = episode.listening == Listening.Played || !episode.playable
                Text(
                    episode.title,
                    style = MaterialTheme.typography.titleSmall.copy(fontSize = 16.sp),
                    color = if (dimmed) NozcastColors.TextTertiary else NozcastColors.Text,
                )
                Text(
                    episodeFacts(episode),
                    Modifier.padding(top = 2.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                EpisodeMarks(queued, copy, Modifier.padding(top = 3.dp))
                if (episode.listening == Listening.InProgress) {
                    ListeningBar(episode.progress, Modifier.padding(top = 6.dp).width(130.dp))
                }
            }
            ActionIcon(
                R.drawable.ic_more, stringResource(R.string.action_more), onMenu,
                iconSize = 20.dp, tint = NozcastColors.TextSecondary,
            )
            // L'audio vient du serveur, qui ne peut pas toujours le donner.
            if (episode.playable) {
                PebbleButton(
                    painterResource(R.drawable.ic_play),
                    stringResource(R.string.action_play_episode, episode.title),
                    onPlay,
                    size = 44.dp,
                    iconSize = 16.dp,
                    shape = Pebbles.at(index % 3),
                    containerColor = NozcastColors.Text,
                    contentColor = NozcastColors.Background,
                )
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = ScreenPadding), color = NozcastColors.Divider)
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun PodcastPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            val episodes = SampleData.episodesOf(1)
            PodcastScreen(
                PodcastUiState(
                    podcast = SampleData.podcast(1), next = episodes[1], episodes = episodes, loading = false,
                    groups = listOf(Group(1, "Les Veilleurs", episodes = 80), Group(2, "Hors-série", episodes = 12)),
                    seasons = listOf(2, 1),
                ),
                preview = null, PaddingValues(0.dp), {}, {}, {}, {}, {}, {}, {}, null, {}, {}, {}, {}, {}, {}, SampleData.shelf, {}, {},
            )
        }
    }
}
