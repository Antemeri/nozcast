package io.github.antemeri.nozcast.player

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import android.view.KeyEvent
import androidx.annotation.OptIn
import androidx.core.content.IntentCompat
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.audio.SonicAudioProcessor
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSourceBitmapLoader
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.audio.DefaultAudioSink
import androidx.media3.exoplayer.audio.TeeAudioProcessor
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.extractor.DefaultExtractorsFactory
import androidx.media3.session.CacheBitmapLoader
import androidx.media3.session.CommandButton
import androidx.media3.session.DefaultMediaNotificationProvider
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSession.MediaItemsWithStartPosition
import androidx.media3.session.SessionError
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterIsInstance
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.SyncWorker
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.db.PodcastSpeed
import io.github.antemeri.nozcast.data.db.QueueItem
import io.github.antemeri.nozcast.data.repository.AudioFiles
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.soundOf
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.widget.NozcastWidgetProvider

/**
 * Le lecteur audio. Un « service » vit en dehors des écrans : le son continue écran éteint ou
 * appli fermée. Pendant la lecture il est « au premier plan », c'est-à-dire lié à une notification
 * visible, et Android s'interdit alors de l'arrêter.
 *
 * Les boutons de l'appli, de la notification, de l'écran de verrouillage et du casque passent tous
 * par la MediaSession : ils commandent donc le même lecteur.
 */
// Media3 marque « instable » une partie de son API : elle fonctionne, mais peut changer de nom.
@OptIn(UnstableApi::class)
class PlaybackService : MediaLibraryService() {
    private val scope = MainScope()
    private lateinit var container: AppContainer
    private lateinit var library: MediaLibraryTree
    private lateinit var player: ExoPlayer
    private var recorder: ProgressRecorder? = null
    private var session: MediaLibrarySession? = null
    private val voice = VoiceBoost()

    /** File d'attente, tenue à jour par la base du téléphone. */
    private var queue = emptyList<QueueItem>()
    private var lining: Job? = null

    override fun onCreate() {
        super.onCreate()
        container = (application as NozcastApplication).container
        library = MediaLibraryTree(applicationContext, container)
        val http = OkHttpDataSource.Factory(container.httpClient)
        val settings = container.appSettings.state.value ?: AppSettings() // pas encore lus : valeurs par défaut
        player = buildPlayer(http, settings)
        // La portée de l'appli, et non du service : la dernière position est écrite même à l'arrêt.
        val appContext = applicationContext
        val progressRecorder = ProgressRecorder(
            player, container.mainScope, container.progress,
            onUnsent = { SyncWorker.schedule(appContext) },
            // Le serveur fait de même : un épisode écouté quitte la file.
            onFinished = { server, id -> container.queue.remove(server, id) },
            // Seulement la copie du téléphone : jamais rien sur le serveur. Pas avant que le lecteur ait quitté
            // l'épisode, sinon ses dernières minutes manqueraient hors ligne. S'il est réécouté, LocalAudio ne
            // trouve plus le fichier et lit le serveur.
            onLeft = { server, id ->
                if (container.appSettings.current().removeAfterListening) container.downloads.remove(server, id)
            },
            autoCompletePercent = { container.account.autoCompletePercent.value },
            rewindOnResume = ::rewindOnResume,
        )
        recorder = progressRecorder
        player.addListener(progressRecorder)
        scope.launch { progressRecorder.follow() }
        player.addListener(EpisodeListener())
        container.sleepTimer.attach(player)

        session = MediaLibrarySession.Builder(this, player, SessionCallback())
            .setSessionActivity(openPlayerIntent())
            .setBitmapLoader(
                // Les pochettes ont une adresse « content:// », voir CoverProvider.
                CacheBitmapLoader(
                    DataSourceBitmapLoader.Builder(this).setDataSourceFactory(DefaultDataSource.Factory(this, http)).build()
                )
            )
            .setMediaButtonPreferences(skipButtons(settings))
            .build()
        setMediaNotificationProvider(
            DefaultMediaNotificationProvider.Builder(this)
                .setChannelName(R.string.playback_channel)
                .build()
                .apply { setSmallIcon(R.drawable.ic_tile) }
        )

        scope.launch { followSettings() }
        scope.launch { container.progress.tryPush() }
        scope.launch { stopWhenServerChanges() }
        scope.launch { container.queue.trySync() }
        scope.launch {
            container.connections.perServer { server ->
                combine(
                    container.queue.watch(server), container.progress.watch(server), container.speeds.watch(server),
                    container.appSettings.state.map { it?.defaultSpeed },
                    ::Watched,
                )
            }.collect { (items, positions, speeds, defaultSpeed) ->
                if (items != queue) {
                    queue = items
                    lineUpNext()
                }
                refreshNext(positions, speeds, defaultSpeed)
            }
        }
    }

    /** Ce que la base et les réglages disent de la file, des positions et des vitesses. */
    private data class Watched(
        val items: List<QueueItem>,
        val positions: List<LocalProgress>,
        val speeds: List<PodcastSpeed>,
        val defaultSpeed: Float?,
    )

    /**
     * Suit les réglages sans jamais couper la lecture en cours : le son, les sauts de l'ExoPlayer et les boutons
     * de la notification changent à chaud, et l'enchaînement est simplement recalculé.
     */
    private suspend fun followSettings() {
        val settings = container.appSettings.state.filterNotNull()
        scope.launch {
            settings.map { it.skipBackSeconds to it.skipForwardSeconds }.distinctUntilChanged().collect { (back, fwd) ->
                // Modifiables à chaud sur l'instance ExoPlayer (Media3 1.11) : pas besoin de la reconstruire.
                player.setSeekBackIncrementMs(back * 1000L)
                player.setSeekForwardIncrementMs(fwd * 1000L)
                session?.setMediaButtonPreferences(skipButtons(back, fwd))
            }
        }
        scope.launch { settings.collect(::applySound) }
        // Coupé : plus rien après l'épisode en cours. Rallumé : la suite est replacée.
        settings.map { it.autoAdvance }.distinctUntilChanged().collect { lineUpNext() }
    }

    private fun buildPlayer(http: OkHttpDataSource.Factory, settings: AppSettings): ExoPlayer {
        val extractors = DefaultExtractorsFactory().setConstantBitrateSeekingEnabled(true)
        // Lit les fichiers du téléphone et, à défaut, le serveur.
        val source = ResolvingDataSource.Factory(
            DefaultDataSource.Factory(this, http), LocalAudio(container.audioFiles),
        )
        // Le lecteur habituel, avec le renfort des voix devant la coupe des silences et la vitesse.
        // Entre les deux, le son passe tel quel devant VoiceLevel, qui en mesure le niveau.
        val renderers = object : DefaultRenderersFactory(this) {
            override fun buildAudioSink(context: Context, enableFloatOutput: Boolean, enableAudioOutputPlaybackParams: Boolean) =
                DefaultAudioSink.Builder(context)
                    .setEnableFloatOutput(enableFloatOutput)
                    .setEnableAudioOutputPlaybackParameters(enableAudioOutputPlaybackParams)
                    .setAudioProcessorChain(
                        DefaultAudioSink.DefaultAudioProcessorChain(
                            arrayOf(voice, TeeAudioProcessor(container.voiceLevel)), silenceCut(), SonicAudioProcessor(),
                        )
                    )
                    .build()
        }
        return ExoPlayer.Builder(this, renderers)
            .setMediaSourceFactory(
                DefaultMediaSourceFactory(source, extractors)
                    .setLoadErrorHandlingPolicy(PatientRetryPolicy())
            )
            // Plusieurs minutes d'avance : un tunnel ou un ascenseur ne s'entend pas.
            .setLoadControl(
                DefaultLoadControl.Builder()
                    .setBufferDurationsMs(5 * 60_000, 10 * 60_000, 1_500, 4_000)
                    .setTargetBufferBytes(24 * 1024 * 1024)
                    .setBackBuffer(60_000, true) // reculer de 10 s ne recharge rien
                    .build()
            )
            // « true » : pause pendant un appel ou un message vocal, puis reprise toute seule.
            .setAudioAttributes(
                AudioAttributes.Builder()
                    .setUsage(C.USAGE_MEDIA)
                    .setContentType(C.AUDIO_CONTENT_TYPE_SPEECH)
                    .build(),
                true,
            )
            .setHandleAudioBecomingNoisy(true) // pause si le casque est débranché
            .setWakeMode(C.WAKE_MODE_NETWORK) // processeur et Wi-Fi restent éveillés écran éteint
            .setSeekBackIncrementMs(settings.skipBackSeconds * 1000L)
            .setSeekForwardIncrementMs(settings.skipForwardSeconds * 1000L)
            .build()
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session

    override fun onDestroy() {
        publish(playing = false)
        container.nowPlaying.value = null
        recorder?.let {
            it.stop()
            player.removeListener(it)
        }
        recorder = null
        scope.cancel()
        container.sleepTimer.detach()
        session?.release()
        session = null
        player.release()
        super.onDestroy()
    }

    /** Tient à jour ce qui se montre hors de l'appli : le widget et la tuile. */
    private fun publish(playing: Boolean = player.isPlaying) {
        val now = player.currentMediaItem?.mediaMetadata
            ?.let { NowPlaying(it.title?.toString(), it.artist?.toString(), playing) }
        NozcastWidgetProvider.update(applicationContext, now)
        // Un épisode terminé n'est plus à reprendre.
        container.nowPlaying.value = now.takeIf { player.playbackState != Player.STATE_ENDED }
    }

    private suspend fun lastEpisode() = container.lastEpisodes.find(container.server.current().key)

    /** Les numéros d'épisode n'ont plus de sens sur un autre serveur ou un autre compte. */
    private suspend fun stopWhenServerChanges() = followPlayerAccount(
        states = container.connections.state,
        player = player,
        recorder = recorder,
        onRetagged = container::sweepServerKey,
    )

    /** Complète un épisode demandé par son seul numéro. */
    private suspend fun prepare(
        items: List<MediaItem>,
        fallbackMs: Long,
        askServer: Boolean = true,
    ): MediaItemsWithStartPosition {
        val raw = items.first()
        val item = if (raw.mediaMetadata.title.isNullOrBlank()) library.itemFor(raw.mediaId) ?: raw else raw
        val ready = ready(item, container.server.current(), fallbackMs, askServer)
        return MediaItemsWithStartPosition(listOf(ready), 0, ready.startMs)
    }

    /**
     * Prépare un épisode pour le lecteur : où il commence, l'adresse de l'audio et la vitesse du podcast.
     * L'adresse ne vient jamais de l'extérieur, seulement des réglages.
     */
    private suspend fun ready(
        item: MediaItem,
        server: ServerConnection,
        fallbackMs: Long = 0,
        askServer: Boolean = true,
    ): MediaItem {
        val id = item.mediaId.toLong()
        val saved = if (askServer) container.progress.startPosition(server.key, id, fallbackMs) else fallbackMs
        // Lue ensuite : startPosition vient d'y ranger l'écoute du serveur, si elle est plus récente.
        val away = awayMs(container.progress.find(server.key, id))
        val (skipIntro, skipOutro) = skipPrefsFor(item)
        val start = rewound(applyIntroSkip(saved, item.durationMs, skipIntro * 1000L), away, skipIntro * 1000L)
        return item.buildUpon()
            .setUri(server.url.resolve(AudioFiles.path(id)).toString())
            .build()
            .withExtras {
                putString(KEY_SERVER, server.key)
                putFloat(KEY_SPEED, container.speeds.find(server.key, item.podcastId) ?: container.appSettings.current().defaultSpeed)
                putLong(KEY_START, start)
                putInt(KEY_SKIP_INTRO, skipIntro)
                putInt(KEY_SKIP_OUTRO, skipOutro)
            }
    }

    private fun rewindOnResume() = container.appSettings.state.value?.rewindOnResume != false

    /** Temps écoulé depuis la dernière écoute d'un épisode, ou 0 s'il ne faut pas reculer à la reprise. */
    private fun awayMs(last: LocalProgress?): Long = if (last == null || !rewindOnResume()) 0 else last.awayMs()

    private suspend fun skipPrefsFor(item: MediaItem): Pair<Int, Int> {
        val intro = (item.skipIntroMs / 1000L).toInt()
        val outro = (item.skipOutroMs / 1000L).toInt()
        if (intro > 0 || outro > 0) return intro to outro
        val saved = runCatching { container.podcasts.savedCatalog() }.getOrNull()
            ?.podcasts?.firstOrNull { it.id == item.podcastId }
        return (saved?.skipIntroSeconds ?: 0) to (saved?.skipOutroSeconds ?: 0)
    }

    /**
     * Place le premier épisode de la file juste après celui en cours. Le lecteur le charge d'avance
     * et enchaîne sans s'arrêter : Android n'a aucune raison d'endormir le téléphone entre les deux.
     */
    private fun lineUpNext() {
        lining?.cancel()
        val current = player.currentMediaItem ?: return
        val server = current.server ?: return
        if (player.playbackState == Player.STATE_ENDED) return
        val after = player.currentMediaItemIndex + 1
        // « Enchaîner » coupé : la lecture s'arrête à la fin de l'épisode.
        val advance = container.appSettings.state.value?.autoAdvance != false
        val next = if (!advance) null else queue.firstOrNull {
            it.playable && it.server == server && it.episode.episodeId.toString() != current.mediaId
        }
        val known = if (after < player.mediaItemCount) player.getMediaItemAt(after) else null
        if (known?.mediaId == next?.episode?.episodeId?.toString()) return
        if (known != null) player.removeMediaItems(after, player.mediaItemCount)
        if (next == null) return
        lining = scope.launch {
            val connection = container.server.current()
            if (connection.key != server) return@launch
            val item = ready(next.episode.toMediaItem(), connection)
            // Le lecteur a pu changer d'épisode pendant cette préparation.
            if (player.currentMediaItem?.mediaId == current.mediaId && !player.hasNextMediaItem()) {
                player.addMediaItem(item)
            }
        }
    }

    /**
     * L'épisode suivant est préparé longtemps à l'avance. Sa position et sa vitesse peuvent changer
     * entre-temps : sans cette mise à jour, il reprendrait au mauvais endroit.
     */
    private fun refreshNext(positions: List<LocalProgress>, speeds: List<PodcastSpeed>, defaultSpeed: Float?) {
        val after = player.currentMediaItemIndex + 1
        if (after >= player.mediaItemCount) return
        val next = player.getMediaItemAt(after)
        val local = positions.firstOrNull { it.server == next.server && it.episodeId.toString() == next.mediaId }
        val start = nextStart(local, next.startMs, next.durationMs, next.skipIntroMs, awayMs(local))
        val speed = speeds.firstOrNull { it.server == next.server && it.podcastId == next.podcastId }?.speed
            ?: defaultSpeed ?: next.speed
        if (start == next.startMs && speed == next.speed) return
        // Même adresse audio : Media3 change la fiche sans recharger le fichier.
        player.replaceMediaItem(after, next.withExtras {
            putLong(KEY_START, start)
            putFloat(KEY_SPEED, speed)
        })
    }

    /**
     * « Joue L'Heure du Phare » : l'épisode que désignent ces mots. Rien trouvé : la demande échoue, le lecteur reste
     * comme il était et l'écran de la voiture dit pourquoi.
     */
    private suspend fun spoken(words: String, session: MediaSession, controller: MediaSession.ControllerInfo): EpisodeUi {
        container.finder.named(words)?.let { return it }
        unheardAt = SystemClock.elapsedRealtime()
        val reason = if (words.isBlank()) getString(R.string.resume_nothing) else getString(R.string.voice_nothing, words)
        session.sendError(controller, SessionError(SessionError.ERROR_BAD_VALUE, reason))
        error("Rien à lancer pour cette commande vocale")
    }

    /**
     * Quand une commande vocale n'a rien trouvé. Certaines applis demandent la lecture juste après : elle relancerait
     * le dernier épisode, que personne n'a demandé.
     */
    private var unheardAt = -UNHEARD_MS

    private inner class SessionCallback : MediaLibrarySession.Callback {
        override fun onGetLibraryRoot(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<MediaItem>> =
            Futures.immediateFuture(LibraryResult.ofItem(library.rootItem(), params))

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> = scope.future {
            val all = library.childrenOf(parentId)
            val slice = MediaLibraryTree.paginate(all, page, pageSize)
            LibraryResult.ofItemList(ImmutableList.copyOf(slice), params)
        }

        override fun onGetItem(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            mediaId: String,
        ): ListenableFuture<LibraryResult<MediaItem>> = scope.future {
            val item = library.itemFor(mediaId)
            if (item != null) LibraryResult.ofItem(item, null)
            else LibraryResult.ofError(SessionError.ERROR_BAD_VALUE)
        }

        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: List<MediaItem>,
        ): ListenableFuture<List<MediaItem>> = scope.future {
            val server = container.server.current()
            mediaItems.map { raw ->
                val resolved = when {
                    raw.spokenWords != null -> spoken(raw.spokenWords.orEmpty(), mediaSession, controller).toMediaItem()
                    raw.mediaMetadata.title.isNullOrBlank() -> library.itemFor(raw.mediaId) ?: raw
                    else -> raw
                }
                if (resolved.mediaId.toLongOrNull() == null) resolved else ready(resolved, server)
            }
        }

        override fun onSetMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: List<MediaItem>,
            startIndex: Int,
            startPositionMs: Long,
        ) = scope.future {
            val words = mediaItems.first().spokenWords
            if (words == null) {
                prepare(mediaItems, fallbackMs = if (startPositionMs == C.TIME_UNSET) 0 else startPositionMs)
            } else {
                val episode = spoken(words, mediaSession, controller)
                prepare(listOf(episode.toMediaItem()), fallbackMs = episode.positionSeconds * 1000L)
            }
        }

        /** Recherche d'Android Auto. La réponse part quand elle est prête, puis il en demande les pages. */
        override fun onSearch(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            query: String,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<Void>> = scope.future {
            session.notifySearchResultChanged(browser, query, library.search(query).size, params)
            LibraryResult.ofVoid(params)
        }

        override fun onGetSearchResult(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            query: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> = scope.future {
            LibraryResult.ofItemList(MediaLibraryTree.paginate(library.found(query), page, pageSize), params)
        }

        /** Bouton lecture du casque ou d'Android alors que rien n'est chargé : reprend le dernier épisode. */
        override fun onPlaybackResumption(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            isForPlayback: Boolean,
        ) = scope.future {
            check(SystemClock.elapsedRealtime() - unheardAt > UNHEARD_MS) { "La commande vocale demandait autre chose" }
            val last = checkNotNull(lastEpisode()) { "Aucun épisode à reprendre" }
            val local = container.progress.find(last.server, last.episodeId)
            prepare(listOf(last.toMediaItem()), local?.positionMs ?: 0, askServer = isForPlayback)
        }

        /** « Suivant » et « précédent » du casque sautent dans l'épisode : plus utile en courant. */
        override fun onMediaButtonEvent(
            session: MediaSession,
            controllerInfo: MediaSession.ControllerInfo,
            intent: Intent,
        ): Boolean {
            val key = IntentCompat.getParcelableExtra(intent, Intent.EXTRA_KEY_EVENT, KeyEvent::class.java)
            // Les durées de saut suivent les réglages : l'ExoPlayer les a déjà à jour.
            val skip: () -> Unit = when (key?.keyCode) {
                KeyEvent.KEYCODE_MEDIA_NEXT -> player::seekForward
                KeyEvent.KEYCODE_MEDIA_PREVIOUS -> player::seekBack
                else -> return super.onMediaButtonEvent(session, controllerInfo, intent)
            }
            if (key.action == KeyEvent.ACTION_DOWN) skip()
            return true
        }
    }

    /**
     * Retient l'épisode, pour le retrouver après un redémarrage, et la vitesse de chaque podcast.
     * Prépare aussi la suite à chaque changement d'épisode.
     */
    private inner class EpisodeListener : Player.Listener {
        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            val last = mediaItem?.toLastEpisode() ?: return
            applySpeed(mediaItem.speed)
            container.appSettings.state.value?.let(::applySound)
            container.mainScope.launch { container.lastEpisodes.put(last) }
            if (reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO) {
                if (mediaItem.startMs > 0) player.seekTo(mediaItem.startMs)
                // L'épisode terminé ne sert plus : le suivant redevient le premier.
                player.removeMediaItems(0, player.currentMediaItemIndex)
            }
            lineUpNext()
            publish()
        }

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            publish(playing = isPlaying)
        }

        /** Réécoute d'un épisode terminé : la suite est à replacer. */
        override fun onPlaybackStateChanged(playbackState: Int) {
            if (playbackState == Player.STATE_READY) lineUpNext()
            publish()
        }

        override fun onPlaybackParametersChanged(playbackParameters: PlaybackParameters) {
            // Un changement fait par le service lui-même n'est pas un choix de l'utilisateur : il ne doit
            // pas figer la vitesse par défaut dans la table des podcasts.
            if (appliedSpeed == playbackParameters.speed) {
                appliedSpeed = null
                return
            }
            val item = player.currentMediaItem ?: return
            val speed = PodcastSpeed(item.server ?: return, item.podcastId, playbackParameters.speed)
            container.mainScope.launch { container.speeds.put(speed) }
        }
    }

    /** Vitesse que le service vient d'appliquer, en attente de son écho dans [EpisodeListener]. */
    private var appliedSpeed: Float? = null

    private fun applySpeed(speed: Float) {
        if (player.playbackParameters.speed == speed) return // aucun écho à attendre
        appliedSpeed = speed
        player.setPlaybackSpeed(speed)
    }

    /** Son choisi pour le podcast en cours. */
    private fun applySound(settings: AppSettings) {
        val item = player.currentMediaItem ?: return
        val sound = settings.soundOf(item.server, item.podcastId)
        player.skipSilenceEnabled = sound.trimSilence
        voice.enabled = sound.boostVoice
    }

    /** Un appui sur la notification ouvre l'appli sur le lecteur. */
    private fun openPlayerIntent() = PendingIntent.getActivity(
        this, 0,
        Intent(this, MainActivity::class.java)
            .setAction(MainActivity.ACTION_OPEN_PLAYER)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
    )

    private fun skipButtons(settings: AppSettings) = skipButtons(settings.skipBackSeconds, settings.skipForwardSeconds)

    private fun skipButtons(back: Int, forward: Int) = listOf(
        skipButton(
            when (back) {
                5 -> CommandButton.ICON_SKIP_BACK_5
                10 -> CommandButton.ICON_SKIP_BACK_10
                15 -> CommandButton.ICON_SKIP_BACK_15
                30 -> CommandButton.ICON_SKIP_BACK_30
                else -> CommandButton.ICON_SKIP_BACK
            },
            Player.COMMAND_SEEK_BACK, CommandButton.SLOT_BACK, getString(R.string.action_skip_back, back),
        ),
        skipButton(
            when (forward) {
                5 -> CommandButton.ICON_SKIP_FORWARD_5
                10 -> CommandButton.ICON_SKIP_FORWARD_10
                15 -> CommandButton.ICON_SKIP_FORWARD_15
                30 -> CommandButton.ICON_SKIP_FORWARD_30
                else -> CommandButton.ICON_SKIP_FORWARD // 45 et 60 : pas d'icône dédiée
            },
            Player.COMMAND_SEEK_FORWARD, CommandButton.SLOT_FORWARD, getString(R.string.action_skip_forward, forward),
        ),
    )

    private fun skipButton(icon: Int, command: Int, slot: Int, name: String) =
        CommandButton.Builder(icon).setPlayerCommand(command).setDisplayName(name).setSlots(slot).build()
}

private const val UNHEARD_MS = 2_000L

/** Media3 attend un « futur » Java. Ce pont lui en donne un, rempli par une coroutine. */
private fun <T : Any> CoroutineScope.future(block: suspend () -> T): ListenableFuture<T> {
    val future = SettableFuture.create<T>()
    launch {
        try {
            future.set(block())
        } catch (e: Exception) {
            future.setException(e)
        }
    }
    return future
}

/**
 * Suit le compte actif du lecteur. Un simple rattachement (même adresse, même jeton, le compte vient d'être
 * identifié) change la clé `url` en `url#compte` : la lecture continue et les épisodes chargés prennent la
 * nouvelle clé, pour que plus aucune position ne s'écrive sous l'ancienne. Tout autre changement de serveur ou
 * de compte arrête la lecture : les numéros d'épisode n'ont plus de sens.
 */
internal suspend fun followPlayerAccount(
    states: kotlinx.coroutines.flow.Flow<ConnectionState>,
    player: Player,
    recorder: ProgressRecorder? = null,
    serverOf: (MediaItem) -> String? = MediaItem::server,
    withServer: (MediaItem, String) -> MediaItem = { item, key -> item.withExtras { putString(KEY_SERVER, key) } },
    onRetagged: suspend (from: String, to: String) -> Unit = { _, _ -> },
) {
    var previous: ServerConnection? = null
    states
        .filterIsInstance<ConnectionState.Ready>()
        .map { it.connection }
        .distinctUntilChanged()
        .collect { conn ->
            val before = previous
            previous = conn
            if (before == null || before.key == conn.key) return@collect
            val claim = !before.accountKnown && conn.accountKnown &&
                before.url == conn.url && before.token == conn.token
            if (!claim) {
                player.stop()
                player.clearMediaItems()
                return@collect
            }
            for (index in 0 until player.mediaItemCount) {
                val item = player.getMediaItemAt(index)
                if (serverOf(item) == before.key) player.replaceMediaItem(index, withServer(item, conn.key))
            }
            recorder?.retagServer(before.key, conn.key)
            try {
                onRetagged(before.key, conn.key)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // Disque plein, par exemple : au pire quelques secondes d'écoute perdues, jamais le lecteur.
            }
        }
}
