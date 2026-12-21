package io.github.antemeri.nozcast.ui.screens.explore

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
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
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.ExploreCategory
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

@Composable
fun ExploreScreen(
    state: ExploreUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onChooseCountry: (String) -> Unit,
    onChooseCategory: (String) -> Unit,
    onPreview: (String) -> Unit,
    onFollow: (String) -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    val corners = PinchedCorner.entries

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    ActionIcon(
                        R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                        Modifier.offset(x = (-12).dp),
                    )
                    Text(
                        stringResource(R.string.explore_title),
                        Modifier.semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    if (state.countries.size > 1) {
                        Row(
                            Modifier.horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            state.countries.forEach { code ->
                                NozcastChip(
                                    label = code.uppercase(),
                                    selected = code == state.country,
                                    onClick = { onChooseCountry(code) },
                                )
                            }
                        }
                    }
                    if (state.categories.isNotEmpty()) {
                        Row(
                            Modifier.horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            NozcastChip(
                                label = stringResource(R.string.explore_all_categories),
                                selected = state.category.isEmpty(),
                                onClick = { onChooseCategory("") },
                            )
                            state.categories.forEach { cat ->
                                NozcastChip(
                                    label = cat.name,
                                    selected = cat.id == state.category,
                                    onClick = { onChooseCategory(cat.id) },
                                )
                            }
                        }
                    }
                }
            }
            when {
                state.error != null -> item {
                    ErrorPanel(
                        state.error, onRefresh, onOpenSettings,
                        Modifier.padding(horizontal = 18.dp, vertical = 12.dp),
                    )
                }
                state.loading && state.podcasts.isEmpty() -> item { LoadingPanel() }
            }
            if (state.podcasts.isNotEmpty()) {
                item {
                    Text(
                        stringResource(R.string.explore_popular),
                        Modifier.padding(start = 18.dp, top = 14.dp, end = 18.dp, bottom = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.titleLarge,
                    )
                }
                itemsIndexed(state.podcasts, key = { _, p -> "p:${p.rank}:${p.feedUrl}" }) { index, podcast ->
                    val busy = podcast.feedUrl in state.busy
                    val openOrPreview = {
                        if (podcast.podcastId != null) onOpenPodcast(podcast.podcastId)
                        else onPreview(podcast.feedUrl)
                    }
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !busy, onClick = openOrPreview)
                            .padding(horizontal = 18.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            "${podcast.rank}",
                            Modifier.width(26.dp),
                            style = MaterialTheme.typography.labelLarge.tabularNumbers(),
                            color = NozcastColors.TextSecondary,
                        )
                        CoverArt(
                            podcast.cover, bubbleShape(16.dp, 6.dp, corners[index % corners.size]),
                            tagSize = 18.dp, Modifier.size(54.dp),
                        )
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                podcast.title,
                                style = MaterialTheme.typography.titleSmall,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val subtitle = listOfNotNull(podcast.author, podcast.genre).joinToString(" · ")
                            if (subtitle.isNotEmpty()) {
                                Text(
                                    subtitle,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                        when {
                            busy -> CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
                            podcast.subscribed -> TextButton({ podcast.podcastId?.let(onOpenPodcast) }) {
                                Text(stringResource(R.string.search_followed))
                            }
                            else -> OutlinedButton({ onFollow(podcast.feedUrl) }, contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp)) {
                                Text(stringResource(R.string.search_add), style = MaterialTheme.typography.labelLarge)
                            }
                        }
                    }
                }
            }
            if (state.episodes.isNotEmpty()) {
                item {
                    Text(
                        stringResource(R.string.explore_episodes),
                        Modifier.padding(start = 18.dp, top = 22.dp, end = 18.dp, bottom = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.titleLarge,
                    )
                }
                itemsIndexed(state.episodes, key = { _, e -> "e:${e.rank}:${e.feedUrl}:${e.title}" }) { index, ep ->
                    val busy = ep.feedUrl in state.busy
                    val openOrPreview = {
                        if (ep.podcastId != null) onOpenPodcast(ep.podcastId)
                        else onPreview(ep.feedUrl)
                    }
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clickable(enabled = !busy, onClick = openOrPreview)
                            .padding(horizontal = 18.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            "${ep.rank}",
                            Modifier.width(26.dp),
                            style = MaterialTheme.typography.labelLarge.tabularNumbers(),
                            color = NozcastColors.TextSecondary,
                        )
                        CoverArt(
                            ep.cover, bubbleShape(16.dp, 6.dp, corners[index % corners.size]),
                            tagSize = 18.dp, Modifier.size(48.dp),
                        )
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text(
                                ep.title,
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.Medium,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                ep.show,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (busy) {
                            CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                        }
                    }
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun ExplorePreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            ExploreScreen(
                state = ExploreUiState(
                    country = "fr",
                    countries = listOf("fr", "us"),
                    categories = listOf(ExploreCategory("1487", "Histoire")),
                    podcasts = listOf(
                        ExplorePodcastUi(
                            rank = 1, title = "L'Heure du Phare", author = "Radio Phare", genre = "Histoire",
                            feedUrl = "https://example.org/feed.xml", cover = SampleData.podcast(1).cover,
                            podcastId = null, subscribed = false,
                        ),
                    ),
                    loading = false,
                ),
                contentPadding = PaddingValues(0.dp),
                onBack = {}, onRefresh = {}, onChooseCountry = {}, onChooseCategory = {},
                onPreview = {}, onFollow = {}, onOpenPodcast = {}, onOpenSettings = {},
            )
        }
    }
}
