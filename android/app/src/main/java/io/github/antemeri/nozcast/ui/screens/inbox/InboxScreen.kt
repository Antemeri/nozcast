package io.github.antemeri.nozcast.ui.screens.inbox

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Playlist
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.ChoiceOption
import io.github.antemeri.nozcast.ui.components.ChoiceSheet
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.episodeFacts
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private const val LOAD_AHEAD = 10

@Composable
fun InboxScreen(
    state: InboxUiState,
    playlists: List<Playlist>,
    targetPlaylistId: Long,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseTab: (InboxTab) -> Unit,
    onChooseTargetPlaylist: (Long) -> Unit,
    onCreateTargetPlaylist: (String) -> Unit,
    onChooseWindowDays: (Int) -> Unit,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onKeep: (EpisodeUi) -> Unit,
    onDismissEpisode: (EpisodeUi) -> Unit,
    onRestoreEpisode: (EpisodeUi) -> Unit,
    onDismissAll: () -> Unit,
    onOpenSettings: () -> Unit,
) {
    var cardMode by rememberSaveable { mutableStateOf(true) }
    var pickingTarget by rememberSaveable { mutableStateOf(false) }
    var pickingWindow by rememberSaveable { mutableStateOf(false) }
    var confirmingDismissAll by rememberSaveable { mutableStateOf(false) }
    val activePlaylist = remember(playlists, targetPlaylistId) {
        playlists.firstOrNull { it.id == targetPlaylistId }
    }
    val targetLabel = activePlaylist?.name ?: stringResource(R.string.triage_target_queue)
    val windowLabel = inboxDaysLabel(state.sinceDays)

    if (state.tab == InboxTab.ToTriage && cardMode) {
        TinderInboxLayout(
            state = state,
            targetLabel = targetLabel,
            windowLabel = windowLabel,
            contentPadding = contentPadding,
            onBack = onBack,
            onChooseTab = onChooseTab,
            onToggleMode = { cardMode = false },
            onPickTarget = { pickingTarget = true },
            onPickWindow = { pickingWindow = true },
            onAskDismissAll = { confirmingDismissAll = true },
            onRefresh = onRefresh,
            onPlay = onPlay,
            onOpenEpisode = onOpenEpisode,
            onKeep = onKeep,
            onDismissEpisode = onDismissEpisode,
            onOpenSettings = onOpenSettings,
        )
    } else {
        ListInboxLayout(
            state = state,
            targetLabel = targetLabel,
            windowLabel = windowLabel,
            contentPadding = contentPadding,
            onBack = onBack,
            onChooseTab = onChooseTab,
            onToggleMode = if (state.tab == InboxTab.ToTriage) { { cardMode = true } } else null,
            onPickTarget = if (state.tab == InboxTab.ToTriage) { { pickingTarget = true } } else null,
            onPickWindow = if (state.tab == InboxTab.ToTriage) { { pickingWindow = true } } else null,
            onAskDismissAll = if (state.tab == InboxTab.ToTriage && state.episodes.isNotEmpty()) {
                { confirmingDismissAll = true }
            } else null,
            onRefresh = onRefresh,
            onLoadMore = onLoadMore,
            onPlay = onPlay,
            onOpenEpisode = onOpenEpisode,
            onKeep = onKeep,
            onDismissEpisode = onDismissEpisode,
            onRestoreEpisode = onRestoreEpisode,
            onOpenSettings = onOpenSettings,
        )
    }

    if (pickingTarget) {
        TriageTargetSheet(
            playlists = playlists,
            selectedPlaylistId = activePlaylist?.id ?: 0L,
            onSelect = { id -> onChooseTargetPlaylist(id); pickingTarget = false },
            onCreateAndSelect = { name -> onCreateTargetPlaylist(name); pickingTarget = false },
            onDismiss = { pickingTarget = false },
        )
    }

    if (pickingWindow) {
        ChoiceSheet(
            title = stringResource(R.string.settings_inbox_window),
            options = AppSettings.INBOX_DAYS_CHOICES.map { days ->
                ChoiceOption(days, inboxDaysLabel(days))
            },
            selected = state.sinceDays,
            onSelect = { days -> onChooseWindowDays(days); pickingWindow = false },
            onDismiss = { pickingWindow = false },
        )
    }

    if (confirmingDismissAll) {
        AlertDialog(
            onDismissRequest = { confirmingDismissAll = false },
            title = { Text(stringResource(R.string.inbox_dismiss_all_title)) },
            text = {
                Text(
                    pluralStringResource(
                        R.plurals.inbox_dismiss_all_confirm,
                        state.total.coerceAtLeast(state.episodes.size),
                        state.total.coerceAtLeast(state.episodes.size),
                    )
                )
            },
            confirmButton = {
                TextButton(onClick = { confirmingDismissAll = false; onDismissAll() }) {
                    Text(stringResource(R.string.inbox_dismiss_all))
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmingDismissAll = false }) {
                    Text(stringResource(R.string.action_cancel))
                }
            },
            containerColor = NozcastColors.SurfaceHigh,
        )
    }
}

@Composable
private fun inboxDaysLabel(days: Int): String = stringResource(
    when (days) {
        7 -> R.string.inbox_window_7
        14 -> R.string.inbox_window_14
        21 -> R.string.inbox_window_21
        30 -> R.string.inbox_window_30
        90 -> R.string.inbox_window_90
        else -> R.string.inbox_window_all
    }
)

@Composable
private fun InboxHeader(
    state: InboxUiState,
    targetLabel: String,
    windowLabel: String,
    cardMode: Boolean,
    onBack: () -> Unit,
    onChooseTab: (InboxTab) -> Unit,
    onToggleMode: (() -> Unit)?,
    onPickTarget: (() -> Unit)?,
    onPickWindow: (() -> Unit)?,
    onAskDismissAll: (() -> Unit)?,
) {
    Column(
        Modifier
            .fillMaxWidth()
            .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
            .statusBarsPadding()
            .padding(start = 18.dp, top = 16.dp, end = 12.dp, bottom = 10.dp),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            ActionIcon(
                R.drawable.ic_back,
                stringResource(R.string.action_back),
                onBack,
                Modifier.offset(x = (-12).dp),
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (onToggleMode != null) {
                    TextButton(onClick = onToggleMode) {
                        Text(stringResource(if (cardMode) R.string.inbox_view_list else R.string.inbox_view_cards))
                    }
                }
                if (onAskDismissAll != null) {
                    TextButton(onClick = onAskDismissAll) {
                        Text(stringResource(R.string.inbox_dismiss_all))
                    }
                }
            }
        }
        Text(
            stringResource(R.string.inbox_title),
            Modifier.padding(top = 4.dp).semantics { heading() },
            style = MaterialTheme.typography.headlineMedium,
        )
        Row(
            Modifier.padding(top = 10.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            InboxTab.entries.forEach { tab ->
                val countSuffix = if (state.tab == tab && !state.loading) " (${state.total})" else ""
                NozcastChip(
                    label = stringResource(tab.label) + countSuffix,
                    selected = state.tab == tab,
                    onClick = { onChooseTab(tab) },
                )
            }
        }
        if (onPickTarget != null || onPickWindow != null) {
            Row(
                Modifier.padding(top = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (onPickTarget != null) {
                    Surface(
                        onClick = onPickTarget,
                        shape = bubbleShape(14.dp, 5.dp),
                        color = NozcastColors.SageContainer.copy(alpha = 0.7f),
                    ) {
                        Text(
                            stringResource(R.string.triage_target_chip, targetLabel),
                            Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                            style = MaterialTheme.typography.labelMedium,
                            color = NozcastColors.OnSageContainer,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (onPickWindow != null) {
                    Surface(
                        onClick = onPickWindow,
                        shape = bubbleShape(14.dp, 5.dp),
                        color = NozcastColors.SurfaceHigh,
                    ) {
                        Text(
                            windowLabel,
                            Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                            style = MaterialTheme.typography.labelMedium,
                            color = NozcastColors.TextSecondary,
                            maxLines = 1,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TinderInboxLayout(
    state: InboxUiState,
    targetLabel: String,
    windowLabel: String,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseTab: (InboxTab) -> Unit,
    onToggleMode: () -> Unit,
    onPickTarget: () -> Unit,
    onPickWindow: () -> Unit,
    onAskDismissAll: () -> Unit,
    onRefresh: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onKeep: (EpisodeUi) -> Unit,
    onDismissEpisode: (EpisodeUi) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val haptic = LocalHapticFeedback.current
    val density = LocalDensity.current
    val thresholdPx = with(density) { 115.dp.toPx() }
    val flyOutPx = with(density) { 460.dp.toPx() }

    Column(
        Modifier
            .fillMaxSize()
            .padding(bottom = contentPadding.calculateBottomPadding()),
    ) {
        InboxHeader(
            state = state,
            targetLabel = targetLabel,
            windowLabel = windowLabel,
            cardMode = true,
            onBack = onBack,
            onChooseTab = onChooseTab,
            onToggleMode = onToggleMode,
            onPickTarget = onPickTarget,
            onPickWindow = onPickWindow,
            onAskDismissAll = if (state.episodes.isNotEmpty()) onAskDismissAll else null,
        )

        val top = state.episodes.firstOrNull()
        val next = state.episodes.getOrNull(1)

        when {
            state.error != null && state.episodes.isEmpty() ->
                ErrorPanel(state.error, onRefresh, onOpenSettings, Modifier.padding(18.dp))
            state.loading && state.episodes.isEmpty() ->
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { LoadingPanel() }
            top == null ->
                Box(
                    Modifier.fillMaxSize().padding(horizontal = 28.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            painterResource(R.drawable.ic_check),
                            contentDescription = null,
                            Modifier.size(44.dp),
                            tint = NozcastColors.Sage,
                        )
                        Text(
                            stringResource(R.string.inbox_empty_to_triage),
                            style = MaterialTheme.typography.titleMedium,
                            textAlign = TextAlign.Center,
                        )
                        TextButton(onClick = onRefresh) {
                            Text(stringResource(R.string.action_retry))
                        }
                    }
                }
            else -> {
                key(top.id) {
                    val offsetX = remember { Animatable(0f) }
                    var swipingOut by remember { mutableStateOf(false) }

                    fun triggerSwipe(keep: Boolean) {
                        if (swipingOut) return
                        swipingOut = true
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        scope.launch {
                            offsetX.animateTo(
                                targetValue = if (keep) flyOutPx else -flyOutPx,
                                animationSpec = tween(220),
                            )
                            if (keep) onKeep(top) else onDismissEpisode(top)
                        }
                    }

                    val dragFraction = (abs(offsetX.value) / thresholdPx).coerceIn(0f, 1f)

                    Box(
                        Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 8.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (next != null) {
                            val nextScale = 0.93f + 0.07f * dragFraction
                            TriageEpisodeCard(
                                episode = next,
                                targetLabel = targetLabel,
                                dragX = 0f,
                                thresholdPx = thresholdPx,
                                onClick = {},
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .graphicsLayer {
                                        scaleX = nextScale
                                        scaleY = nextScale
                                        translationY = 26f * (1f - dragFraction)
                                        alpha = 0.55f + 0.45f * dragFraction
                                    },
                            )
                        }

                        TriageEpisodeCard(
                            episode = top,
                            targetLabel = targetLabel,
                            dragX = offsetX.value,
                            thresholdPx = thresholdPx,
                            onClick = { onOpenEpisode(top) },
                            modifier = Modifier
                                .fillMaxWidth()
                                .offset { IntOffset(offsetX.value.roundToInt(), 0) }
                                .graphicsLayer {
                                    rotationZ = (offsetX.value / 32f).coerceIn(-12f, 12f)
                                }
                                .pointerInput(top.id) {
                                    detectHorizontalDragGestures(
                                        onDragEnd = {
                                            if (swipingOut) return@detectHorizontalDragGestures
                                            when {
                                                offsetX.value > thresholdPx -> triggerSwipe(keep = true)
                                                offsetX.value < -thresholdPx -> triggerSwipe(keep = false)
                                                else -> scope.launch {
                                                    offsetX.animateTo(
                                                        0f,
                                                        spring(dampingRatio = Spring.DampingRatioMediumBouncy),
                                                    )
                                                }
                                            }
                                        },
                                        onDragCancel = {
                                            if (!swipingOut) {
                                                scope.launch { offsetX.animateTo(0f) }
                                            }
                                        },
                                        onHorizontalDrag = { _, dragAmount ->
                                            if (!swipingOut) {
                                                scope.launch { offsetX.snapTo(offsetX.value + dragAmount) }
                                            }
                                        },
                                    )
                                },
                        )
                    }

                    // Boutons d'action rapides sous la carte (Ignorer / Écouter / Garder).
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp, vertical = 12.dp),
                        horizontalArrangement = Arrangement.SpaceEvenly,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        TriageRoundButton(
                            icon = R.drawable.ic_close,
                            contentDescription = stringResource(R.string.action_dismiss_episode),
                            containerColor = NozcastColors.SurfaceHigh,
                            contentColor = NozcastColors.TerracottaLight,
                            sizeDp = 60,
                            onClick = { triggerSwipe(keep = false) },
                        )
                        if (top.playable) {
                            TriageRoundButton(
                                icon = R.drawable.ic_play,
                                contentDescription = stringResource(R.string.action_play),
                                containerColor = NozcastColors.Surface,
                                contentColor = NozcastColors.Text,
                                sizeDp = 48,
                                onClick = { onPlay(top) },
                            )
                        }
                        TriageRoundButton(
                            icon = R.drawable.ic_check,
                            contentDescription = stringResource(R.string.inbox_keep_action),
                            containerColor = NozcastColors.SageContainer,
                            contentColor = NozcastColors.OnSageContainer,
                            sizeDp = 60,
                            onClick = { triggerSwipe(keep = true) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun TriageEpisodeCard(
    episode: EpisodeUi,
    targetLabel: String,
    dragX: Float,
    thresholdPx: Float,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val ratio = (dragX / thresholdPx).coerceIn(-1f, 1f)
    val borderColor = when {
        ratio > 0.15f -> NozcastColors.Sage.copy(alpha = ratio)
        ratio < -0.15f -> NozcastColors.TerracottaLight.copy(alpha = -ratio)
        else -> NozcastColors.Divider
    }
    Surface(
        onClick = onClick,
        modifier = modifier,
        shape = bubbleShape(28.dp, 10.dp),
        color = NozcastColors.Surface,
        border = BorderStroke(1.5.dp, borderColor),
        tonalElevation = 4.dp,
    ) {
        Box(Modifier.fillMaxWidth()) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 22.dp, vertical = 22.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                CoverArt(
                    episode.cover,
                    bubbleShape(28.dp, 10.dp),
                    tagSize = 44.dp,
                    Modifier.size(168.dp),
                    blobs = CoverBlobs.One,
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    episode.podcastTitle,
                    style = MaterialTheme.typography.labelLarge,
                    color = NozcastColors.TerracottaLight,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    episode.title,
                    style = MaterialTheme.typography.titleLarge,
                    textAlign = TextAlign.Center,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    episodeFacts(episode),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    stringResource(R.string.inbox_swipe_hint, targetLabel),
                    style = MaterialTheme.typography.labelSmall,
                    color = NozcastColors.TextSecondary.copy(alpha = 0.8f),
                )
            }

            if (ratio > 0.2f) {
                Surface(
                    modifier = Modifier
                        .align(Alignment.TopStart)
                        .padding(18.dp)
                        .graphicsLayer { rotationZ = -10f; alpha = ratio },
                    shape = bubbleShape(12.dp, 4.dp),
                    color = NozcastColors.SageContainer,
                    border = BorderStroke(1.5.dp, NozcastColors.Sage),
                ) {
                    Text(
                        stringResource(R.string.inbox_stamp_keep),
                        Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = NozcastColors.OnSageContainer,
                    )
                }
            } else if (ratio < -0.2f) {
                Surface(
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(18.dp)
                        .graphicsLayer { rotationZ = 10f; alpha = -ratio },
                    shape = bubbleShape(12.dp, 4.dp),
                    color = NozcastColors.SurfaceHigh,
                    border = BorderStroke(1.5.dp, NozcastColors.TerracottaLight),
                ) {
                    Text(
                        stringResource(R.string.inbox_stamp_pass),
                        Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                        color = NozcastColors.TerracottaLight,
                    )
                }
            }
        }
    }
}

@Composable
private fun TriageRoundButton(
    icon: Int,
    contentDescription: String,
    containerColor: Color,
    contentColor: Color,
    sizeDp: Int,
    onClick: () -> Unit,
) {
    Surface(
        onClick = onClick,
        shape = CircleShape,
        color = containerColor,
        modifier = Modifier.size(sizeDp.dp),
        tonalElevation = 2.dp,
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                painterResource(icon),
                contentDescription = contentDescription,
                Modifier.size((sizeDp * 0.42f).dp),
                tint = contentColor,
            )
        }
    }
}

@Composable
private fun ListInboxLayout(
    state: InboxUiState,
    targetLabel: String,
    windowLabel: String,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onChooseTab: (InboxTab) -> Unit,
    onToggleMode: (() -> Unit)?,
    onPickTarget: (() -> Unit)?,
    onPickWindow: (() -> Unit)?,
    onAskDismissAll: (() -> Unit)?,
    onRefresh: () -> Unit,
    onLoadMore: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onKeep: (EpisodeUi) -> Unit,
    onDismissEpisode: (EpisodeUi) -> Unit,
    onRestoreEpisode: (EpisodeUi) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: 0
            info.totalItemsCount > 0 && last >= info.totalItemsCount - LOAD_AHEAD
        }
    }
    LaunchedEffect(nearEnd, state.hasMore, state.loading) {
        if (nearEnd && state.hasMore && !state.loading) onLoadMore()
    }

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item(key = "header") {
                InboxHeader(
                    state = state,
                    targetLabel = targetLabel,
                    windowLabel = windowLabel,
                    cardMode = false,
                    onBack = onBack,
                    onChooseTab = onChooseTab,
                    onToggleMode = onToggleMode,
                    onPickTarget = onPickTarget,
                    onPickWindow = onPickWindow,
                    onAskDismissAll = onAskDismissAll,
                )
            }
            itemsIndexed(state.episodes, key = { _, ep -> ep.id }) { index, episode ->
                TriageRow(
                    episode = episode,
                    index = index,
                    dismissed = state.tab == InboxTab.Dismissed,
                    onOpen = { onOpenEpisode(episode) },
                    onPlay = { onPlay(episode) },
                    onKeep = { onKeep(episode) },
                    onDismiss = { onDismissEpisode(episode) },
                    onRestore = { onRestoreEpisode(episode) },
                )
            }
            item(key = "footer") {
                val modifier = Modifier.padding(horizontal = 18.dp, vertical = 16.dp)
                when {
                    state.error != null && state.episodes.isEmpty() ->
                        ErrorPanel(state.error, onRefresh, onOpenSettings, modifier)
                    state.error != null -> ErrorBanner(state.error, onRefresh, modifier)
                    state.loading -> LoadingPanel()
                    state.episodes.isEmpty() -> Text(
                        stringResource(
                            if (state.tab == InboxTab.Dismissed) R.string.inbox_empty_dismissed
                            else R.string.inbox_empty_to_triage
                        ),
                        modifier,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

@Composable
private fun TriageRow(
    episode: EpisodeUi,
    index: Int,
    dismissed: Boolean,
    onOpen: () -> Unit,
    onPlay: () -> Unit,
    onKeep: () -> Unit,
    onDismiss: () -> Unit,
    onRestore: () -> Unit,
) {
    val corner = PinchedCorner.entries[index % PinchedCorner.entries.size]
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onOpen)
            .padding(start = 18.dp, top = 10.dp, end = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CoverArt(episode.cover, bubbleShape(16.dp, 6.dp, corner), tagSize = 18.dp, Modifier.size(56.dp))
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                episode.title,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                episode.podcastTitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                episodeFacts(episode),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (dismissed) {
            TextButton(onClick = onRestore) {
                Text(stringResource(R.string.action_restore))
            }
        } else {
            ActionIcon(
                R.drawable.ic_check,
                stringResource(R.string.inbox_keep_action),
                onKeep,
                tint = NozcastColors.Sage,
            )
            ActionIcon(
                R.drawable.ic_close,
                stringResource(R.string.action_dismiss_episode),
                onDismiss,
                tint = NozcastColors.TextSecondary,
            )
            if (episode.playable) {
                ActionIcon(
                    R.drawable.ic_play,
                    stringResource(R.string.action_play),
                    onPlay,
                    tint = NozcastColors.TerracottaLight,
                )
            }
        }
    }
}

@Composable
private fun TriageTargetSheet(
    playlists: List<Playlist>,
    selectedPlaylistId: Long,
    onSelect: (Long) -> Unit,
    onCreateAndSelect: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    val defaultName = stringResource(R.string.triage_later_playlist_default)
    var creating by rememberSaveable { mutableStateOf(false) }
    var newName by rememberSaveable { mutableStateOf(defaultName) }

    NozcastSheet(onDismiss) { close ->
        Column(Modifier.padding(top = 18.dp, bottom = 18.dp)) {
            Text(
                stringResource(R.string.triage_target_title),
                Modifier.padding(horizontal = 24.dp).semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                stringResource(R.string.triage_target_subtitle),
                Modifier.padding(horizontal = 24.dp, vertical = 4.dp),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            HorizontalDivider(Modifier.padding(vertical = 10.dp), color = NozcastColors.Divider)
            TargetOptionRow(
                label = stringResource(R.string.triage_target_queue),
                selected = selectedPlaylistId == 0L,
                onClick = { onSelect(0L); close() },
            )
            playlists.forEach { pl ->
                TargetOptionRow(
                    label = pl.name,
                    selected = selectedPlaylistId == pl.id,
                    onClick = { onSelect(pl.id); close() },
                )
            }
            HorizontalDivider(Modifier.padding(vertical = 8.dp), color = NozcastColors.Divider)
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable { creating = true }
                    .padding(horizontal = 24.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Icon(painterResource(R.drawable.ic_queue_add), contentDescription = null, tint = NozcastColors.TerracottaLight)
                Text(
                    stringResource(R.string.triage_target_new_playlist),
                    style = MaterialTheme.typography.bodyLarge,
                    color = NozcastColors.TerracottaLight,
                )
            }
        }
    }

    if (creating) {
        AlertDialog(
            onDismissRequest = { creating = false },
            title = { Text(stringResource(R.string.triage_target_new_playlist)) },
            text = {
                OutlinedTextField(
                    value = newName,
                    onValueChange = { if (it.length <= 60) newName = it },
                    singleLine = true,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = { creating = false; onCreateAndSelect(newName.trim()) },
                    enabled = newName.trim().isNotEmpty(),
                ) { Text(stringResource(R.string.action_create)) }
            },
            dismissButton = {
                TextButton(onClick = { creating = false }) { Text(stringResource(R.string.action_cancel)) }
            },
            containerColor = NozcastColors.SurfaceHigh,
        )
    }
}

@Composable
private fun TargetOptionRow(label: String, selected: Boolean, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 24.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            label,
            style = MaterialTheme.typography.bodyLarge,
            fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
            color = if (selected) NozcastColors.TerracottaLight else MaterialTheme.colorScheme.onSurface,
        )
        if (selected) {
            Icon(painterResource(R.drawable.ic_check), contentDescription = null, tint = NozcastColors.TerracottaLight)
        }
    }
}
