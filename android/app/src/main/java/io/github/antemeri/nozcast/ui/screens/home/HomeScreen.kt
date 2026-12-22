package io.github.antemeri.nozcast.ui.screens.home

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.Hyphens
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.util.Calendar
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.settings.AlertScope
import io.github.antemeri.nozcast.ui.Loadable
import io.github.antemeri.nozcast.ui.components.AlertsCard
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.PebbleButton
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.SwipeableEpisodeRow
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.durationText
import io.github.antemeri.nozcast.ui.model.CatalogUi
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.screens.phone.PhoneCover
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.Pebbles
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private val ScreenPadding = 18.dp
private const val LOAD_AHEAD = 8

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun HomeScreen(
    userName: String,
    catalog: Loadable<CatalogUi>,
    feed: HomeFeedUiState,
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onRefresh: () -> Unit,
    onChooseFeedFilter: (FeedFilter) -> Unit,
    onLoadMoreFeed: () -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenPhone: () -> Unit,
    onOpenHistory: (() -> Unit)? = null,
    onOpenInbox: (() -> Unit)? = null,
    onOpenSettings: () -> Unit,
    onOpenTimer: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onTogglePlayed: (EpisodeUi) -> Unit,
    /** Réponse à la question sur les notifications ; null quand elle n'est pas à poser. */
    onChooseAlerts: ((AlertScope) -> Unit)? = null,
    hour: Int = remember { Calendar.getInstance().get(Calendar.HOUR_OF_DAY) },
) {
    val listState = rememberLazyListState()
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            info.totalItemsCount > 0 && last >= info.totalItemsCount - LOAD_AHEAD
        }
    }
    val feedPinned by remember {
        derivedStateOf {
            val header = listState.layoutInfo.visibleItemsInfo.firstOrNull { it.key == "feed-header" }
            header != null && header.offset <= 0
        }
    }
    LaunchedEffect(nearEnd, feed.hasMore, feed.loading) {
        if (nearEnd && feed.hasMore && !feed.loading) onLoadMoreFeed()
    }

    RefreshBox((catalog.loading && catalog.data != null), onRefresh) {
        LazyColumn(
            Modifier
                .fillMaxSize()
                .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep),
            state = listState,
            contentPadding = contentPadding,
        ) {
            item(key = "header") {
                Box(Modifier.statusBarsPadding().padding(top = 24.dp, bottom = 12.dp)) {
                    Header(userName, hour, onOpenTimer)
                }
            }
            val error = catalog.error
            val data = catalog.data
            if (error != null) {
                item(key = "catalog-error") {
                    val modifier = Modifier.padding(start = ScreenPadding, top = 8.dp, end = ScreenPadding, bottom = 8.dp)
                    if (data == null) {
                        ErrorPanel(error, onRefresh, onOpenSettings, modifier, catalog.errorDetail)
                    } else {
                        ErrorBanner(error, onRefresh, modifier)
                    }
                }
            }
            if (data == null && catalog.loading) {
                item(key = "catalog-loading") { LoadingPanel(Modifier.padding(top = 32.dp)) }
            }
            if (data != null) {
                item(key = "tiles") {
                    Tiles(data.favorites, onOpenPodcast, onOpenPhone)
                }
                if (data.resume.isNotEmpty()) {
                    item(key = "resume") {
                        Resume(
                            episodes = data.resume,
                            onPlay = onPlay,
                            onOpenMenu = onOpenMenu,
                            onOpenHistory = onOpenHistory,
                            modifier = Modifier.padding(top = 18.dp),
                        )
                    }
                }
                if (onChooseAlerts != null) {
                    item(key = "alerts") {
                        AlertsCard(onChooseAlerts, Modifier.padding(start = ScreenPadding, top = 20.dp, end = ScreenPadding))
                    }
                }
                stickyHeader(key = "feed-header") {
                    FeedHeader(
                        selected = feed.filter,
                        pinned = feedPinned,
                        showHistoryLink = data.resume.isEmpty() && onOpenHistory != null,
                        onChoose = onChooseFeedFilter,
                        onOpenHistory = onOpenHistory,
                        onOpenInbox = onOpenInbox,
                    )
                }
                itemsIndexed(feed.episodes, key = { _, ep -> "feed-${ep.id}" }) { index, episode ->
                    val queued = shelf.isQueued(episode.id)
                    SwipeableEpisodeRow(
                        episode = episode,
                        queued = queued,
                        onToggleQueue = { onToggleQueue(episode) },
                        onTogglePlayed = { onTogglePlayed(episode) },
                    ) {
                        CoverEpisodeRow(
                            episode = episode,
                            index = index,
                            queued = queued,
                            copy = shelf.copy(episode.id),
                            onPlay = { onPlay(episode) },
                            onOpen = { onOpenEpisode(episode) },
                            onMenu = { onOpenMenu(episode) },
                            showPodcast = true,
                            playable = episode.playable,
                        )
                    }
                }
                item(key = "feed-footer") {
                    val modifier = Modifier.padding(horizontal = ScreenPadding, vertical = 16.dp)
                    when {
                        feed.error != null && feed.episodes.isEmpty() ->
                            ErrorBanner(feed.error, onRefresh, modifier)
                        feed.loading -> LoadingPanel(Modifier.padding(vertical = 12.dp))
                        feed.episodes.isEmpty() -> Text(
                            stringResource(
                                when (feed.filter) {
                                    FeedFilter.Favorites -> R.string.feed_empty_favorites
                                    FeedFilter.Downloaded -> R.string.feed_empty_downloaded
                                    FeedFilter.Subscribed -> R.string.feed_empty_subscribed
                                }
                            ),
                            modifier,
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        else -> Spacer(Modifier.height(12.dp))
                    }
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward && !feedPinned)
    }
}

@Composable
private fun FeedHeader(
    selected: FeedFilter,
    pinned: Boolean,
    showHistoryLink: Boolean,
    onChoose: (FeedFilter) -> Unit,
    onOpenHistory: (() -> Unit)?,
    onOpenInbox: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val statusBarTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val topPadding by animateDpAsState(
        targetValue = if (pinned) statusBarTop + 8.dp else 20.dp,
        animationSpec = tween(180),
        label = "feed-header-top",
    )
    val bgColor by animateColorAsState(
        targetValue = if (pinned) NozcastColors.Background.copy(alpha = 0.93f) else Color.Transparent,
        animationSpec = tween(180),
        label = "feed-header-bg",
    )
    Column(
        modifier
            .fillMaxWidth()
            .background(bgColor)
            .padding(top = topPadding),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = ScreenPadding),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                stringResource(R.string.home_feed_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleLarge,
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (onOpenInbox != null) {
                    TextButton(onClick = onOpenInbox) {
                        Text(stringResource(R.string.inbox_short))
                    }
                }
                if (showHistoryLink && onOpenHistory != null) {
                    TextButton(onClick = onOpenHistory) {
                        Text(stringResource(R.string.history_title))
                    }
                }
            }
        }
        Row(
            Modifier
                .padding(top = 6.dp, bottom = 8.dp)
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = ScreenPadding),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            FeedFilter.entries.forEach { filter ->
                NozcastChip(
                    label = stringResource(filter.label),
                    selected = selected == filter,
                    onClick = { onChoose(filter) },
                )
            }
        }
        if (pinned) {
            HorizontalDivider(color = NozcastColors.Divider)
        }
    }
}

@Composable
private fun Header(account: String, hour: Int, onOpenTimer: () -> Unit) {
    val userName = account.replaceFirstChar { it.uppercase() }
    Row(
        Modifier.padding(horizontal = ScreenPadding),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            Modifier
                .size(40.dp)
                .background(NozcastColors.Sage, Pebbles.A)
                .clearAndSetSemantics {},
            contentAlignment = Alignment.Center,
        ) {
            Text(
                userName.take(1).uppercase(),
                style = MaterialTheme.typography.titleMedium,
                color = NozcastColors.OnSage,
            )
        }
        val day = hour in 5..17
        val greeting = when {
            userName.isBlank() -> if (day) R.string.greeting_day_plain else R.string.greeting_evening_plain
            else -> if (day) R.string.greeting_day else R.string.greeting_evening
        }
        Text(
            stringResource(greeting, userName),
            Modifier.weight(1f).semantics { heading() },
            style = MaterialTheme.typography.headlineMedium,
        )
        PebbleButton(
            icon = painterResource(R.drawable.ic_moon),
            contentDescription = stringResource(R.string.sleep_timer),
            onClick = onOpenTimer,
            size = 44.dp,
            iconSize = 20.dp,
            shape = Pebbles.B,
            containerColor = NozcastColors.SageContainer,
            contentColor = NozcastColors.OnSageContainer,
        )
    }
}

private class TileData(
    val title: String,
    val cover: CoverStyle,
    val favorite: Boolean = false,
    val onClick: () -> Unit,
)

@Composable
private fun Tiles(
    podcasts: List<PodcastUi>,
    onOpenPodcast: (Long) -> Unit,
    onOpenPhone: () -> Unit,
) {
    val tiles = podcasts.take(5).map { TileData(it.title, it.cover, it.isFavorite) { onOpenPodcast(it.id) } } +
        TileData(stringResource(R.string.phone_title), PhoneCover, false, onOpenPhone)

    Column(
        Modifier.padding(horizontal = ScreenPadding),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        tiles.chunked(2).forEach { pair ->
            Row(
                Modifier.height(IntrinsicSize.Min),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                pair.forEach { Tile(it, Modifier.weight(1f).fillMaxHeight()) }
                if (pair.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun Tile(tile: TileData, modifier: Modifier) {
    Surface(
        onClick = tile.onClick,
        modifier = modifier,
        shape = bubbleShape(16.dp, 6.dp),
        color = NozcastColors.Tile.copy(alpha = 0.92f),
    ) {
        Row(
            Modifier.heightIn(min = 56.dp).height(IntrinsicSize.Min).padding(end = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            CoverArt(
                tile.cover, RoundedCornerShape(topEnd = 22.dp, bottomEnd = 22.dp), tagSize = 17.dp,
                Modifier.width(56.dp).fillMaxHeight(),
            )
            Text(
                tile.title,
                Modifier.weight(1f),
                style = MaterialTheme.typography.titleSmall.copy(
                    fontSize = 14.sp,
                    lineHeight = 17.sp,
                    hyphens = Hyphens.Auto,
                    localeList = LocaleList.current,
                ),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (tile.favorite) {
                Icon(
                    painterResource(R.drawable.ic_star),
                    contentDescription = null,
                    Modifier.size(14.dp),
                    tint = NozcastColors.TerracottaLight,
                )
            }
        }
    }
}

@Composable
private fun Resume(
    episodes: List<EpisodeUi>,
    onPlay: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onOpenHistory: (() -> Unit)?,
    modifier: Modifier,
) {
    val corners = listOf(PinchedCorner.BottomStart, PinchedCorner.TopEnd, PinchedCorner.BottomEnd)
    Column(modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = ScreenPadding),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                stringResource(R.string.home_resume),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleLarge,
            )
            if (onOpenHistory != null) {
                TextButton(onClick = onOpenHistory) {
                    Text(stringResource(R.string.history_title))
                }
            }
        }
        LazyRow(
            contentPadding = PaddingValues(horizontal = ScreenPadding),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            itemsIndexed(episodes, key = { _, episode -> episode.id }) { index, episode ->
                ResumeCard(
                    episode, corners[index % corners.size],
                    onClick = { onPlay(episode) }, onMenu = { onOpenMenu(episode) },
                )
            }
        }
    }
}

@Composable
private fun ResumeCard(episode: EpisodeUi, corner: PinchedCorner, onClick: () -> Unit, onMenu: () -> Unit) {
    Column(
        Modifier
            .width(136.dp)
            .clip(RoundedCornerShape(10.dp))
            .combinedClickable(
                onClickLabel = stringResource(R.string.action_play),
                onLongClickLabel = stringResource(R.string.action_more),
                onLongClick = onMenu,
                onClick = onClick,
            ),
    ) {
        Box {
            CoverArt(
                episode.cover, bubbleShape(28.dp, 10.dp, corner), tagSize = 34.dp,
                Modifier.size(136.dp),
                tagAlignment = Alignment.TopStart,
                tagPadding = PaddingValues(start = 14.dp, top = 14.dp),
                blobs = CoverBlobs.One,
            )
            val photo = episode.cover.smallImage != null
            if (photo) {
                Box(
                    Modifier
                        .matchParentSize()
                        .clip(bubbleShape(28.dp, 10.dp, corner))
                        .background(
                            Brush.verticalGradient(
                                0.6f to Color.Transparent,
                                1f to NozcastColors.Background.copy(alpha = 0.85f),
                            )
                        )
                )
            }
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(12.dp)
                    .fillMaxWidth()
                    .height(4.dp)
                    .background(
                        if (photo) NozcastColors.Text.copy(alpha = 0.35f)
                        else NozcastColors.Background.copy(alpha = 0.45f),
                        CircleShape,
                    ),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth(episode.progress)
                        .height(4.dp)
                        .background(NozcastColors.Text, CircleShape)
                )
            }
        }
        Text(
            episode.title,
            Modifier.padding(top = 8.dp),
            style = MaterialTheme.typography.titleSmall,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            stringResource(R.string.time_remaining, durationText(episode.remainingSeconds)),
            Modifier.padding(top = 2.dp),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Preview(widthDp = 390, heightDp = 844)
@Composable
private fun HomePreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            HomeScreen(
                userName = "Alice",
                catalog = Loadable(SampleData.catalog, loading = false),
                feed = HomeFeedUiState(
                    filter = FeedFilter.Favorites,
                    episodes = SampleData.upNext,
                    loading = false,
                ),
                shelf = SampleData.shelf,
                contentPadding = PaddingValues(0.dp),
                onRefresh = {},
                onChooseFeedFilter = {},
                onLoadMoreFeed = {},
                onOpenPodcast = {},
                onOpenEpisode = {},
                onOpenPhone = {},
                onOpenHistory = {},
                onOpenSettings = {},
                onOpenTimer = {},
                onPlay = {},
                onOpenMenu = {},
                onToggleQueue = {},
                onTogglePlayed = {},
                hour = 22,
            )
        }
    }
}

@Preview(widthDp = 390, heightDp = 500)
@Composable
private fun HomeErrorPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            HomeScreen(
                userName = "Alice",
                catalog = Loadable(loading = false, error = LoadError.Unreachable),
                feed = HomeFeedUiState(loading = false),
                shelf = SampleData.shelf,
                contentPadding = PaddingValues(0.dp),
                onRefresh = {},
                onChooseFeedFilter = {},
                onLoadMoreFeed = {},
                onOpenPodcast = {},
                onOpenEpisode = {},
                onOpenPhone = {},
                onOpenHistory = {},
                onOpenSettings = {},
                onOpenTimer = {},
                onPlay = {},
                onOpenMenu = {},
                onToggleQueue = {},
                onTogglePlayed = {},
                hour = 22,
            )
        }
    }
}
