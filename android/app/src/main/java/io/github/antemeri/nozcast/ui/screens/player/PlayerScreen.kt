package io.github.antemeri.nozcast.ui.screens.player

import androidx.annotation.DrawableRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.animateIntAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.displayCutoutPadding
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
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
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import coil3.compose.AsyncImage
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.settings.Sound
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.CoverBlobs
import io.github.antemeri.nozcast.ui.components.LivingBackground
import io.github.antemeri.nozcast.ui.components.NozcastCard
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.PlaybackProgressBar
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.currentChapterIndex
import io.github.antemeri.nozcast.ui.components.displayedImageUrl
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
 * @param voiceLevel niveau de la voix, que suit le fond ; null pour qu'il reste immobile.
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
    onOpenSpeed: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: () -> Unit,
    onPhone: Boolean,
    onOpenQueue: () -> Unit,
    onOpenMenu: () -> Unit,
    chapters: List<Chapter> = emptyList(),
    soundLevels: List<Int> = emptyList(),
    onOpenChapters: (() -> Unit)? = null,
    onShare: (() -> Unit)? = null,
    onAddBookmark: (() -> Unit)? = null,
    voiceLevel: (() -> Float)? = null,
    showChapterImages: Boolean = false,
    hideCover: Boolean = false,
    onCoverPositioned: ((Rect) -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val episode = state.episode
    val tint = rememberCoverTint(episode.cover)
    val scroll = rememberScrollState()
    var rootCoords by remember { mutableStateOf<LayoutCoordinates?>(null) }

    val topBar = @Composable { TopBar(timerSeconds, timerAuto, onCollapse, onOpenTimer, onOpenMenu) }
    val details = @Composable {
        Column {
            EpisodeTitle(episode, onOpenEpisode, Modifier.padding(top = 22.dp))
            if (chapters.isNotEmpty() && onOpenChapters != null) {
                CurrentChapterBanner(
                    chapters = chapters,
                    positionMs = positionMs,
                    color = tint.deepTint(),
                    showImages = showChapterImages,
                    onOpenChapters = onOpenChapters,
                    modifier = Modifier.padding(top = 10.dp),
                )
            }
            Progress(state, chapters, soundLevels, positionMs, onSeek)
            Controls(
                state = state,
                timerActive = timerSeconds != null,
                onTogglePlaying = onTogglePlaying,
                onSkip = onSkip,
                onOpenSpeed = onOpenSpeed,
                onOpenTimer = onOpenTimer,
                modifier = Modifier.padding(top = 8.dp),
            )
            StatusRow(state, onPhone, onOpenQueue, onShare, onAddBookmark, Modifier.padding(top = 2.dp))
            UpNext(state.upNext, tint.deepTint(), onPlay, onOpenQueue, Modifier.padding(top = 4.dp))
        }
    }

    Surface(modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        BoxWithConstraints(
            Modifier
                .fillMaxSize()
                .onGloballyPositioned { rootCoords = it },
        ) {
            val insideBars = Modifier.statusBarsPadding().navigationBarsPadding()
            if (maxWidth >= 560.dp && maxHeight < 480.dp) {
                // Téléphone couché : au-dessus, la pochette pousserait les commandes hors de l'écran.
                // La couleur remplit alors tout, et son bord ne se voit pas : la faire bouger ne servirait à rien.
                Row(
                    Modifier
                        .fillMaxSize()
                        .organicBackground(OrganicBlob.Player, tint)
                        .then(insideBars)
                        .displayCutoutPadding()
                        .padding(horizontal = 20.dp, vertical = 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(28.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    LivingCover(
                        state, tint, hideCover, { rootCoords }, onCoverPositioned,
                        Modifier.widthIn(max = this@BoxWithConstraints.maxWidth * 0.4f),
                    )
                    Column(Modifier.weight(1f).verticalScroll(scroll)) {
                        topBar()
                        details()
                    }
                }
            } else {
                // Défile seulement si tout ne tient pas : petit écran ou grande police.
                Box(Modifier.verticalScroll(scroll)) {
                    // À part et derrière : il bouge sans faire retracer le reste.
                    LivingBackground(
                        tint, voiceLevel?.takeIf { state.moving && !hideCover }, Modifier.matchParentSize(),
                    )
                    Column(insideBars.padding(horizontal = 20.dp, vertical = 10.dp)) {
                        // Poignée discrète indiquant qu'on peut tirer le lecteur vers le bas.
                        Box(
                            Modifier
                                .align(Alignment.CenterHorizontally)
                                .padding(top = 2.dp, bottom = 6.dp)
                                .width(38.dp)
                                .height(4.dp)
                                .clip(CircleShape)
                                .background(NozcastColors.Text.copy(alpha = 0.22f)),
                        )
                        topBar()
                        LivingCover(
                            state, tint, hideCover, { rootCoords }, onCoverPositioned,
                            Modifier
                                .align(Alignment.CenterHorizontally)
                                .padding(start = 10.dp, top = 16.dp, end = 10.dp)
                                .widthIn(max = coverMaxWidth(this@BoxWithConstraints.maxHeight))
                                .fillMaxWidth(),
                        )
                        details()
                    }
                }
            }
            StatusBarScrim(visible = scroll.canScrollBackward)
        }
    }
}

/** Largeur au-delà de laquelle la pochette pousserait le bouton de lecture hors d'une petite fenêtre. */
internal fun coverMaxWidth(windowHeight: Dp): Dp =
    ((windowHeight - ROOM_FOR_CONTROLS) * (330f / 310f)).coerceIn(80.dp, 420.dp)

/** Hauteur de tout ce qui entoure la pochette, de la barre d'état au bouton de lecture. */
private val ROOM_FOR_CONTROLS = 430.dp

@Composable
private fun LivingCover(
    state: PlayerUiState,
    tint: Color,
    hideCover: Boolean,
    root: () -> LayoutCoordinates?,
    onCoverPositioned: ((Rect) -> Unit)?,
    modifier: Modifier,
) {
    // Pochette vivante façon Apple Music : en lecture 100 % nette & lumineuse avec relief ;
    // en pause, repliée à 88 % avec une désaturation légère et reposée.
    val coverScale by animateFloatAsState(
        targetValue = if (state.playing) 1f else 0.88f,
        animationSpec = spring(dampingRatio = 0.68f, stiffness = 360f),
        label = "livingCoverScale",
    )
    val coverElevation by animateDpAsState(
        targetValue = if (state.playing) 24.dp else 4.dp,
        animationSpec = spring(dampingRatio = 0.85f, stiffness = 360f),
        label = "livingCoverElevation",
    )
    val coverSaturation by animateFloatAsState(
        targetValue = if (state.playing) 1f else 0.72f,
        animationSpec = tween(durationMillis = 300),
        label = "livingCoverSaturation",
    )
    val coverDimAlpha by animateFloatAsState(
        targetValue = if (state.playing) 0f else 0.06f,
        animationSpec = tween(durationMillis = 300),
        label = "livingCoverDim",
    )
    Box(
        modifier
            .aspectRatio(330f / 310f)
            .onGloballyPositioned { coverCoords ->
                val screen = root()
                if (onCoverPositioned != null && screen != null && screen.isAttached && coverCoords.isAttached) {
                    val box = screen.localBoundingBoxOf(coverCoords, clipBounds = false)
                    if (box.width > 100f && box.top >= 0f) {
                        onCoverPositioned(box)
                    }
                }
            },
    ) {
        Box(
            Modifier
                .fillMaxSize()
                .graphicsLayer {
                    scaleX = coverScale
                    scaleY = coverScale
                    alpha = if (hideCover) 0f else 1f
                }
                .shadow(
                    elevation = if (hideCover) 0.dp else coverElevation,
                    shape = MaterialTheme.shapes.extraLarge,
                    clip = false,
                    ambientColor = tint,
                    spotColor = tint,
                )
                .clip(MaterialTheme.shapes.extraLarge),
        ) {
            CoverArt(
                state.episode.cover, MaterialTheme.shapes.extraLarge, tagSize = 112.dp,
                Modifier
                    .fillMaxSize()
                    .drawWithContent {
                        if (coverSaturation < 0.99f) {
                            val paint = Paint().apply {
                                colorFilter = ColorFilter.colorMatrix(
                                    ColorMatrix().apply { setToSaturation(coverSaturation) }
                                )
                            }
                            drawIntoCanvas { canvas ->
                                canvas.saveLayer(Rect(0f, 0f, size.width, size.height), paint)
                                drawContent()
                                canvas.restore()
                            }
                        } else {
                            drawContent()
                        }
                        if (coverDimAlpha > 0.005f) {
                            drawRect(Color.Black.copy(alpha = coverDimAlpha))
                        }
                    },
                tagAlignment = Alignment.BottomStart,
                tagPadding = PaddingValues(start = 26.dp, bottom = 20.dp),
                blobs = CoverBlobs.Two,
                title = state.episode.podcastTitle,
                large = true,
            )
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
            // Sans description : « Téléchargé sur votre serveur » est écrit plus bas.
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
private fun Progress(
    state: PlayerUiState,
    chapters: List<Chapter>,
    soundLevels: List<Int>,
    positionMs: () -> Long,
    onSeek: (Long) -> Unit,
) {
    val duration = state.episode.durationSeconds
    val haptics = LocalHapticFeedback.current
    // Pendant le glissement, la barre suit le doigt et non la lecture.
    var target by remember(state.episode.id) { mutableStateOf<Float?>(null) }
    var scrubbing by remember { mutableStateOf(false) }
    val position = target?.let { (it * duration).toInt() }
        ?: (positionMs() / 1000).toInt().coerceIn(0, duration.coerceAtLeast(0))
    val chapterFractions = remember(chapters, duration) {
        if (duration <= 0) emptyList()
        else chapters.mapNotNull { ch ->
            if (ch.startSeconds > 0.0) (ch.startSeconds / duration).toFloat().coerceIn(0f, 1f) else null
        }
    }
    val hoveredChapterIndex = if (chapters.isNotEmpty()) currentChapterIndex(chapters, position) else -1
    var lastHapticChapter by remember(state.episode.id) { mutableIntStateOf(-1) }
    LaunchedEffect(scrubbing, hoveredChapterIndex) {
        if (!scrubbing) {
            lastHapticChapter = -1
        } else if (hoveredChapterIndex >= 0) {
            if (lastHapticChapter >= 0 && lastHapticChapter != hoveredChapterIndex) {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
            }
            lastHapticChapter = hoveredChapterIndex
        }
    }
    val hoveredChapter = chapters.getOrNull(hoveredChapterIndex)

    val timeColor by animateColorAsState(
        targetValue = if (scrubbing) NozcastColors.Text else NozcastColors.OnTintSecondary,
        animationSpec = tween(150),
        label = "scrubberTimeColor",
    )
    val timeScale by animateFloatAsState(
        targetValue = if (scrubbing) 1.07f else 1f,
        animationSpec = tween(150),
        label = "scrubberTimeScale",
    )

    Box(Modifier.fillMaxWidth().padding(top = 6.dp)) {
        Column(Modifier.fillMaxWidth()) {
            PlaybackProgressBar(
                progress = { target ?: if (duration > 0) positionMs() / 1000f / duration else 0f },
                chapterFractions = chapterFractions,
                soundLevels = soundLevels,
                valueText = stringResource(R.string.player_position, formatClock(position), formatClock(duration)),
                onScrubbingChange = { scrubbing = it },
                onSeek = { target = it },
                onSeekFinished = {
                    // Sans durée connue, la barre ne désigne aucun moment de l'épisode.
                    target?.takeIf { duration > 0 }?.let { onSeek((it * duration * 1000).toLong()) }
                    target = null
                    haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
                },
            )
            Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp).offset(y = (-6).dp)) {
                val style = MaterialTheme.typography.bodySmall.tabularNumbers()
                Text(
                    formatClock(position),
                    Modifier
                        .weight(1f)
                        .graphicsLayer {
                            scaleX = timeScale
                            scaleY = timeScale
                            transformOrigin = TransformOrigin(0f, 0.5f)
                        },
                    color = timeColor,
                    fontWeight = if (scrubbing) FontWeight.SemiBold else FontWeight.Normal,
                    style = style,
                )
                Text(
                    "−${formatClock((duration - position).coerceAtLeast(0))}",
                    Modifier.graphicsLayer {
                        scaleX = timeScale
                        scaleY = timeScale
                        transformOrigin = TransformOrigin(1f, 0.5f)
                    },
                    color = timeColor,
                    fontWeight = if (scrubbing) FontWeight.SemiBold else FontWeight.Normal,
                    style = style,
                )
            }
        }

        // Bulle de prévisualisation au-dessus de la barre pendant le glissement (temps + chapitre survolé).
        AnimatedVisibility(
            visible = scrubbing,
            enter = fadeIn(tween(110)) + scaleIn(initialScale = 0.90f, animationSpec = tween(140)),
            exit = fadeOut(tween(110)) + scaleOut(targetScale = 0.92f, animationSpec = tween(110)),
            modifier = Modifier
                .align(Alignment.TopCenter)
                // Posée par son bas : en grande police, elle ne descend pas sur les bâtonnets.
                .graphicsLayer { translationY = -size.height - 2.dp.toPx() }
                .zIndex(2f),
        ) {
            Surface(
                shape = CircleShape,
                color = NozcastColors.SurfaceHigh,
                contentColor = NozcastColors.Text,
                shadowElevation = 6.dp,
            ) {
                Row(
                    Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(
                        formatClock(position),
                        style = MaterialTheme.typography.labelMedium.tabularNumbers(),
                        fontWeight = FontWeight.Bold,
                        color = NozcastColors.TerracottaLight,
                    )
                    if (hoveredChapter != null) {
                        Text(
                            "·",
                            style = MaterialTheme.typography.labelMedium,
                            color = NozcastColors.TextTertiary,
                        )
                        Text(
                            hoveredChapter.title,
                            style = MaterialTheme.typography.labelMedium,
                            fontWeight = FontWeight.Medium,
                            color = NozcastColors.Text,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.widthIn(max = 210.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun Controls(
    state: PlayerUiState,
    timerActive: Boolean,
    onTogglePlaying: () -> Unit,
    onSkip: (Int) -> Unit,
    onOpenSpeed: () -> Unit,
    onOpenTimer: () -> Unit,
    modifier: Modifier,
) {
    Row(
        modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        SpeedButton(state.speed, changed = state.speed != 1f || state.sound != Sound(), onOpenSpeed)
        SkipButton(
            R.drawable.ic_skip_back, state.skipBackSeconds,
            stringResource(R.string.action_skip_back, state.skipBackSeconds),
            kickDegrees = -26f,
            onClick = { onSkip(-state.skipBackSeconds) },
        )
        AnimatedPlayPauseButton(
            playing = state.playing,
            onClick = onTogglePlaying,
        )
        SkipButton(
            R.drawable.ic_skip_forward, state.skipForwardSeconds,
            stringResource(R.string.action_skip_forward, state.skipForwardSeconds),
            kickDegrees = 26f,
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

/** Bouton Play/Pause expressif : ressort tactile, morphisme cercle ↔ squircle et icône animée. */
@Composable
private fun AnimatedPlayPauseButton(
    playing: Boolean,
    onClick: () -> Unit,
) {
    val haptics = LocalHapticFeedback.current
    val interactions = remember { MutableInteractionSource() }
    val pressed by interactions.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.89f else 1f,
        animationSpec = spring(dampingRatio = 0.55f, stiffness = 500f),
        label = "playButtonScale",
    )
    val cornerPercent by animateIntAsState(
        targetValue = if (playing) 30 else 50,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = 420f),
        label = "playButtonCorner",
    )
    val description = stringResource(if (playing) R.string.action_pause else R.string.action_play)
    Surface(
        onClick = {
            haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
            onClick()
        },
        modifier = Modifier
            .size(76.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .semantics {
                role = Role.Button
                contentDescription = description
            },
        shape = RoundedCornerShape(percent = cornerPercent),
        color = NozcastColors.Text,
        contentColor = NozcastColors.Background,
        interactionSource = interactions,
    ) {
        Box(contentAlignment = Alignment.Center) {
            AnimatedContent(
                targetState = playing,
                transitionSpec = {
                    (scaleIn(initialScale = 0.65f, animationSpec = spring(dampingRatio = 0.7f, stiffness = 520f)) +
                        fadeIn(tween(120))) togetherWith
                        (scaleOut(targetScale = 0.65f, animationSpec = tween(100)) + fadeOut(tween(100)))
                },
                label = "playPauseIcon",
            ) { isPlaying ->
                Icon(
                    painter = painterResource(if (isPlaying) R.drawable.ic_pause else R.drawable.ic_play),
                    contentDescription = null,
                    modifier = Modifier.size(31.dp),
                )
            }
        }
    }
}

/** @param changed la vitesse ou le son de ce podcast ne sont pas ceux d'origine. */
@Composable
private fun SpeedButton(speed: Float, changed: Boolean, onClick: () -> Unit) {
    val text = speedText(speed)
    val description = stringResource(R.string.action_speed, text)
    val bg by animateColorAsState(
        if (changed) NozcastColors.Terracotta.copy(alpha = 0.22f) else Color.Transparent,
        tween(180),
        label = "speedButtonBg",
    )
    val fg by animateColorAsState(
        if (changed) NozcastColors.TerracottaLight else NozcastColors.Text,
        tween(180),
        label = "speedButtonFg",
    )
    Box(
        Modifier
            .heightIn(min = 48.dp)
            .semantics {
                role = Role.Button
                contentDescription = description
            }
            .clip(CircleShape)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .clip(CircleShape)
                .background(bg)
                .padding(horizontal = 10.dp, vertical = 6.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text,
                Modifier.clearAndSetSemantics {},
                color = fg,
                style = MaterialTheme.typography.labelLarge.tabularNumbers(),
                fontWeight = FontWeight.ExtraBold,
                maxLines = 1,
                softWrap = false,
            )
        }
    }
}

/** Flèche circulaire avec le nombre de secondes au milieu + impulsion rotative tactile au clic. */
@Composable
private fun SkipButton(
    @DrawableRes icon: Int,
    seconds: Int,
    description: String,
    kickDegrees: Float,
    onClick: () -> Unit,
) {
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()
    val interactions = remember { MutableInteractionSource() }
    val pressed by interactions.collectIsPressedAsState()
    val pressScale by animateFloatAsState(
        targetValue = if (pressed) 0.88f else 1f,
        animationSpec = spring(dampingRatio = 0.6f, stiffness = 520f),
        label = "skipPressScale",
    )
    val kick = remember { Animatable(0f) }

    IconButton(
        onClick = {
            haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
            scope.launch {
                kick.snapTo(0f)
                kick.animateTo(kickDegrees, tween(90))
                kick.animateTo(0f, spring(dampingRatio = 0.55f, stiffness = 420f))
            }
            onClick()
        },
        modifier = Modifier
            .size(56.dp)
            .graphicsLayer {
                scaleX = pressScale
                scaleY = pressScale
            }
            .semantics { contentDescription = description },
        interactionSource = interactions,
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                painterResource(icon),
                contentDescription = null,
                Modifier
                    .size(34.dp)
                    .graphicsLayer { rotationZ = kick.value },
            )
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
    showImages: Boolean,
    onOpenChapters: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val index = currentChapterIndex(chapters, (positionMs() / 1000L).toInt())
    val current = chapters.getOrNull(index)
    val image = current?.displayedImageUrl(showImages)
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
    NozcastTheme {
        PlayerScreen(
            SampleData.player, { 2_472_000 }, 1122, true, {}, {}, {}, {}, {}, {}, {}, {}, false, {}, {},
            soundLevels = SampleData.soundLevels,
        )
    }
}
