package io.github.antemeri.nozcast.ui.screens.search

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.flow.first
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.SwipeableEpisodeRow
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.DirectoryUi
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.model.matching
import io.github.antemeri.nozcast.ui.screens.library.PodcastRow
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Nombre d'épisodes montrés d'abord, pour ne pas repousser l'annuaire trop bas. */
private const val FIRST_EPISODES = 4

/** Recherche dans les podcasts suivis, dans les titres de leurs épisodes et dans l'annuaire Apple. */
@Composable
fun SearchScreen(
    state: SearchUiState,
    podcasts: List<PodcastUi>,
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onQueryChange: (String) -> Unit,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onFollow: (DirectoryUi) -> Unit,
    onAddAddress: (String) -> Unit,
    onChooseSource: (String) -> Unit = {},
    onOpenExplore: (() -> Unit)? = null,
    onToggleQueue: (EpisodeUi) -> Unit = {},
    onTogglePlayed: (EpisodeUi) -> Unit = {},
    onShareAddress: (String) -> Unit = {},
    /** Vrai pour ouvrir le clavier tout de suite. [onTyping] suit dès que c'est fait. */
    readyToType: Boolean = false,
    onTyping: () -> Unit = {},
) {
    val listState = rememberLazyListState()
    val focus = LocalFocusManager.current
    val found = remember(podcasts, state.query) {
        if (state.active) podcasts.matching(state.query) else emptyList()
    }
    // La clé « query » replie la liste à chaque nouvelle recherche.
    var allEpisodes by rememberSaveable(state.query.trim()) { mutableStateOf(false) }
    // Le clavier cache la moitié des résultats : il se range dès qu'on les fait défiler.
    LaunchedEffect(listState.isScrollInProgress) { if (listState.isScrollInProgress) focus.clearFocus() }

    Column(Modifier.fillMaxSize()) {
        LazyColumn(Modifier.weight(1f), state = listState, contentPadding = contentPadding) {
            item(key = "header") {
                Header(state.query, onQueryChange, onSearch = { focus.clearFocus() }, readyToType, onTyping)
            }
            // Une adresse collée ou partagée ne se cherche pas : elle s'ajoute telle quelle.
            state.feedAddress?.let { address ->
                item(key = "feed") {
                    if (state.canAdd) {
                        FeedAddressCard(
                            address, adding = address in state.adding, addedId = state.added[address],
                            onAdd = { onAddAddress(address) }, onOpen = onOpenPodcast,
                        )
                    } else {
                        AddressCard(address, stringResource(R.string.search_feed_member)) {
                            Button({ onShareAddress(address) }) { Text(stringResource(R.string.action_share)) }
                        }
                    }
                }
                state.feedError?.takeIf { it.first == address }?.let { (_, error) ->
                    item(key = "feed-error") {
                        ErrorPanel(
                            error, { onAddAddress(address) }, onOpenSettings,
                            Modifier.padding(horizontal = 18.dp, vertical = 4.dp),
                        )
                    }
                }
                return@LazyColumn
            }
            if (!state.active) {
                item { Note(stringResource(if (state.canAdd) R.string.search_hint else R.string.search_hint_member)) }
                if (state.canAdd && onOpenExplore != null) {
                    item {
                        Button(
                            onClick = onOpenExplore,
                            modifier = Modifier.padding(horizontal = 18.dp, vertical = 12.dp),
                        ) {
                            Text(stringResource(R.string.explore_open))
                        }
                    }
                }
                return@LazyColumn
            }
            if (found.isNotEmpty()) {
                item { SectionTitle(stringResource(R.string.search_podcasts)) }
                itemsIndexed(found, key = { _, podcast -> "podcast/${podcast.id}" }) { index, podcast ->
                    PodcastRow(podcast, index, onClick = { onOpenPodcast(podcast.id) })
                }
            }
            if (state.episodes.isNotEmpty()) {
                item { SectionTitle(stringResource(R.string.search_episodes)) }
                itemsIndexed(
                    if (allEpisodes) state.episodes else state.episodes.take(FIRST_EPISODES),
                    key = { _, episode -> "episode/${episode.id}" },
                ) { index, episode ->
                    val copy = shelf.copy(episode.id)
                    val queued = shelf.isQueued(episode.id)
                    SwipeableEpisodeRow(
                        episode = episode,
                        queued = queued,
                        onToggleQueue = { onToggleQueue(episode) },
                        onTogglePlayed = { onTogglePlayed(episode) },
                    ) {
                        CoverEpisodeRow(
                            episode, index, queued, copy,
                            onPlay = { onPlay(episode) },
                            onOpen = { onOpenEpisode(episode) },
                            onMenu = { onOpenMenu(episode) },
                            showPodcast = true,
                            playable = episode.playable || copy?.done == true,
                        )
                    }
                }
                if (!allEpisodes && state.episodes.size > FIRST_EPISODES) {
                    item {
                        TextButton({ allEpisodes = true }, Modifier.padding(horizontal = 6.dp)) {
                            Text(pluralStringResource(R.plurals.search_all_episodes, state.total, state.total))
                        }
                    }
                }
                if (allEpisodes && state.total > state.episodes.size) {
                    item { Note(stringResource(R.string.search_more, state.episodes.size, state.total)) }
                }
            }
            when {
                state.error != null -> item {
                    ErrorPanel(state.error, onRetry, onOpenSettings, Modifier.padding(horizontal = 18.dp, vertical = 8.dp))
                }
                // Pendant la frappe, les résultats précédents restent : pas de clignotement.
                state.loading && state.episodes.isEmpty() -> item { LoadingPanel() }
                !state.loading && !state.directoryLoading && !state.directoryFailed && found.isEmpty() &&
                    state.episodes.isEmpty() && state.directory.isEmpty() -> item {
                    Note(stringResource(R.string.search_nothing, state.query.trim()))
                }
            }
            // Serveur injoignable : le message ci-dessus suffit.
            if (state.error != null) return@LazyColumn
            if (state.canAdd && (state.directory.isNotEmpty() || state.directoryFailed || state.directorySources.size > 1)) {
                item {
                    SectionTitle(stringResource(R.string.search_directory_in, directorySourceLabel(state.directorySource)))
                }
                if (state.directorySources.size > 1) {
                    item {
                        Row(
                            Modifier
                                .padding(horizontal = 18.dp, vertical = 6.dp)
                                .horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            state.directorySources.forEach { src ->
                                NozcastChip(
                                    label = directorySourceLabel(src),
                                    selected = src == state.directorySource,
                                    onClick = { onChooseSource(src) },
                                )
                            }
                        }
                    }
                }
            }
            if (state.directoryFailed) {
                item {
                    Note(stringResource(R.string.search_directory_source_failed, directorySourceLabel(state.directorySource)))
                    TextButton(onRetry, Modifier.padding(horizontal = 6.dp)) { Text(stringResource(R.string.action_retry)) }
                }
            }
            itemsIndexed(state.directory, key = { _, podcast -> "feed/${podcast.feedUrl}" }) { index, podcast ->
                DirectoryRow(
                    podcast, index, adding = podcast.feedUrl in state.adding,
                    onOpen = onOpenPodcast, onFollow = { onFollow(podcast) },
                )
            }
            if (state.directoryLoading && state.directory.isEmpty() && !state.loading) item { LoadingPanel() }
        }
    }
    StatusBarScrim(visible = listState.canScrollBackward)
}

@Composable
private fun directorySourceLabel(source: String): String = when (source) {
    "fyyd" -> "fyyd"
    "podcastindex" -> "Podcast Index"
    else -> "Apple Podcasts"
}

@Composable
private fun Header(
    query: String,
    onQueryChange: (String) -> Unit,
    onSearch: () -> Unit,
    readyToType: Boolean,
    onTyping: () -> Unit,
) {
    val field = remember { FocusRequester() }
    val window = LocalWindowInfo.current
    LaunchedEffect(readyToType) {
        if (!readyToType) return@LaunchedEffect
        // Appli fermée, Android n'ouvre pas le clavier avant que la fenêtre soit active.
        snapshotFlow { window.isWindowFocused }.first { it }
        field.requestFocus()
        onTyping()
    }
    Column(
        Modifier
            .fillMaxWidth()
            .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
            .statusBarsPadding()
            .padding(start = 18.dp, top = 24.dp, end = 18.dp, bottom = 12.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(
            stringResource(R.string.tab_search),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.headlineMedium,
        )
        val label = stringResource(R.string.search_field)
        OutlinedTextField(
            value = query,
            onValueChange = onQueryChange,
            modifier = Modifier.fillMaxWidth().focusRequester(field).semantics { contentDescription = label },
            placeholder = { Text(label) },
            leadingIcon = { Icon(painterResource(R.drawable.ic_search), null, Modifier.size(22.dp)) },
            trailingIcon = if (query.isEmpty()) null else {
                {
                    ActionIcon(
                        R.drawable.ic_close, stringResource(R.string.action_clear), { onQueryChange("") },
                        iconSize = 18.dp, tint = NozcastColors.TextSecondary,
                    )
                }
            },
            singleLine = true,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { onSearch() }),
            shape = MaterialTheme.shapes.medium,
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = NozcastColors.SurfaceHigh,
                unfocusedContainerColor = NozcastColors.SurfaceHigh,
                focusedBorderColor = MaterialTheme.colorScheme.primary,
                unfocusedBorderColor = Color.Transparent,
                focusedLeadingIconColor = NozcastColors.TextSecondary,
                unfocusedLeadingIconColor = NozcastColors.TextSecondary,
                focusedPlaceholderColor = NozcastColors.TextSecondary,
                unfocusedPlaceholderColor = NozcastColors.TextSecondary,
            ),
        )
    }
}

/** Propose d'ajouter le podcast de cette adresse, puis de l'ouvrir. */
@Composable
private fun FeedAddressCard(
    address: String,
    adding: Boolean,
    addedId: Long?,
    onAdd: () -> Unit,
    onOpen: (Long) -> Unit,
) = AddressCard(address, stringResource(R.string.search_feed_hint)) {
    when {
        adding -> {
            val label = stringResource(R.string.search_adding)
            CircularProgressIndicator(
                Modifier.size(28.dp).semantics { contentDescription = label },
                trackColor = NozcastColors.SurfaceHigh, strokeWidth = 3.dp,
            )
        }
        addedId != null -> Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                Modifier.weight(1f).padding(end = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(painterResource(R.drawable.ic_check), null, Modifier.size(16.dp), NozcastColors.OnSageContainer)
                Text(
                    stringResource(R.string.search_feed_added), color = NozcastColors.OnSageContainer,
                    style = MaterialTheme.typography.labelLarge,
                )
            }
            Button({ onOpen(addedId) }) { Text(stringResource(R.string.search_feed_open)) }
        }
        else -> Button(onAdd) { Text(stringResource(R.string.search_add)) }
    }
}

/** Adresse collée ou partagée, et ce qu'on peut en faire. */
@Composable
private fun AddressCard(address: String, hint: String, action: @Composable () -> Unit) {
    Surface(
        Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 12.dp),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surface,
    ) {
        Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text(
                stringResource(R.string.search_feed_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                address,
                style = MaterialTheme.typography.bodySmall,
                color = NozcastColors.TextSecondary,
                maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
            Text(
                hint,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            action()
        }
    }
}

@Composable
private fun DirectoryRow(
    podcast: DirectoryUi,
    index: Int,
    adding: Boolean,
    onOpen: (Long) -> Unit,
    onFollow: () -> Unit,
) {
    val corners = PinchedCorner.entries
    val id = podcast.podcastId
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(enabled = id != null, onClickLabel = stringResource(R.string.action_open_podcast)) {
                id?.let(onOpen)
            }
            .padding(start = 18.dp, top = 8.dp, end = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(
            podcast.cover, bubbleShape(17.dp, 6.dp, corners[index % corners.size]), tagSize = 18.dp,
            Modifier.size(56.dp),
        )
        Column(Modifier.weight(1f).padding(horizontal = 12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                podcast.title, style = MaterialTheme.typography.titleSmall,
                maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
            podcast.author?.let {
                Text(
                    it, style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
        }
        when {
            adding -> {
                val label = stringResource(R.string.search_adding)
                CircularProgressIndicator(
                    Modifier.padding(horizontal = 20.dp).size(24.dp).semantics { contentDescription = label },
                    trackColor = NozcastColors.SurfaceHigh, strokeWidth = 3.dp,
                )
            }
            id != null && !podcast.paused -> Row(
                Modifier.padding(end = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                Icon(painterResource(R.drawable.ic_check), null, Modifier.size(14.dp), NozcastColors.OnSageContainer)
                Text(
                    stringResource(R.string.search_followed), color = NozcastColors.OnSageContainer,
                    style = MaterialTheme.typography.labelLarge,
                )
            }
            else -> {
                // TalkBack lit aussi le titre : « Ajouter » seul, répété vingt fois, ne dirait rien.
                val text = stringResource(if (podcast.paused) R.string.search_resume else R.string.search_add)
                TextButton(onFollow, Modifier.semantics { contentDescription = "$text ${podcast.title}" }) { Text(text) }
            }
        }
    }
}

@Composable
private fun SectionTitle(text: String) {
    Text(
        text,
        Modifier.padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 4.dp).semantics { heading() },
        style = MaterialTheme.typography.titleLarge,
    )
}

@Composable
private fun Note(text: String) {
    Text(
        text,
        // liveRegion : TalkBack lit « aucun résultat » sans qu'on ait à le chercher.
        Modifier.padding(horizontal = 18.dp, vertical = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun SearchPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            SearchScreen(
                SearchUiState("ma", SampleData.catalog.resume, total = 120),
                SampleData.catalog.podcasts, SampleData.shelf, PaddingValues(0.dp), {}, {}, {}, {}, {}, {}, {}, {}, {},
            )
        }
    }
}

@Preview(widthDp = 390, heightDp = 500)
@Composable
private fun FeedAddressPreview() = AddressPreview(canAdd = true)

@Preview(widthDp = 390, heightDp = 500)
@Composable
private fun MemberAddressPreview() = AddressPreview(canAdd = false)

@Composable
private fun AddressPreview(canAdd: Boolean) {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            SearchScreen(
                SearchUiState("https://example.org/radio-phare/feed.xml", canAdd = canAdd),
                emptyList(), SampleData.shelf, PaddingValues(0.dp), {}, {}, {}, {}, {}, {}, {}, {}, {},
            )
        }
    }
}
