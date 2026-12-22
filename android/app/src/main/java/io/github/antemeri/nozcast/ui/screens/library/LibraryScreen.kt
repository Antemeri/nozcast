package io.github.antemeri.nozcast.ui.screens.library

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
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.ui.Loadable
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.podcastFacts
import io.github.antemeri.nozcast.ui.model.CatalogUi
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Les raccourcis, puis tous les podcasts dans l'ordre du serveur : ceux en pause à la fin. */
@Composable
fun LibraryScreen(
    catalog: Loadable<CatalogUi>,
    contentPadding: PaddingValues,
    onRefresh: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenPodcast: (Long) -> Unit,
    copies: List<PhoneCopy>,
    onOpenPhone: () -> Unit,
    playlistCount: Int = 0,
    folders: List<Folder> = emptyList(),
    onOpenInbox: (() -> Unit)? = null,
    onOpenFolders: (() -> Unit)? = null,
    onOpenFolder: ((Long) -> Unit)? = null,
    onOpenBookmarks: (() -> Unit)? = null,
    onOpenPlaylists: (() -> Unit)? = null,
    onOpenHistory: (() -> Unit)? = null,
) {
    val listState = rememberLazyListState()
    var selectedFolderId by rememberSaveable { mutableStateOf<Long?>(null) }
    val activeFolder = folders.firstOrNull { it.id == selectedFolderId }
    RefreshBox(catalog.loading && catalog.data != null, onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Text(
                    stringResource(R.string.tab_library),
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 24.dp, end = 18.dp, bottom = 12.dp)
                        .semantics { heading() },
                    style = MaterialTheme.typography.headlineMedium,
                )
            }
            val shortcuts = libraryShortcuts(
                copies.size, folders.size, playlistCount,
                onOpenPhone, onOpenInbox, onOpenFolders, onOpenBookmarks, onOpenPlaylists, onOpenHistory,
            )
            if (shortcuts.isNotEmpty()) {
                item(key = "shortcuts") {
                    ShortcutGrid(shortcuts, Modifier.padding(start = 18.dp, top = 4.dp, end = 18.dp, bottom = 8.dp))
                }
            }
            // Sous les raccourcis : une erreur qui arrive ou s'en va ne les déplace pas sous le doigt.
            val error = catalog.error
            val data = catalog.data
            if (error != null) {
                item {
                    val modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp)
                    if (data == null) {
                        ErrorPanel(error, onRefresh, onOpenSettings, modifier, catalog.errorDetail)
                    } else {
                        ErrorBanner(error, onRefresh, modifier)
                    }
                }
            }
            if (data == null && catalog.loading) item { LoadingPanel() }
            if (folders.isNotEmpty()) {
                item(key = "folder-chips") {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(horizontal = 18.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        NozcastChip(
                            label = stringResource(R.string.filter_all_episodes),
                            selected = activeFolder == null,
                            onClick = { selectedFolderId = null },
                        )
                        folders.forEach { folder ->
                            NozcastChip(
                                label = "${folder.name} (${folder.podcastCount})",
                                selected = activeFolder?.id == folder.id,
                                onClick = { selectedFolderId = if (activeFolder?.id == folder.id) null else folder.id },
                            )
                        }
                    }
                }
                if (activeFolder != null && onOpenFolder != null) {
                    item(key = "folder-open-feed") {
                        TextButton(
                            onClick = { onOpenFolder(activeFolder.id) },
                            modifier = Modifier.padding(horizontal = 10.dp),
                        ) {
                            Text(stringResource(R.string.folder_open_feed, activeFolder.name))
                        }
                    }
                }
            }
            val rawPodcasts = data?.podcasts.orEmpty()
            val allPodcasts = if (activeFolder != null) {
                val allowed = activeFolder.podcastIds.toSet()
                rawPodcasts.filter { it.id in allowed }
            } else {
                rawPodcasts
            }
            val favPodcasts = if (activeFolder == null) allPodcasts.filter { it.isFavorite } else emptyList()
            val otherPodcasts = if (activeFolder == null) allPodcasts.filterNot { it.isFavorite } else allPodcasts
            if (favPodcasts.isNotEmpty()) {
                item(key = "section-favorites") {
                    Text(
                        stringResource(R.string.library_favorites),
                        Modifier
                            .padding(start = 18.dp, top = 14.dp, end = 18.dp, bottom = 4.dp)
                            .semantics { heading() },
                        style = MaterialTheme.typography.titleMedium,
                        color = NozcastColors.TerracottaLight,
                    )
                }
                itemsIndexed(favPodcasts, key = { _, podcast -> "fav-${podcast.id}" }) { index, podcast ->
                    PodcastRow(podcast, index, onClick = { onOpenPodcast(podcast.id) })
                }
                if (otherPodcasts.isNotEmpty()) {
                    item(key = "section-others") {
                        Text(
                            stringResource(R.string.library_all_podcasts),
                            Modifier
                                .padding(start = 18.dp, top = 14.dp, end = 18.dp, bottom = 4.dp)
                                .semantics { heading() },
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
            itemsIndexed(if (favPodcasts.isNotEmpty()) otherPodcasts else allPodcasts, key = { _, podcast -> podcast.id }) { index, podcast ->
                PodcastRow(podcast, index, onClick = { onOpenPodcast(podcast.id) })
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

/** Un podcast dans une liste, aussi utilisé par la recherche. */
@Composable
fun PodcastRow(podcast: PodcastUi, index: Int, onClick: () -> Unit) {
    val corners = PinchedCorner.entries
    LibraryRow(
        podcast.title, podcastFacts(podcast).replaceFirstChar { it.uppercase() }, podcast.cover,
        corners[index % corners.size], onClick, favorite = podcast.isFavorite,
    )
}

@Composable
private fun LibraryRow(
    title: String,
    facts: String,
    cover: CoverStyle,
    corner: PinchedCorner,
    onClick: () -> Unit,
    favorite: Boolean = false,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 18.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        CoverArt(cover, bubbleShape(20.dp, 7.dp, corner), tagSize = 22.dp, Modifier.size(64.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                title,
                style = MaterialTheme.typography.titleMedium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                facts,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (favorite) {
            Icon(
                painterResource(R.drawable.ic_star),
                contentDescription = null,
                Modifier.size(18.dp),
                tint = NozcastColors.TerracottaLight,
            )
        }
    }
}

@Composable
private fun LibraryPreview(catalog: Loadable<CatalogUi>) {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            LibraryScreen(
                catalog, PaddingValues(0.dp), {}, {}, {}, SampleData.shelf.copies, {},
                playlistCount = 2,
                folders = listOf(Folder(1, "Marche", podcastCount = 2), Folder(2, "Cuisine", podcastCount = 1)),
                onOpenInbox = {}, onOpenFolders = {}, onOpenBookmarks = {}, onOpenPlaylists = {}, onOpenHistory = {},
            )
        }
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Preview(name = "Écran étroit, grande police", widthDp = 360, heightDp = 640, fontScale = 1.3f)
@Preview(name = "Très grande police", widthDp = 360, heightDp = 640, fontScale = 2f)
@Preview(name = "Téléphone couché", widthDp = 852, heightDp = 393)
@Composable
private fun LibraryAllPreview() = LibraryPreview(Loadable(SampleData.catalog, loading = false))

@Preview(widthDp = 390, heightDp = 640)
@Composable
private fun LibraryOfflinePreview() = LibraryPreview(Loadable(loading = false, error = LoadError.Unreachable))
