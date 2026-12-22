package io.github.antemeri.nozcast.ui

import android.app.Application
import android.content.ComponentName
import androidx.annotation.OptIn
import androidx.core.content.ContextCompat
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import kotlin.coroutines.resume
import kotlin.math.roundToInt
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.data.api.Waveform
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.player.PendingSeek
import io.github.antemeri.nozcast.player.PlaybackService
import io.github.antemeri.nozcast.player.toEpisodeUi
import io.github.antemeri.nozcast.player.toMediaItem
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.Sound
import io.github.antemeri.nozcast.settings.soundOf
import io.github.antemeri.nozcast.settings.withSound
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PlayerStatus
import io.github.antemeri.nozcast.ui.model.PlayerUiState
import io.github.antemeri.nozcast.ui.model.withLocal

/** Télécommande du service de lecture. L'écran peut disparaître : le service, lui, continue. */
@OptIn(UnstableApi::class)
class PlayerViewModel(private val context: Application, private val container: AppContainer) : ViewModel() {

    /** Positions gardées sur le téléphone, par épisode : plus fraîches que les listes du serveur. */
    val localProgress: StateFlow<Map<Long, LocalProgress>> = container.connections
        .perServer(container.progress::watch)
        .map { rows -> rows.associateBy { it.episodeId } }
        .stateIn(viewModelScope, SharingStarted.Eagerly, emptyMap())

    /** Vitesses retenues, par podcast. */
    private val speeds: StateFlow<Map<Long, Float>> = container.connections
        .perServer(container.speeds::watch)
        .map { rows -> rows.associate { it.podcastId to it.speed } }
        .stateIn(viewModelScope, SharingStarted.Eagerly, emptyMap())

    /** Ce que le service a chargé, ou null s'il n'a rien. */
    private val loaded = MutableStateFlow<PlayerUiState?>(null)

    /** Épisode proposé, en pause, tant que rien n'est chargé. */
    private val suggestion = MutableStateFlow<EpisodeUi?>(null)

    /** Détails de l'épisode absents de la fiche du lecteur (copie serveur + lien web pour le partage). */
    private data class EpisodeMeta(val downloaded: Boolean, val link: String)
    private val episodeMeta = MutableStateFlow<Map<Long, EpisodeMeta>>(emptyMap())

    /** Chapitres chargés pour chaque épisode écouté. */
    private val chaptersByEpisode = MutableStateFlow<Map<Long, List<Chapter>>>(emptyMap())

    /** Dernière forme du son trouvée, avec son épisode : elle ne doit pas s'afficher sur le suivant. */
    private val lastWaveform = MutableStateFlow<Pair<Long, Waveform>?>(null)

    /** Ouvertures du lecteur. La place d'avance permet de les noter sans attendre. */
    private val openings = MutableSharedFlow<Unit>(extraBufferCapacity = 1)

    private val shown = combine(
        loaded, suggestion, localProgress, speeds, container.appSettings.state,
    ) { loaded, suggestion, local, speeds, settings ->
        val defaults = settings ?: AppSettings() // réglages pas encore lus
        (loaded ?: suggestion?.let {
            PlayerUiState(
                it.withLocal(local[it.id]), playing = false,
                speed = speeds[it.podcastId] ?: defaults.defaultSpeed,
            )
        })?.copy(skipBackSeconds = defaults.skipBackSeconds, skipForwardSeconds = defaults.skipForwardSeconds)
    }

    val state: StateFlow<PlayerUiState?> = combine(
        shown, episodeMeta, container.appSettings.state, container.connections.state,
    ) { shown, meta, settings, connection ->
        shown?.let {
            val known = meta[it.episode.id]
            val server = (connection as? ConnectionState.Ready)?.connection?.key
            it.copy(
                episode = it.episode.copy(
                    downloaded = known?.downloaded ?: it.episode.downloaded,
                    link = known?.link?.takeIf { url -> url.isNotBlank() } ?: it.episode.link,
                ),
                sound = (settings ?: AppSettings()).soundOf(server, it.episode.podcastId),
            )
        }
    }.stateIn(viewModelScope, SharingStarted.Eagerly, null)

    /** Position lue quatre fois par seconde, seulement quand un écran la regarde. */
    val positionMs: StateFlow<Long> = flow {
        while (true) {
            emit(currentPosition())
            delay(250)
        }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(), 0)

    /** Niveau de la voix, de 0 à 1. Mesuré seulement tant qu'un écran le demande. */
    fun voiceLevel(): Float = container.voiceLevel.read()

    /** Chapitres de l'épisode en cours (vide s'il n'en a pas ou qu'ils ne sont pas encore chargés). */
    val chapters: StateFlow<List<Chapter>> = combine(
        state.map { it?.episode?.id }.distinctUntilChanged(),
        chaptersByEpisode,
    ) { id, map ->
        if (id == null) emptyList() else map[id].orEmpty()
    }.stateIn(viewModelScope, SharingStarted.Eagerly, emptyList())

    /** Forme du son de l'épisode en cours, vide si elle est inconnue ou si la barre droite est préférée. */
    val soundLevels: StateFlow<List<Int>> = combine(
        state.map { it?.episode?.id }.distinctUntilChanged(),
        lastWaveform,
    ) { id, last ->
        last?.takeIf { it.first == id }?.second?.levels.orEmpty()
    }.stateIn(viewModelScope, SharingStarted.Eagerly, emptyList())

    private var controller: MediaController? = null
    private var playerListener: PlayerListener? = null
    private val pendingSeek = PendingSeek()
    private val connecting = Mutex()

    init {
        viewModelScope.launch { connect() }
        viewModelScope.launch {
            state.map { it?.episode?.id }.distinctUntilChanged().filterNotNull().collectLatest { id ->
                val (_, episode) = loading(onError = {}) { container.podcasts.episode(id) }
                    ?: loading(onError = {}) { container.podcasts.savedEpisode(id) }
                    ?: return@collectLatest
                episodeMeta.update {
                    it + (id to EpisodeMeta(episode.state == ApiValues.DOWNLOADED, episode.link))
                }
                if (episode.hasChapters && id !in chaptersByEpisode.value) {
                    val found = loading(onError = {}) { container.podcasts.chapters(id) }
                    if (found != null) {
                        chaptersByEpisode.update { it + (id to found.chapters) }
                    }
                }
            }
        }
        viewModelScope.launch {
            // Une première fois sans attendre la réponse du serveur, pour la forme déjà gardée ; puis quand il a dit
            // s'il a l'épisode.
            combine(
                state.map { it?.episode?.id }.distinctUntilChanged(),
                episodeMeta,
                container.appSettings.state.map { it?.soundBar == true },
            ) { id, meta, wanted ->
                id?.takeIf { wanted }?.let { it to (meta[it]?.downloaded == true) }
            }.distinctUntilChanged().collectLatest { episode ->
                val (id, downloaded) = episode ?: return@collectLatest lastWaveform.update { null }
                container.waveforms.watch(id, downloaded, openings).collect { found ->
                    lastWaveform.value = found?.let { id to it }
                }
            }
        }
        viewModelScope.launch {
            container.connections.state.collectLatest { state ->
                suggestion.value = null
                if (state is ConnectionState.Ready) suggestion.value = container.finder.last()
            }
        }
    }

    /** À appeler quand le lecteur s'ouvre ou que l'appli revient : ce qu'une panne a empêché se retente. */
    fun onOpened() {
        openings.tryEmit(Unit)
    }

    /** Dernier épisode écouté d'après le serveur. Une écoute faite hors ligne reste prioritaire. */
    fun suggest(episode: EpisodeUi?) {
        val current = suggestion.value
        if (current != null && localProgress.value[current.id]?.pending == true) return
        suggestion.value = episode
    }

    fun play(episode: EpisodeUi) = command { player ->
        pendingSeek.cancel()
        if (player.currentMediaItem?.mediaId != episode.id.toString()) load(player, episode)
        Util.handlePlayButtonAction(player)
    }

    /**
     * Relance ce qui est chargé, sinon le dernier épisode écouté, et ne met jamais en pause. [onDone] dit si quelque
     * chose joue.
     */
    fun resume(onDone: (Boolean) -> Unit) {
        viewModelScope.launch {
            val player = connect()
            val finished = player?.currentMediaItem == null || player.playbackState == Player.STATE_ENDED
            val episode = if (finished) container.finder.toResume() else null
            if (player == null || (finished && episode == null)) return@launch onDone(false)
            pendingSeek.cancel()
            if (episode != null) load(player, episode)
            Util.handlePlayButtonAction(player)
            onDone(true)
        }
    }

    /** Écoute ce que désigne une phrase dite à voix haute. Rien trouvé : ce qui joue continue. */
    fun listen(words: String, onDone: (Boolean) -> Unit) {
        viewModelScope.launch {
            val episode = container.finder.named(words)
            if (episode != null) play(episode)
            onDone(episode != null)
        }
    }

    /** Lit l'épisode à partir de [seconds] : un chapitre, un passage de la transcription. */
    fun playAt(episode: EpisodeUi, seconds: Int) = command { player ->
        val loading = player.currentMediaItem?.mediaId != episode.id.toString()
        if (loading) load(player, episode)
        pendingSeek.seek(player, seconds * 1000L, loading)
        Util.handlePlayButtonAction(player)
    }

    fun togglePlaying() = command { player ->
        if (player.currentMediaItem == null) load(player, suggestion.value ?: return@command)
        Util.handlePlayPauseButtonAction(player)
    }

    fun skip(seconds: Int) = seekTo(currentPosition() + seconds * 1000L)

    fun seekTo(positionMs: Long) {
        val duration = (state.value ?: return).episode.durationSeconds * 1000L
        command { player ->
            val loading = player.currentMediaItem == null
            if (loading) {
                load(player, suggestion.value ?: return@command)
                player.prepare()
            }
            pendingSeek.seek(player, seekTarget(positionMs, if (duration > 0) duration else player.duration), loading)
        }
    }

    fun setSpeed(speed: Float) = command { player ->
        val clamped = ((speed.coerceIn(0.5f, 3.0f) * 10f).roundToInt() / 10f)
        if (player.currentMediaItem == null) load(player, suggestion.value ?: return@command)
        player.setPlaybackSpeed(clamped)
    }

    fun nextSpeed() = command { player ->
        val current = state.value?.speed ?: return@command
        val speed = SPEEDS.firstOrNull { it > current + 0.01f } ?: SPEEDS.first()
        if (player.currentMediaItem == null) load(player, suggestion.value ?: return@command)
        player.setPlaybackSpeed(speed)
    }

    /** Change le son de ce podcast et de lui seul. Le service l'applique aussitôt. */
    fun changeSound(change: (Sound) -> Sound) {
        val podcastId = state.value?.episode?.podcastId ?: return
        viewModelScope.launch {
            val server = container.connections.current()?.key ?: return@launch
            container.appSettings.update { it.withSound(server, podcastId, change(it.soundOf(server, podcastId))) }
        }
    }

    /** Enregistre un signet horodaté sur l'épisode en cours. */
    fun addBookmark(episodeId: Long, positionSeconds: Double, note: String, onResult: (Boolean) -> Unit) {
        viewModelScope.launch {
            val saved = loading(onError = {}) { container.podcasts.addBookmark(episodeId, positionSeconds, note) }
            onResult(saved != null)
        }
    }

    override fun onCleared() {
        pendingSeek.cancel()
        playerListener?.stop()
        playerListener = null
        controller?.release()
        controller = null
    }

    /** Le service retrouve lui-même la position exacte ; celle de la liste ne sert que de secours. */
    private fun load(player: Player, episode: EpisodeUi) =
        player.setMediaItem(episode.toMediaItem(), currentOrListPosition(episode))

    private fun currentOrListPosition(episode: EpisodeUi) =
        episode.withLocal(localProgress.value[episode.id]).positionSeconds * 1000L

    private fun currentPosition(): Long {
        pendingSeek.targetMs?.let { return it }
        val player = controller
        if (player?.currentMediaItem != null) return player.currentPosition
        // Déjà la plus récente entre celle du téléphone et celle du serveur.
        return (state.value?.episode?.positionSeconds ?: 0) * 1000L
    }

    private fun command(block: (Player) -> Unit) {
        viewModelScope.launch { connect()?.let(block) }
    }

    /** Relie l'écran au service, et le démarre si besoin. Se reconnecte si le service s'est arrêté. */
    private suspend fun connect(): MediaController? = connecting.withLock {
        controller?.takeIf { it.isConnected }?.let { return it }
        val token = SessionToken(context, ComponentName(context, PlaybackService::class.java))
        val future = MediaController.Builder(context, token)
            .setListener(object : MediaController.Listener {
                override fun onDisconnected(controller: MediaController) {
                    pendingSeek.cancel()
                    playerListener?.stop()
                    playerListener = null
                    this@PlayerViewModel.controller = null
                    loaded.value = null
                }
            })
            .buildAsync()
        val connected = suspendCancellableCoroutine<MediaController?> { waiting ->
            future.addListener(
                { waiting.resume(runCatching { future.get() }.getOrNull()) },
                ContextCompat.getMainExecutor(context),
            )
            waiting.invokeOnCancellation { MediaController.releaseFuture(future) }
        } ?: return null // le service n'a pas pu démarrer ; le prochain appui réessaiera
        playerListener?.stop()
        val listener = PlayerListener(connected)
        playerListener = listener
        connected.addListener(listener)
        controller = connected
        loaded.value = read(connected, PlayerStatus.Ok)
        connected
    }

    /** Traduit les changements du lecteur en état affichable. */
    private inner class PlayerListener(private val player: Player) : Player.Listener {
        private val buffering = MutableStateFlow(false)
        private var status = PlayerStatus.Ok
        private val bufferingJob: Job = viewModelScope.launch {
            // collectLatest annule l'attente dès que la lecture repart.
            buffering.collectLatest { waiting ->
                if (!waiting) return@collectLatest
                delay(1_500)
                show(PlayerStatus.Loading)
                delay(5_000)
                show(PlayerStatus.Reconnecting)
            }
        }

        fun stop() {
            bufferingJob.cancel()
            player.removeListener(this)
        }

        // Media3 regroupe ici plusieurs changements simultanés : une seule mise à jour de l'écran.
        override fun onEvents(player: Player, events: Player.Events) {
            buffering.value = player.playbackState == Player.STATE_BUFFERING && player.playWhenReady
            show(
                when {
                    player.playerError != null -> PlayerStatus.Failed
                    buffering.value -> status
                    else -> PlayerStatus.Ok
                }
            )
        }

        private fun show(status: PlayerStatus) {
            this.status = status
            loaded.value = read(player, status)
        }
    }

    private fun read(player: Player, status: PlayerStatus): PlayerUiState? {
        val item: MediaItem = player.currentMediaItem ?: return null
        val episode = item.toEpisodeUi() ?: return null
        val duration = player.duration.takeIf { it > 0 }?.let { (it / 1000).toInt() } ?: episode.durationSeconds
        return PlayerUiState(
            episode = episode.copy(durationSeconds = duration),
            playing = !Util.shouldShowPlayButton(player),
            moving = player.isPlaying,
            speed = player.playbackParameters.speed,
            status = status,
        )
    }

    companion object {
        private val SPEEDS = listOf(0.8f, 1f, 1.2f, 1.5f, 1.8f, 2f, 2.5f, 3f)

        val Factory = viewModelFactory {
            initializer { container().run { PlayerViewModel(application, this) } }
        }
    }
}

/** Reste dans l'épisode. Sans durée connue (0 ou moins), seul le début fait limite. */
internal fun seekTarget(positionMs: Long, durationMs: Long): Long =
    if (durationMs > 0) positionMs.coerceIn(0, durationMs) else positionMs.coerceAtLeast(0)
