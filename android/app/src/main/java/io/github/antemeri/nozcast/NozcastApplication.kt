package io.github.antemeri.nozcast

import android.app.Application
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.annotation.ExperimentalCoilApi
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.request.crossfade
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.alerts.AlertWorker
import io.github.antemeri.nozcast.alerts.isNewsShown
import io.github.antemeri.nozcast.alerts.showNews
import io.github.antemeri.nozcast.data.CoverCache
import io.github.antemeri.nozcast.data.DownloadWorker
import io.github.antemeri.nozcast.data.NetworkMonitor
import io.github.antemeri.nozcast.data.SyncWorker
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.data.db.NozcastDatabase
import io.github.antemeri.nozcast.data.repository.AudioFiles
import io.github.antemeri.nozcast.data.repository.DownloadRepository
import io.github.antemeri.nozcast.data.repository.NewsRepository
import io.github.antemeri.nozcast.data.repository.PageCache
import io.github.antemeri.nozcast.data.repository.AccountMigration
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.data.repository.AccountSyncCoordinator
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.QueueRepository
import io.github.antemeri.nozcast.data.repository.WaveformRepository
import io.github.antemeri.nozcast.player.EpisodeFinder
import io.github.antemeri.nozcast.player.NowPlaying
import io.github.antemeri.nozcast.player.OnPhone
import io.github.antemeri.nozcast.player.SleepTimer
import io.github.antemeri.nozcast.player.VoiceLevel
import io.github.antemeri.nozcast.player.toEpisodeUi
import io.github.antemeri.nozcast.settings.AppSettingsStore
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.settings.TimerStore

/**
 * Objets partagés par toute l'appli, créés une seule fois. C'est notre « injection » faite à la
 * main : chaque écran vient chercher ici ce dont il a besoin.
 */
class AppContainer(val application: Application) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val client = ServerClient()
    private val database = NozcastDatabase.open(application)
    private val pages = PageCache(database.savedPages())

    /** Travaux du lecteur, qui se commande depuis le fil principal. Survit aux écrans et au service. */
    val mainScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    val connections = ConnectionStore(application, scope)
    val server = ServerAccess(client, connections::current)
    val podcasts = PodcastRepository(server, client, pages)
    val waveforms = WaveformRepository(server, pages)
    val progress = ProgressRepository(server, database.progress())
    val lastEpisodes = database.lastEpisode()
    val speeds = database.podcastSpeed()
    val network = NetworkMonitor(application)
    val account = AccountRepository(application, server, connections, scope, network.available)
    val queue = QueueRepository(server, database.queue()) { SyncWorker.schedule(application) }

    /** Hors des sauvegardes Google : l'audio se retélécharge, et pèserait trop lourd. */
    val audioFiles = AudioFiles(File(application.noBackupFilesDir, "audio"))
    val timerStore = TimerStore(application, scope)
    val appSettings = AppSettingsStore(application, scope)

    /** Partagé par l'écran, qui le montre, et par le service de lecture, qui le fait agir. */
    val sleepTimer = SleepTimer(application, timerStore, mainScope)

    /** Client des pochettes et de l'audio : ils demandent aussi le jeton. */
    val httpClient = client.http { (connections.state.value as? ConnectionState.Ready)?.connection }

    val downloads = DownloadRepository(
        server, database.downloads(), audioFiles, httpClient, onAdded = { DownloadWorker.schedule(application) },
        // Prise avec l'audio : hors ligne aussi, la barre de lecture a la forme du son.
        onArrived = { if (appSettings.current().soundBar) waveforms.find(it, downloaded = true) },
    )

    /** Ce que le lecteur a chargé, ou null. Écrit par le service, montré par la tuile et le widget. */
    val nowPlaying = MutableStateFlow<NowPlaying?>(null)

    /** Niveau de la voix. Mesuré par le service, montré par le fond du lecteur. */
    internal val voiceLevel = VoiceLevel()

    /** Choisit l'épisode que lancent un raccourci, la tuile ou une commande vocale. */
    internal val finder = EpisodeFinder(podcasts, ::onPhone)

    private suspend fun onPhone(): OnPhone {
        val server = connections.current()?.key ?: return OnPhone()
        return OnPhone(
            last = lastEpisodes.find(server)?.toEpisodeUi(),
            copies = downloads.watch(server).first().filter { it.state == Download.DONE }.map { it.episode.toEpisodeUi() },
            queue = queue.watch(server).first().filter { it.playable }.map { it.episode.toEpisodeUi() },
            progress = progress.watch(server).first().associateBy { it.episodeId },
        )
    }

    /** Nouveaux épisodes à signaler. Hors des sauvegardes Google : l'état ne vaut que pour ce téléphone. */
    val news = NewsRepository(
        server, File(application.noBackupFilesDir, "news.json"), application::isNewsShown, application::showNews,
    )

    private val accountMigration = AccountMigration(
        client = client,
        currentConnection = connections::current,
        legacyAccountName = connections::legacyAccountName,
        migrateData = { from, to ->
            database.migration().migrateServer(from, to)
            appSettings.migrateServer(from, to)
            news.migrateServer(from, to)
        },
        claimAccount = connections::claimAccount,
    )

    /** À appeler quand Android a pu permettre ou couper les notifications. */
    fun refreshAlerts() {
        scope.launch { AlertWorker.refresh(this@AppContainer, changed = false) }
    }

    /** Déplace vers [to] d'éventuelles écritures faites juste avant la mise à jour du lecteur. */
    internal suspend fun sweepServerKey(from: String, to: String) {
        database.migration().migrateServer(from, to)
    }

    init {
        // Rattache les données d'avant le multi-comptes au compte déjà connecté, dès que possible.
        scope.launch {
            @OptIn(ExperimentalCoroutinesApi::class)
            connections.state
                .map { (it as? ConnectionState.Ready)?.connection?.takeIf { conn -> !conn.accountKnown } }
                .distinctUntilChanged()
                .flatMapLatest { conn ->
                    if (conn == null) flowOf(null) else merge(flowOf(conn), network.available.map { conn })
                }
                .collect { conn -> 
                    if (conn != null) {
                        try {
                            accountMigration.runFor(conn)
                        } catch (e: kotlinx.coroutines.CancellationException) {
                            throw e
                        } catch (_: Exception) {
                            // Ignorer l'erreur pour ne pas fermer l'appli. Sera re-tenté plus tard.
                        }
                    }
                }
        }
        // Dès qu'un compte actif est connu (démarrage, rattachement, bascule ou retour), relance ce qui attend.
        scope.launch {
            AccountSyncCoordinator(
                hasWaitingDownloads = downloads::hasWaiting,
                scheduleDownloads = { DownloadWorker.schedule(application) },
                scheduleSync = { SyncWorker.schedule(application) },
            ).observe(connections.state)
        }
        // « Wi-Fi seulement » change : les téléchargements en attente repartent avec la nouvelle contrainte.
        // La première valeur lue est l'état au démarrage, pas un changement : on l'ignore.
        scope.launch {
            appSettings.state.filterNotNull().map { it.wifiOnly }.distinctUntilChanged().drop(1).collect {
                if (downloads.hasWaiting()) DownloadWorker.schedule(application)
            }
        }
        // Le réglage des notifications ou le serveur change : les passages sont reprogrammés, ou arrêtés.
        scope.launch {
            val server = connections.state.filter { it != ConnectionState.Loading }
                .map { (it as? ConnectionState.Ready)?.connection?.key }
            combine(appSettings.state.filterNotNull().map { it.alerts }, server, ::Pair)
                .distinctUntilChanged().drop(1)
                .collect { AlertWorker.refresh(this@AppContainer, changed = true) }
        }
    }
}

/** Créée par Android avant tout écran, et gardée tant que l'appli vit. */
class NozcastApplication : Application(), SingletonImageLoader.Factory {
    val container by lazy { AppContainer(this) }

    /** Coil charge les images, les réduit à la bonne taille et les garde en cache. */
    @OptIn(ExperimentalCoilApi::class) // le choix de ce qui reste en cache
    override fun newImageLoader(context: PlatformContext): ImageLoader =
        ImageLoader.Builder(context)
            .components { add(OkHttpNetworkFetcherFactory(callFactory = { container.httpClient }, cacheStrategy = { CoverCache })) }
            .crossfade(250)
            .build()
}
