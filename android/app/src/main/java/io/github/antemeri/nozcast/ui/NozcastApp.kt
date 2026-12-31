package io.github.antemeri.nozcast.ui

import android.content.Context
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.semantics.hideFromAccessibility
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.util.lerp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.withStarted
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.Launch
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.settings.AlertScope
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.settings.unanswered
import io.github.antemeri.nozcast.ui.components.AddBookmarkDialog
import io.github.antemeri.nozcast.ui.components.BarFade
import io.github.antemeri.nozcast.ui.components.BottomBar
import io.github.antemeri.nozcast.ui.components.MiniPlayer
import io.github.antemeri.nozcast.ui.components.MiniPlayerContent
import io.github.antemeri.nozcast.ui.components.MorphingPlayerOverlay
import io.github.antemeri.nozcast.ui.components.PlayerBackCancelSpring
import io.github.antemeri.nozcast.ui.components.PlayerCollapseSpring
import io.github.antemeri.nozcast.ui.components.PlayerExpandSpring
import io.github.antemeri.nozcast.ui.components.Tab
import io.github.antemeri.nozcast.ui.components.rememberNotificationRequest
import io.github.antemeri.nozcast.ui.components.rememberPlayerMorphState
import io.github.antemeri.nozcast.ui.components.softenBehindBar
import io.github.antemeri.nozcast.ui.format.isWebLink
import io.github.antemeri.nozcast.ui.model.CatalogUi
import io.github.antemeri.nozcast.ui.model.CopyState
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.model.TimerDuration
import io.github.antemeri.nozcast.ui.model.TimerOption
import io.github.antemeri.nozcast.ui.model.TimerUiState
import io.github.antemeri.nozcast.ui.model.withLocal
import io.github.antemeri.nozcast.ui.screens.bookmarks.BookmarksScreen
import io.github.antemeri.nozcast.ui.screens.bookmarks.BookmarksViewModel
import io.github.antemeri.nozcast.ui.screens.episode.EpisodeScreen
import io.github.antemeri.nozcast.ui.screens.episode.EpisodeSheet
import io.github.antemeri.nozcast.ui.screens.episode.EpisodeViewModel
import io.github.antemeri.nozcast.ui.screens.episode.RemoveCopyDialog
import io.github.antemeri.nozcast.ui.screens.explore.ExploreScreen
import io.github.antemeri.nozcast.ui.screens.explore.ExploreViewModel
import io.github.antemeri.nozcast.ui.screens.folders.FolderDetailScreen
import io.github.antemeri.nozcast.ui.screens.folders.FolderDetailViewModel
import io.github.antemeri.nozcast.ui.screens.folders.FoldersScreen
import io.github.antemeri.nozcast.ui.screens.folders.FoldersUiState
import io.github.antemeri.nozcast.ui.screens.folders.FoldersViewModel
import io.github.antemeri.nozcast.ui.screens.history.HistoryScreen
import io.github.antemeri.nozcast.ui.screens.history.HistoryViewModel
import io.github.antemeri.nozcast.ui.screens.home.HomeFeedViewModel
import io.github.antemeri.nozcast.ui.screens.home.HomeScreen
import io.github.antemeri.nozcast.ui.screens.inbox.InboxScreen
import io.github.antemeri.nozcast.ui.screens.inbox.InboxViewModel
import io.github.antemeri.nozcast.ui.screens.library.LibraryScreen
import io.github.antemeri.nozcast.ui.screens.phone.PhoneScreen
import io.github.antemeri.nozcast.ui.screens.player.ChaptersSheet
import io.github.antemeri.nozcast.ui.screens.player.PlayerScreen
import io.github.antemeri.nozcast.ui.screens.player.SpeedSheet
import io.github.antemeri.nozcast.ui.screens.playlists.AddToPlaylistSheet
import io.github.antemeri.nozcast.ui.screens.playlists.PlaylistDetailScreen
import io.github.antemeri.nozcast.ui.screens.playlists.PlaylistDetailViewModel
import io.github.antemeri.nozcast.ui.screens.playlists.PlaylistsScreen
import io.github.antemeri.nozcast.ui.screens.playlists.PlaylistsViewModel
import io.github.antemeri.nozcast.ui.screens.podcast.PodcastActions
import io.github.antemeri.nozcast.ui.screens.podcast.PodcastScreen
import io.github.antemeri.nozcast.ui.screens.podcast.PodcastViewModel
import io.github.antemeri.nozcast.ui.screens.queue.QueueSheet
import io.github.antemeri.nozcast.ui.screens.search.SearchScreen
import io.github.antemeri.nozcast.ui.screens.search.SearchViewModel
import io.github.antemeri.nozcast.ui.screens.settings.SettingsActions
import io.github.antemeri.nozcast.ui.screens.settings.SettingsScreen
import io.github.antemeri.nozcast.ui.screens.settings.SettingsViewModel
import io.github.antemeri.nozcast.ui.screens.stats.StatsScreen
import io.github.antemeri.nozcast.ui.screens.stats.StatsViewModel
import io.github.antemeri.nozcast.ui.screens.timer.SleepTimerSheet
import io.github.antemeri.nozcast.ui.theme.NozcastColors

private const val MOTION_MS = 300

/**
 * Racine de l'appli, en trois couches :
 * 1. les onglets, avec la barre du bas et le mini-lecteur ;
 * 2. le lecteur plein écran, qui monte par-dessus ;
 * 3. le panneau du minuteur, accessible depuis les deux.
 */
@Composable
fun NozcastApp(
    request: Launch? = null,
    onRequestDone: () -> Unit = {},
    timerViewModel: TimerViewModel = viewModel(factory = TimerViewModel.Factory),
    playerViewModel: PlayerViewModel = viewModel(factory = PlayerViewModel.Factory),
    catalogViewModel: CatalogViewModel = viewModel(factory = CatalogViewModel.Factory),
    shelfViewModel: ShelfViewModel = viewModel(factory = ShelfViewModel.Factory),
    playlistsViewModel: PlaylistsViewModel = viewModel(factory = PlaylistsViewModel.Factory),
    foldersViewModel: FoldersViewModel = viewModel(factory = FoldersViewModel.Factory),
) {
    val timer by timerViewModel.state.collectAsStateWithLifecycle()
    val serverCatalog by catalogViewModel.state.collectAsStateWithLifecycle()
    val localProgress by playerViewModel.localProgress.collectAsStateWithLifecycle()
    val player by playerViewModel.state.collectAsStateWithLifecycle()
    val chapters by playerViewModel.chapters.collectAsStateWithLifecycle()
    val soundLevels by playerViewModel.soundLevels.collectAsStateWithLifecycle()
    val playlistsState by playlistsViewModel.state.collectAsStateWithLifecycle()
    val foldersState by foldersViewModel.state.collectAsStateWithLifecycle()
    // Pas de « by » : lire la position ici redessinerait toute l'appli quatre fois par seconde.
    val position = playerViewModel.positionMs.collectAsStateWithLifecycle()
    val positionMs = { position.value }
    val catalog = remember(serverCatalog, localProgress) { serverCatalog.withLocal(localProgress) }
    val savedShelf by shelfViewModel.state.collectAsStateWithLifecycle()
    val shelf = remember(savedShelf, localProgress) { savedShelf.withLocal(localProgress) }
    val upNext = shelf.queue.filter { it.id != player?.episode?.id }
    val navController = rememberNavController()
    val detailStack = rememberDetailStackState()
    // rememberSaveable : la valeur survit à une rotation ou à la mise en veille de l'appli.
    var playerOpen by rememberSaveable { mutableStateOf(false) }
    var timerOpen by rememberSaveable { mutableStateOf(false) }
    var queueOpen by rememberSaveable { mutableStateOf(false) }
    var chaptersOpen by rememberSaveable { mutableStateOf(false) }
    var speedOpen by rememberSaveable { mutableStateOf(false) }
    // Signet en cours d'ajout depuis le lecteur plein écran : (episodeId, positionSeconds).
    var bookmarkingPlayer by remember { mutableStateOf<Pair<Long, Int>?>(null) }
    // Épisode dont le menu « ⋯ » est ouvert, celui qu'on ajoute à une playlist, et celui dont on retire la copie.
    var menuFor by remember { mutableStateOf<EpisodeUi?>(null) }
    var playlistPickerFor by remember { mutableStateOf<EpisodeUi?>(null) }
    var removing by remember { mutableStateOf<EpisodeUi?>(null) }
    // Texte venu d'un partage, d'un raccourci ou d'une commande vocale, tant que l'onglet « Chercher » ne l'a pas pris.
    var searchFor by rememberSaveable { mutableStateOf<String?>(null) }

    // Petit message qui confirme un geste, puis s'efface tout seul.
    val messages = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val resources = LocalResources.current
    val share: (EpisodeUi) -> Unit = { ep -> shareEpisode(context, ep) }
    val say: (Int) -> Unit = { text ->
        messages.currentSnackbarData?.dismiss()
        scope.launch { messages.showSnackbar(resources.getString(text)) }
    }
    val sayUndo: (Int, () -> Unit) -> Unit = { text, onUndo ->
        messages.currentSnackbarData?.dismiss()
        scope.launch {
            val res = messages.showSnackbar(
                message = resources.getString(text),
                actionLabel = resources.getString(R.string.action_undo),
                duration = SnackbarDuration.Short,
            )
            if (res == SnackbarResult.ActionPerformed) onUndo()
        }
    }

    // Un message qui peut porter un nombre : « 12 épisodes mis en file de téléchargement ».
    val notice: (Int, Int?) -> Unit = { text, count ->
        messages.currentSnackbarData?.dismiss()
        scope.launch {
            messages.showSnackbar(
                if (count == null) resources.getString(text) else resources.getQuantityString(text, count, count)
            )
        }
    }
    val isAdmin by catalogViewModel.isAdmin.collectAsStateWithLifecycle()
    val userName by catalogViewModel.userName.collectAsStateWithLifecycle()
    val appSettings by catalogViewModel.appSettings.collectAsStateWithLifecycle()

    // Ici et non dans la carte, qui disparaît dès la réponse.
    val askNotifications = rememberNotificationRequest()
    val chooseAlerts: (AlertScope) -> Unit = { alertScope ->
        catalogViewModel.updateAppSettings { it.copy(alerts = it.alerts.copy(scope = alertScope)) }
        if (alertScope != AlertScope.None) askNotifications()
    }

    val play: (EpisodeUi) -> Unit = {
        playerViewModel.play(it)
        playerOpen = true
    }
    val playAt: (EpisodeUi, Int) -> Unit = { episode, seconds ->
        playerViewModel.playAt(episode, seconds)
        playerOpen = true
    }

    val openTab: (Tab) -> Unit = { tab ->
        detailStack.clear()
        navController.navigate(tab.route) {
            // Chaque onglet s'ouvre juste au-dessus de l'accueil : « retour » y ramène toujours.
            popUpTo(Tab.Home.route)
            launchSingleTop = true
        }
    }

    // Ce que la liste savait déjà de l'épisode ouvert, montré en attendant le serveur.
    var openedEpisode by remember { mutableStateOf<EpisodeUi?>(null) }
    val openEpisode: (EpisodeUi) -> Unit = {
        openedEpisode = it
        playerOpen = false
        detailStack.open(DetailPage.Episode(it.id))
    }

    val openPodcast: (Long) -> Unit = {
        playerOpen = false
        detailStack.open(DetailPage.Podcast(it))
    }
    val enqueue: (EpisodeUi) -> Unit = {
        shelfViewModel.enqueue(it)
        say(R.string.queue_added)
    }
    val toggleQueue: (EpisodeUi) -> Unit = {
        if (shelf.isQueued(it.id)) {
            shelfViewModel.dequeue(it)
            sayUndo(R.string.queue_removed) { shelfViewModel.enqueue(it) }
        } else {
            shelfViewModel.enqueue(it)
            sayUndo(R.string.queue_added) { shelfViewModel.dequeue(it) }
        }
    }
    val toggleDownload: (EpisodeUi) -> Unit = {
        when (shelf.copy(it.id)?.state) {
            CopyState.Done -> removing = it
            CopyState.Waiting -> shelfViewModel.removeCopy(it)
            null, CopyState.Failed, CopyState.NoSpace -> {
                shelfViewModel.download(it)
                say(R.string.phone_started)
            }
        }
    }
    val togglePlayed: (EpisodeUi) -> Unit = {
        val wasQueued = shelf.isQueued(it.id)
        val played = shelfViewModel.togglePlayed(it)
        sayUndo(if (played) R.string.notice_marked_played else R.string.notice_marked_unplayed) {
            shelfViewModel.restoreListening(it, wasQueued)
        }
    }
    val toggleDismiss: (EpisodeUi) -> Unit = { ep ->
        val next = !ep.dismissed
        catalogViewModel.setDismissed(ep.id, next) { ok ->
            if (ok) {
                sayUndo(if (next) R.string.notice_episode_dismissed else R.string.notice_episode_restored) {
                    catalogViewModel.setDismissed(ep.id, !next)
                }
            } else {
                say(R.string.inbox_action_failed)
            }
        }
    }
    val markOlderPlayed: (EpisodeUi) -> Unit = { ep ->
        catalogViewModel.markOlderPlayed(ep.podcastId, ep.id) { marked ->
            when {
                marked == null -> say(R.string.inbox_action_failed)
                marked == 0 -> say(R.string.notice_marked_older_none)
                else -> notice(R.plurals.notice_marked_older, marked)
            }
        }
    }
    val playPlaylist: (List<EpisodeUi>) -> Unit = { episodes ->
        if (episodes.isNotEmpty()) {
            play(episodes.first())
            episodes.drop(1).forEach { ep -> shelfViewModel.enqueue(ep) }
        }
    }
    LaunchedEffect(playlistsViewModel) {
        playlistsViewModel.messages.collect { say(it) }
    }
    LaunchedEffect(foldersViewModel) {
        foldersViewModel.messages.collect { say(it) }
    }
    LaunchedEffect(serverCatalog.data != null) {
        if (serverCatalog.data != null) {
            playlistsViewModel.load(refreshing = playlistsState.playlists.isNotEmpty())
            foldersViewModel.load(refreshing = foldersState.folders.isNotEmpty())
        }
    }

    // Une liste gardée peut dater d'avant la dernière écoute : elle ne choisit pas l'épisode proposé.
    LaunchedEffect(serverCatalog.data, serverCatalog.stale) {
        serverCatalog.data?.takeIf { !serverCatalog.stale }?.let { playerViewModel.suggest(it.resume.firstOrNull()) }
    }
    LaunchedEffect(request) {
        if (request == null) return@LaunchedEffect
        // Appli fermée, les onglets n'existent pas encore : les attendre pour pouvoir en changer.
        navController.currentBackStackEntryFlow.first()
        if (request != Launch.Player) {
            // Un panneau resté ouvert cacherait ce qu'on vient de demander.
            timerOpen = false
            queueOpen = false
            chaptersOpen = false
            speedOpen = false
            bookmarkingPlayer = null
            menuFor = null
            playlistPickerFor = null
            removing = null
            playerOpen = false
        }
        when (request) {
            Launch.Player -> playerOpen = true
            Launch.Resume -> {
                openTab(Tab.Home)
                playerViewModel.resume { if (it) playerOpen = true else say(R.string.resume_nothing) }
            }
            Launch.Queue -> queueOpen = true
            Launch.Inbox -> detailStack.open(DetailPage.Inbox)
            Launch.News -> {
                val alone = catalogViewModel.announcedAlone()
                when {
                    alone != null -> {
                        openedEpisode = null
                        detailStack.open(DetailPage.Episode(alone))
                    }
                    appSettings.showInbox -> detailStack.open(DetailPage.Inbox)
                    else -> openTab(Tab.Home)
                }
            }
            is Launch.Search -> {
                openTab(Tab.Search)
                searchFor = request.text
            }
            is Launch.Listen -> {
                // Si rien ne correspond, il reste ce que la recherche a trouvé de proche.
                openTab(Tab.Search)
                searchFor = request.words
                playerViewModel.listen(request.words) { if (it) playerOpen = true }
            }
        }
        onRequestDone() // en dernier : l'effet recommence quand la demande change
    }

    // À l'arrêt de la lecture, les listes du serveur ont changé : on les relit discrètement.
    val playing = player?.playing == true
    var hasPlayed by remember { mutableStateOf(false) }
    LaunchedEffect(playing) {
        if (playing) hasPlayed = true
        else if (hasPlayed) {
            delay(1_500) // le temps que la dernière position parte
            catalogViewModel.refresh(quiet = true)
        }
    }
    // Appelé à chaque retour au premier plan.
    LifecycleResumeEffect(Unit) {
        catalogViewModel.refreshIfOld()
        playerViewModel.onOpened()
        onPauseOrDispose {}
    }

    val playerVisible = playerOpen && player != null
    val morph = rememberPlayerMorphState(initialExpanded = playerVisible)

    LaunchedEffect(playerVisible) {
        if (playerVisible) {
            playerViewModel.onOpened()
            morph.backProgress = 0f
            morph.isDragging = false
            morph.expansion.animateTo(1f, PlayerExpandSpring)
        } else {
            val start = morph.progress
            morph.backProgress = 0f
            morph.isDragging = false
            val velocity = morph.pendingCollapseVelocity
            morph.pendingCollapseVelocity = 0f
            morph.expansion.snapTo(start)
            morph.expansion.animateTo(0f, PlayerCollapseSpring, initialVelocity = velocity)
        }
    }

    Box(
        Modifier
            .fillMaxSize()
            .onSizeChanged { morph.rootSize = it },
    ) {
        MainLayer(
            catalog = catalog,
            shelf = shelf,
            localProgress = localProgress,
            onRefresh = { catalogViewModel.refresh() },
            navController = navController,
            detailStack = detailStack,
            openTab = openTab,
            searchFor = searchFor,
            onSearchTaken = { searchFor = null },
            playerOpen = playerVisible,
            morphProgress = { morph.progress },
            miniPlayer = {
                player?.let {
                    MiniPlayer(
                        state = it,
                        positionMs = positionMs,
                        timerSeconds = timer.countdownSeconds,
                        onOpen = { playerOpen = true },
                        onTogglePlaying = playerViewModel::togglePlaying,
                        onCoverPositioned = { rect ->
                            if (!morph.isVisible) morph.miniCoverBounds = rect
                        },
                        modifier = Modifier
                            .padding(start = 10.dp, end = 10.dp, bottom = 8.dp)
                            .onGloballyPositioned { coords ->
                                if (!morph.isVisible) morph.miniBounds = coords.boundsInRoot()
                            }
                            .graphicsLayer { alpha = if (morph.isVisible) 0f else 1f },
                    )
                }
            },
            onPlay = play,
            playingEpisode = player?.takeIf { it.playing }?.episode?.id,
            onPause = playerViewModel::togglePlaying,
            openedEpisode = openedEpisode,
            onOpenEpisode = openEpisode,
            onOpenPodcast = openPodcast,
            onOpenMenu = { menuFor = it },
            onSay = say,
            onNotice = notice,
            onPlayAt = playAt,
            isAdmin = isAdmin,
            userName = userName.orEmpty(),
            appSettings = appSettings,
            onChooseTriageTarget = { playlistId ->
                catalogViewModel.updateAppSettings { it.copy(triageTargetPlaylistId = playlistId) }
            },
            onChooseInboxDays = { days ->
                catalogViewModel.updateAppSettings { it.copy(inboxDays = days) }
            },
            onChooseAlerts = chooseAlerts,
            onCreateTriagePlaylist = { name ->
                catalogViewModel.createPlaylistForTriage(name) {
                    playlistsViewModel.load(refreshing = true)
                    say(R.string.playlist_created)
                }
            },
            onAddEpisodeToPlaylist = { playlistId, episodeId, onFailed ->
                playlistsViewModel.addEpisode(playlistId, episodeId, onFailed)
            },
            onEnqueue = enqueue,
            onToggleQueue = toggleQueue,
            onToggleDownload = toggleDownload,
            onTogglePlayed = togglePlayed,
            onSayUndo = sayUndo,
            playlistsState = playlistsState,
            onRefreshPlaylists = { playlistsViewModel.load(refreshing = true) },
            onCreatePlaylist = { name -> playlistsViewModel.create(name) },
            onPlayPlaylist = playPlaylist,
            foldersState = foldersState,
            onRefreshFolders = { foldersViewModel.load(refreshing = true) },
            onCreateFolder = { name, podcastId -> foldersViewModel.create(name, addPodcastId = podcastId) },
            onToggleFolderPodcast = { folderId, podcastId, currentlyIn ->
                foldersViewModel.togglePodcast(folderId, podcastId, currentlyIn)
            },
            onOpenEpisodeById = { id ->
                openedEpisode = null
                playerOpen = false
                detailStack.open(DetailPage.Episode(id))
            },
            onOpenTimer = { timerOpen = true },
            timer = timer,
            onTimerDuration = timerViewModel::setDuration,
            onTimerToggle = timerViewModel::toggleOption,
            onTimerFrom = timerViewModel::setFrom,
            onTimerTo = timerViewModel::setTo,
            // Sous le lecteur, TalkBack ne doit plus lire les onglets cachés, et l'arrière-plan recule doucement.
            modifier = Modifier
                .graphicsLayer {
                    val t = morph.progress
                    if (t > 0.001f) {
                        val scale = lerp(1f, 0.94f, t)
                        scaleX = scale
                        scaleY = scale
                        shape = RoundedCornerShape(lerp(0f, 24f, t).dp)
                        clip = true
                    }
                    // Le lecteur ouvert le cache en entier : inutile de le redessiner à chaque souffle du fond.
                    if (t >= 0.999f) alpha = 0f
                }
                .then(if (playerVisible) Modifier.semantics { hideFromAccessibility() } else Modifier),
        )

        // Appelé inconditionnellement comme demandé par PredictiveBackHandler (après MainLayer pour primer sur DetailHost).
        PredictiveBackHandler(enabled = playerVisible) { progress ->
            try {
                progress.collect { event -> morph.backProgress = event.progress.coerceIn(0f, 1f) }
                playerOpen = false
            } catch (cancelled: CancellationException) {
                // Lancer le retour sur un scope vivant : la coroutine du geste vient d'être annulée.
                scope.launch {
                    animate(morph.backProgress, 0f, animationSpec = PlayerBackCancelSpring) { value, _ ->
                        morph.backProgress = value
                    }
                }
                throw cancelled
            }
        }

        player?.let { current ->
            MorphingPlayerOverlay(
                morph = morph,
                episode = current.episode,
                playing = current.playing,
                onCollapse = { playerOpen = false },
                scope = scope,
                fullContent = { hideCover ->
                    PlayerScreen(
                        state = current.copy(upNext = upNext),
                        positionMs = positionMs,
                        timerSeconds = timer.countdownSeconds,
                        timerAuto = timer.auto,
                        onCollapse = { playerOpen = false },
                        onOpenTimer = { timerOpen = true },
                        onTogglePlaying = playerViewModel::togglePlaying,
                        onSkip = playerViewModel::skip,
                        onSeek = playerViewModel::seekTo,
                        onOpenSpeed = { speedOpen = true },
                        onPlay = playerViewModel::play,
                        onOpenEpisode = { openEpisode(current.episode) },
                        onPhone = shelf.copy(current.episode.id)?.done == true,
                        onOpenQueue = { queueOpen = true },
                        onOpenMenu = { menuFor = current.episode },
                        chapters = chapters,
                        soundLevels = soundLevels,
                        onOpenChapters = if (chapters.isNotEmpty()) { { chaptersOpen = true } } else null,
                        onShare = current.episode.link.takeIf(::isWebLink)?.let { { share(current.episode) } },
                        onAddBookmark = if (appSettings.showBookmarks) {
                            {
                                bookmarkingPlayer = current.episode.id to (positionMs() / 1000L).toInt().coerceAtLeast(0)
                            }
                        } else null,
                        voiceLevel = if (appSettings.livingPlayer) playerViewModel::voiceLevel else null,
                        showChapterImages = appSettings.chapterImages,
                        hideCover = hideCover,
                        onCoverPositioned = { rect -> morph.fullCoverBounds = rect },
                    )
                },
                miniContent = { hideCover ->
                    MiniPlayerContent(
                        state = current,
                        positionMs = positionMs,
                        timerSeconds = timer.countdownSeconds,
                        onTogglePlaying = playerViewModel::togglePlaying,
                        hideCover = hideCover,
                    )
                },
            )
        }

        if (timerOpen) {
            SleepTimerSheet(
                state = timer,
                onDismiss = { timerOpen = false },
                onStart = timerViewModel::start,
                onStop = timerViewModel::stop,
                onExtend = timerViewModel::extend,
                onChooseDuration = timerViewModel::choose,
                onOpenSettings = {
                    // Le panneau se ferme de lui-même ; le lecteur plein écran aussi, s'il est ouvert.
                    playerOpen = false
                    openTab(Tab.Settings)
                },
            )
        }
        if (queueOpen) {
            QueueSheet(
                queue = upNext,
                onDismiss = { queueOpen = false },
                onPlay = playerViewModel::play,
                onRemove = shelfViewModel::dequeue,
                onReorder = shelfViewModel::reorder,
            )
        }
        if (chaptersOpen && chapters.isNotEmpty()) {
            ChaptersSheet(
                chapters = chapters,
                positionSeconds = (positionMs() / 1000L).toInt(),
                onDismiss = { chaptersOpen = false },
                onSeek = { secs -> playerViewModel.seekTo(secs * 1000L) },
                showChapterImages = appSettings.chapterImages,
            )
        }
        if (speedOpen) {
            player?.let { current ->
                SpeedSheet(
                    speed = current.speed,
                    sound = current.sound,
                    podcastTitle = current.episode.podcastTitle,
                    onSelectSpeed = playerViewModel::setSpeed,
                    onChangeSound = playerViewModel::changeSound,
                    onDismiss = { speedOpen = false },
                )
            }
        }
        bookmarkingPlayer?.let { (episodeId, posSec) ->
            AddBookmarkDialog(
                positionSeconds = posSec,
                onConfirm = { note ->
                    bookmarkingPlayer = null
                    playerViewModel.addBookmark(episodeId, posSec.toDouble(), note) { ok ->
                        say(if (ok) R.string.bookmark_saved else R.string.bookmark_error)
                    }
                },
                onDismiss = { bookmarkingPlayer = null },
            )
        }
        menuFor?.let {
            EpisodeSheet(
                episode = it,
                shelf = shelf,
                onDismiss = { menuFor = null },
                onToggleQueue = toggleQueue,
                onToggleDownload = toggleDownload,
                onTogglePlayed = togglePlayed,
                onToggleDismiss = if (appSettings.showInbox) toggleDismiss else null,
                onMarkOlderPlayed = markOlderPlayed,
                onAddToPlaylist = if (appSettings.showPlaylists) {
                    { ep ->
                        playlistsViewModel.load(refreshing = playlistsState.playlists.isNotEmpty())
                        playlistPickerFor = ep
                    }
                } else null,
                onOpenEpisode = openEpisode,
                onOpenPodcast = openPodcast,
                onShare = if (isWebLink(it.link)) share else null,
            )
        }
        playlistPickerFor?.let { ep ->
            AddToPlaylistSheet(
                playlists = playlistsState.playlists,
                loading = playlistsState.loading,
                onDismiss = { playlistPickerFor = null },
                onSelect = { playlistId -> playlistsViewModel.addEpisode(playlistId, ep.id) },
                onCreateAndAdd = { name -> playlistsViewModel.create(name, addEpisodeId = ep.id) },
            )
        }
        removing?.let {
            RemoveCopyDialog(
                onConfirm = {
                    shelfViewModel.removeCopy(it)
                    removing = null
                    say(R.string.phone_removed)
                },
                onDismiss = { removing = null },
            )
        }
        SnackbarHost(
            messages,
            Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(bottom = if (playerOpen) 8.dp else 140.dp), // au-dessus du mini-lecteur
        ) {
            Snackbar(
                it, shape = MaterialTheme.shapes.small,
                containerColor = NozcastColors.SurfaceHigh, contentColor = NozcastColors.Text,
                actionColor = NozcastColors.TerracottaLight,
            )
        }
    }
}

private fun ShelfUi.withLocal(local: Map<Long, LocalProgress>) = ShelfUi(
    queue = queue.withLocal(local),
    copies = copies.map { it.copy(episode = it.episode.withLocal(local[it.episode.id])) },
)

/** Applique aux listes les positions gardées sur le téléphone. */
private fun Loadable<CatalogUi>.withLocal(local: Map<Long, LocalProgress>): Loadable<CatalogUi> {
    val catalog = data ?: return this
    return copy(
        data = catalog.copy(
            resume = catalog.resume.withLocal(local).filter { it.listening != Listening.Played },
        )
    )
}

@Composable
private fun MainLayer(
    catalog: Loadable<CatalogUi>,
    shelf: ShelfUi,
    localProgress: Map<Long, LocalProgress>,
    onRefresh: () -> Unit,
    navController: NavHostController,
    detailStack: DetailStackState,
    openTab: (Tab) -> Unit,
    searchFor: String?,
    onSearchTaken: () -> Unit,
    playerOpen: Boolean,
    morphProgress: () -> Float,
    miniPlayer: @Composable () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    playingEpisode: Long?,
    onPause: () -> Unit,
    openedEpisode: EpisodeUi?,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenPodcast: (Long) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
    onSay: (Int) -> Unit,
    onNotice: (Int, Int?) -> Unit,
    onPlayAt: (EpisodeUi, Int) -> Unit,
    isAdmin: Boolean,
    userName: String,
    appSettings: AppSettings,
    onChooseTriageTarget: (Long) -> Unit,
    onChooseInboxDays: (Int) -> Unit,
    onChooseAlerts: (AlertScope) -> Unit,
    onCreateTriagePlaylist: (String) -> Unit,
    onAddEpisodeToPlaylist: (playlistId: Long, episodeId: Long, onFailed: () -> Unit) -> Unit,
    onEnqueue: (EpisodeUi) -> Unit,
    onToggleQueue: (EpisodeUi) -> Unit,
    onToggleDownload: (EpisodeUi) -> Unit,
    onTogglePlayed: (EpisodeUi) -> Unit,
    onSayUndo: (Int, () -> Unit) -> Unit,
    playlistsState: io.github.antemeri.nozcast.ui.screens.playlists.PlaylistsUiState,
    onRefreshPlaylists: () -> Unit,
    onCreatePlaylist: (String) -> Unit,
    onPlayPlaylist: (List<EpisodeUi>) -> Unit,
    foldersState: FoldersUiState,
    onRefreshFolders: () -> Unit,
    onCreateFolder: (String, Long?) -> Unit,
    onToggleFolderPodcast: (Long, Long, Boolean) -> Unit,
    onOpenEpisodeById: (Long) -> Unit,
    onOpenTimer: () -> Unit,
    timer: TimerUiState,
    onTimerDuration: (TimerDuration) -> Unit,
    onTimerToggle: (TimerOption) -> Unit,
    onTimerFrom: (Int) -> Unit,
    onTimerTo: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val entry by navController.currentBackStackEntryAsState()
    val route = entry?.destination?.route
    // Chaque page de détail garde en surbrillance l'onglet dont elle dépend.
    val selected = when (detailStack.current) {
        null -> Tab.entries.firstOrNull { it.route == route } ?: Tab.Home
        DetailPage.Stats -> Tab.Settings
        DetailPage.Explore -> Tab.Search
        DetailPage.Inbox -> Tab.Home
        else -> Tab.Library
    }
    val openPhone = { detailStack.open(DetailPage.Phone) }
    val openHistory = { detailStack.open(DetailPage.History) }
    val openInbox = { detailStack.open(DetailPage.Inbox) }
    val openBookmarks = { detailStack.open(DetailPage.Bookmarks) }
    val openFolders = { detailStack.open(DetailPage.Folders) }
    val openFolder: (Long) -> Unit = { id -> detailStack.open(DetailPage.FolderDetail(id)) }
    val openExplore = { detailStack.open(DetailPage.Explore) }
    val openPlaylists = { detailStack.open(DetailPage.Playlists) }
    val openPlaylist: (Long) -> Unit = { id -> detailStack.open(DetailPage.PlaylistDetail(id)) }
    val openStats = { detailStack.open(DetailPage.Stats) }

    // Scaffold place la barre du bas et donne aux écrans la marge à laisser sous leur contenu.
    Scaffold(
        modifier = modifier,
        containerColor = MaterialTheme.colorScheme.background,
        contentColor = MaterialTheme.colorScheme.onBackground,
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        bottomBar = {
            Column(Modifier.padding(top = BarFade)) {
                miniPlayer()
                BottomBar(
                    selected = selected,
                    onSelect = openTab,
                    modifier = Modifier.graphicsLayer {
                        val t = morphProgress()
                        if (t > 0.001f) {
                            translationY = size.height * (t * 1.25f).coerceIn(0f, 1f)
                            alpha = (1f - t * 2.2f).coerceIn(0f, 1f)
                        }
                    },
                )
            }
        },
    ) { padding ->
        Box(Modifier.fillMaxSize().softenBehindBar(padding::calculateBottomPadding)) {
            NavHost(
                navController = navController,
                startDestination = Tab.Home.route,
                // Sous une page de détail, TalkBack ne doit plus lire l'onglet caché.
                modifier = if (detailStack.isNotEmpty) Modifier.semantics { hideFromAccessibility() } else Modifier,
                enterTransition = { fadeIn(tween(MOTION_MS)) },
                exitTransition = { fadeOut(tween(MOTION_MS)) },
            ) {
                tab(Tab.Home.route) {
                    val feedVm = viewModel<HomeFeedViewModel>(factory = HomeFeedViewModel.Factory)
                    val feedState by feedVm.state.collectAsStateWithLifecycle()
                    val hasFavorites = catalog.data?.podcasts?.any { it.isFavorite } == true
                    LaunchedEffect(catalog.data != null, hasFavorites) {
                        if (catalog.data != null) feedVm.syncDefaultFilter(hasFavorites)
                    }
                    HomeScreen(
                        userName = userName,
                        catalog = catalog,
                        feed = remember(feedState, localProgress) {
                            feedState.copy(episodes = feedState.episodes.withLocal(localProgress))
                        },
                        shelf = shelf,
                        contentPadding = padding,
                        onRefresh = {
                            onRefresh()
                            feedVm.refresh()
                        },
                        onChooseFeedFilter = feedVm::choose,
                        onLoadMoreFeed = feedVm::loadMore,
                        onOpenPodcast = onOpenPodcast,
                        onOpenEpisode = onOpenEpisode,
                        onOpenPhone = openPhone,
                        onOpenHistory = if (appSettings.showHistory) openHistory else null,
                        onOpenInbox = if (appSettings.showInbox) openInbox else null,
                        onOpenSettings = { openTab(Tab.Settings) },
                        onOpenTimer = onOpenTimer,
                        onPlay = onPlay,
                        onOpenMenu = onOpenMenu,
                        onToggleQueue = onToggleQueue,
                        onTogglePlayed = onTogglePlayed,
                        onChooseAlerts = onChooseAlerts.takeIf {
                            appSettings.alerts.unanswered && catalog.data?.podcasts?.any { !it.paused } == true
                        },
                    )
                }
                tab(Tab.Search.route) {
                    val search = viewModel<SearchViewModel>(factory = SearchViewModel.Factory)
                    val state by search.state.collectAsStateWithLifecycle()
                    LaunchedEffect(search) { search.messages.collect { onSay(it) } }
                    val here = LocalLifecycleOwner.current.lifecycle
                    var readyToType by remember { mutableStateOf(false) }
                    LaunchedEffect(searchFor) {
                        val text = searchFor ?: return@LaunchedEffect
                        // Rouvert alors qu'il était à l'écran, l'onglet existe deux fois le temps de l'animation : l'ancien,
                        // déjà arrêté, ne prend rien.
                        here.withStarted {
                            if (text.isEmpty()) readyToType = true else search.type(text)
                            onSearchTaken()
                        }
                    }
                    val context = LocalContext.current
                    SearchScreen(
                        state = remember(state, localProgress) {
                            state.copy(episodes = state.episodes.withLocal(localProgress))
                        },
                        podcasts = catalog.data?.podcasts.orEmpty(),
                        shelf = shelf,
                        contentPadding = padding,
                        onQueryChange = search::type,
                        onRetry = search::retry,
                        onOpenSettings = { openTab(Tab.Settings) },
                        onOpenPodcast = onOpenPodcast,
                        onPlay = onPlay,
                        onOpenEpisode = onOpenEpisode,
                        onOpenMenu = onOpenMenu,
                        onFollow = search::follow,
                        onAddAddress = search::addAddress,
                        onChooseSource = search::chooseDirectorySource,
                        onOpenExplore = if (isAdmin) openExplore else null,
                        onToggleQueue = onToggleQueue,
                        onTogglePlayed = onTogglePlayed,
                        onShareAddress = { shareText(context, it) },
                        readyToType = readyToType,
                        onTyping = { readyToType = false },
                    )
                }
                tab(Tab.Library.route) {
                    LibraryScreen(
                        catalog = catalog,
                        contentPadding = padding,
                        onRefresh = {
                            onRefresh()
                            onRefreshFolders()
                        },
                        onOpenSettings = { openTab(Tab.Settings) },
                        onOpenPodcast = onOpenPodcast,
                        copies = shelf.copies,
                        onOpenPhone = openPhone,
                        playlistCount = playlistsState.playlists.size,
                        folders = if (appSettings.showFolders) foldersState.folders else emptyList(),
                        onOpenInbox = if (appSettings.showInbox) openInbox else null,
                        onOpenFolders = if (appSettings.showFolders) openFolders else null,
                        onOpenFolder = if (appSettings.showFolders) openFolder else null,
                        onOpenBookmarks = if (appSettings.showBookmarks) openBookmarks else null,
                        onOpenPlaylists = if (appSettings.showPlaylists) openPlaylists else null,
                        onOpenHistory = if (appSettings.showHistory) openHistory else null,
                    )
                }
                tab(Tab.Settings.route) {
                    val settings = viewModel<SettingsViewModel>(factory = SettingsViewModel.Factory)
                    val state by settings.state.collectAsStateWithLifecycle()
                    val app by settings.app.collectAsStateWithLifecycle()
                    val autoCompletePercent by settings.autoCompletePercent.collectAsStateWithLifecycle()
                    // Épisodes réellement sur le téléphone, et la place qu'ils prennent.
                    val onPhone = remember(shelf.copies) { shelf.copies.filter { copy -> copy.done } }
                    SettingsScreen(
                        state = state,
                        app = app,
                        timer = timer,
                        phoneEpisodes = onPhone.size,
                        phoneBytes = onPhone.sumOf { copy -> copy.bytes },
                        contentPadding = padding,
                        token = settings.token,
                        actions = SettingsActions(
                            onAddressChange = settings::setAddress,
                            onConnect = settings::connect,
                            onEdit = settings::edit,
                            onCancel = settings::cancel,
                            onRetry = settings::retryCheck,
                            onChangeApp = settings::change,
                            onTimerDuration = onTimerDuration,
                            onTimerToggle = onTimerToggle,
                            onTimerFrom = onTimerFrom,
                            onTimerTo = onTimerTo,
                            onOpenPhone = openPhone,
                            onOpenStats = openStats,
                            onScanQr = settings::applyQr,
                            onCheckUpdate = settings::checkForUpdate,
                            onAutoComplete = settings::setAutoCompletePercent,
                        ),
                        autoCompletePercent = autoCompletePercent,
                    )
                }
            }

            DetailHost(state = detailStack, backEnabled = !playerOpen) { page ->
                when (page) {
                    DetailPage.Phone -> PhoneScreen(
                        shelf, padding, { detailStack.pop() }, onPlay, onOpenEpisode, onOpenMenu,
                    )
                    DetailPage.History -> {
                        val history = viewModel<HistoryViewModel>(factory = HistoryViewModel.Factory)
                        val state by history.state.collectAsStateWithLifecycle()
                        HistoryScreen(
                            state = remember(state, localProgress) {
                                state.copy(episodes = state.episodes.withLocal(localProgress))
                            },
                            shelf = shelf,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onChooseTab = history::choose,
                            onRefresh = history::refresh,
                            onLoadMore = history::loadMore,
                            onPlay = onPlay,
                            onOpenEpisode = onOpenEpisode,
                            onOpenMenu = onOpenMenu,
                            onToggleQueue = onToggleQueue,
                            onTogglePlayed = onTogglePlayed,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Inbox -> {
                        val inbox = viewModel<InboxViewModel>(factory = InboxViewModel.Factory)
                        val state by inbox.state.collectAsStateWithLifecycle()
                        val targetPlaylist = playlistsState.playlists.firstOrNull { it.id == appSettings.triageTargetPlaylistId }
                        InboxScreen(
                            state = remember(state, localProgress) {
                                state.copy(episodes = state.episodes.withLocal(localProgress))
                            },
                            playlists = playlistsState.playlists,
                            targetPlaylistId = targetPlaylist?.id ?: 0L,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onChooseTab = inbox::choose,
                            onChooseTargetPlaylist = onChooseTriageTarget,
                            onCreateTargetPlaylist = onCreateTriagePlaylist,
                            onChooseWindowDays = onChooseInboxDays,
                            onRefresh = inbox::refresh,
                            onLoadMore = inbox::loadMore,
                            onPlay = onPlay,
                            onOpenEpisode = onOpenEpisode,
                            onKeep = { ep ->
                                val putBack = inbox.removeLocally(ep.id)
                                if (targetPlaylist != null) {
                                    onAddEpisodeToPlaylist(targetPlaylist.id, ep.id, putBack)
                                } else {
                                    onEnqueue(ep)
                                }
                            },
                            onDismissEpisode = { ep ->
                                inbox.setDismissed(ep, true) { ok ->
                                    if (ok) {
                                        onSayUndo(R.string.notice_episode_dismissed) {
                                            inbox.setDismissed(ep, false) { inbox.refresh() }
                                        }
                                    } else {
                                        onSay(R.string.inbox_action_failed)
                                    }
                                }
                            },
                            onRestoreEpisode = { ep ->
                                inbox.setDismissed(ep, false) { ok ->
                                    if (ok) onSay(R.string.notice_episode_restored)
                                    else onSay(R.string.inbox_action_failed)
                                }
                            },
                            onDismissAll = {
                                inbox.dismissAll { count ->
                                    when {
                                        count == null -> onSay(R.string.inbox_action_failed)
                                        count == 0 -> onSay(R.string.notice_inbox_dismissed_all_none)
                                        else -> onNotice(R.plurals.notice_inbox_dismissed_all, count)
                                    }
                                }
                            },
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Bookmarks -> {
                        val bms = viewModel<BookmarksViewModel>(factory = BookmarksViewModel.Factory)
                        val state by bms.state.collectAsStateWithLifecycle()
                        LaunchedEffect(bms) { bms.messages.collect { onSay(it) } }
                        BookmarksScreen(
                            state = state,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onQueryChange = bms::type,
                            onRefresh = bms::refresh,
                            onOpenEpisode = onOpenEpisodeById,
                            onDelete = bms::delete,
                            onExportMarkdown = bms::exportMarkdown,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Folders -> {
                        LaunchedEffect(Unit) { onRefreshFolders() }
                        FoldersScreen(
                            state = foldersState,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onRefresh = onRefreshFolders,
                            onCreate = { name -> onCreateFolder(name, null) },
                            onOpenFolder = openFolder,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    is DetailPage.FolderDetail -> {
                        val detail = viewModel<FolderDetailViewModel>(factory = FolderDetailViewModel.factory(page.id))
                        val state by detail.state.collectAsStateWithLifecycle()
                        LaunchedEffect(detail) { detail.messages.collect { onSay(it) } }
                        FolderDetailScreen(
                            state = remember(state, localProgress) {
                                state.copy(episodes = state.episodes.withLocal(localProgress))
                            },
                            allPodcasts = catalog.data?.podcasts.orEmpty(),
                            shelf = shelf,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onRefresh = { detail.load(refreshing = true) },
                            onLoadMore = detail::loadMore,
                            onOpenPodcast = onOpenPodcast,
                            onPlay = onPlay,
                            onOpenEpisode = onOpenEpisode,
                            onOpenMenu = onOpenMenu,
                            onToggleQueue = onToggleQueue,
                            onTogglePlayed = onTogglePlayed,
                            onAddPodcast = { pid -> detail.addPodcast(pid); onRefreshFolders() },
                            onRemovePodcast = { pid -> detail.removePodcast(pid); onRefreshFolders() },
                            onRename = { name -> detail.rename(name); onRefreshFolders() },
                            onDelete = {
                                detail.delete {
                                    onRefreshFolders()
                                    detailStack.pop()
                                }
                            },
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Explore -> {
                        val explore = viewModel<ExploreViewModel>(factory = ExploreViewModel.Factory)
                        val state by explore.state.collectAsStateWithLifecycle()
                        LaunchedEffect(explore) { explore.messages.collect { onSay(it) } }
                        ExploreScreen(
                            state = state,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onRefresh = explore::refresh,
                            onChooseCountry = explore::chooseCountry,
                            onChooseCategory = explore::chooseCategory,
                            onPreview = { url -> explore.preview(url, onOpenPodcast) },
                            onFollow = explore::follow,
                            onOpenPodcast = onOpenPodcast,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Playlists -> {
                        LaunchedEffect(Unit) { onRefreshPlaylists() }
                        PlaylistsScreen(
                            state = playlistsState,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onRefresh = onRefreshPlaylists,
                            onCreate = onCreatePlaylist,
                            onOpenPlaylist = openPlaylist,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    is DetailPage.PlaylistDetail -> {
                        val detail = viewModel<PlaylistDetailViewModel>(factory = PlaylistDetailViewModel.factory(page.id))
                        val state by detail.state.collectAsStateWithLifecycle()
                        LaunchedEffect(detail) { detail.messages.collect { onSay(it) } }
                        PlaylistDetailScreen(
                            state = remember(state, localProgress) {
                                state.copy(episodes = state.episodes.withLocal(localProgress))
                            },
                            shelf = shelf,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onRefresh = { detail.load(refreshing = true) },
                            onPlayAll = onPlayPlaylist,
                            onPlay = onPlay,
                            onOpenEpisode = onOpenEpisode,
                            onOpenMenu = onOpenMenu,
                            onMove = detail::move,
                            onRemoveEpisode = detail::removeEpisode,
                            onRename = { name -> detail.rename(name); onRefreshPlaylists() },
                            onDelete = {
                                detail.delete {
                                    onRefreshPlaylists()
                                    detailStack.pop()
                                }
                            },
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    DetailPage.Stats -> {
                        val stats = viewModel<StatsViewModel>(factory = StatsViewModel.Factory)
                        val state by stats.state.collectAsStateWithLifecycle()
                        StatsScreen(
                            state = state,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onChoosePeriod = stats::choose,
                            onRefresh = stats::refresh,
                            onOpenPodcast = onOpenPodcast,
                            onOpenSettings = { openTab(Tab.Settings) },
                        )
                    }
                    is DetailPage.Podcast -> {
                        val podcast = viewModel<PodcastViewModel>(factory = PodcastViewModel.factory(page.id))
                        val state by podcast.state.collectAsStateWithLifecycle()
                        val alert by podcast.alert.collectAsStateWithLifecycle()
                        val askNotifications = rememberNotificationRequest()
                        LaunchedEffect(catalog.data?.podcasts) { podcast.refreshHeader() }
                        LaunchedEffect(podcast) { podcast.notices.collect { onNotice(it.text, it.count) } }
                        PodcastScreen(
                            state = remember(state, localProgress) {
                                state.copy(
                                    next = state.next?.withLocal(localProgress[state.next?.id]),
                                    episodes = state.episodes.withLocal(localProgress),
                                )
                            },
                            preview = catalog.data?.podcasts?.firstOrNull { known -> known.id == page.id },
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onChooseFilter = podcast::choose,
                            onChooseGroup = podcast::chooseGroup,
                            onChooseSeason = podcast::chooseSeason,
                            onOpenSearch = podcast::openSearch,
                            onCloseSearch = podcast::closeSearch,
                            onQueryChange = podcast::typeSearch,
                            actions = if (isAdmin) PodcastActions(
                                onMode = podcast::setMode,
                                onMaxNew = podcast::setMaxNew,
                                onCheckEvery = podcast::setCheckEvery,
                                onKeepLast = podcast::setKeepLast,
                                onDeletePlayedOnly = podcast::setDeletePlayedOnly,
                                onCheckNow = { podcast.checkNow() },
                                onDownloadAll = { podcast.downloadAll() },
                                onUnsubscribe = { podcast.unsubscribe() },
                                onSubscribe = { podcast.subscribe() },
                            ) else null,
                            onLoadMore = podcast::loadMore,
                            onRefresh = podcast::refresh,
                            onRetry = podcast::retry,
                            onOpenSettings = { openTab(Tab.Settings) },
                            onPlay = onPlay,
                            onOpenEpisode = onOpenEpisode,
                            shelf = shelf,
                            onOpenMenu = onOpenMenu,
                            onEnqueue = onEnqueue,
                            onToggleQueue = onToggleQueue,
                            onTogglePlayed = onTogglePlayed,
                            onToggleFavorite = podcast::toggleFavorite,
                            onSaveSkip = podcast::setSkipPreferences,
                            folders = if (appSettings.showFolders) foldersState.folders else emptyList(),
                            onToggleFolder = if (appSettings.showFolders) {
                                { folderId, currentlyIn ->
                                    onToggleFolderPodcast(folderId, page.id, currentlyIn)
                                }
                            } else null,
                            onCreateFolder = if (appSettings.showFolders) {
                                { name -> onCreateFolder(name, page.id) }
                            } else null,
                            alert = alert,
                            onAlert = {
                                podcast.setAlert(it)
                                if (it == PodcastAlert.Always) askNotifications()
                            },
                        )
                    }
                    is DetailPage.Episode -> {
                        val episodePage = viewModel<EpisodeViewModel>(factory = EpisodeViewModel.factory(page.id))
                        val state by episodePage.state.collectAsStateWithLifecycle()
                        LaunchedEffect(episodePage) { episodePage.messages.collect { onSay(it) } }
                        EpisodeScreen(
                            state = remember(state, openedEpisode, localProgress) {
                                val episode = state.episode ?: openedEpisode?.takeIf { known -> known.id == page.id }
                                state.copy(episode = episode?.withLocal(localProgress[episode.id]))
                            },
                            shelf = shelf,
                            playing = page.id == playingEpisode,
                            contentPadding = padding,
                            onBack = { detailStack.pop() },
                            onPlay = onPlay,
                            onPause = onPause,
                            onToggleQueue = onToggleQueue,
                            onToggleDownload = onToggleDownload,
                            onOpenPodcast = onOpenPodcast,
                            onRetry = episodePage::load,
                            onOpenSettings = { openTab(Tab.Settings) },
                            onPlayAt = onPlayAt,
                            onShowTranscript = episodePage::showTranscript,
                            onAddBookmark = episodePage::addBookmark,
                            onDeleteBookmark = episodePage::deleteBookmark,
                            showChapterImages = appSettings.chapterImages,
                        )
                    }
                }
            }
        }
    }
}

/** Onglet de la barre du bas, opaque pour qu'on ne voie pas le précédent au milieu du fondu. */
private fun NavGraphBuilder.tab(
    route: String,
    content: @Composable () -> Unit,
) = composable(route) {
    Box(
        Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
    ) { content() }
}

private fun shareEpisode(context: Context, episode: EpisodeUi) {
    val text = buildString {
        append(episode.title)
        if (episode.podcastTitle.isNotBlank()) append(" — ").append(episode.podcastTitle)
        append('\n').append(episode.link)
    }
    shareText(context, text, subject = episode.title)
}
