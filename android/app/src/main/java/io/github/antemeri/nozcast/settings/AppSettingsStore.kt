package io.github.antemeri.nozcast.settings

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.floatPreferencesKey
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.longPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

/** Night : presque noir. Black : noir pur, pixels éteints. Brown : le brun des débuts. */
enum class AppTheme { Night, Black, Brown }

/** Réglages de lecture, de téléchargement et d'apparence. Ceux du minuteur sont dans [TimerStore]. */
data class AppSettings(
    val skipBackSeconds: Int = 10,
    val skipForwardSeconds: Int = 30,
    /** Vitesse des podcasts dont la vitesse n'a jamais été choisie. */
    val defaultSpeed: Float = 1f,
    /** Son choisi podcast par podcast, voir [soundOf]. Aucun réglage ne le change pour tous à la fois. */
    val podcastSounds: Map<String, Sound> = emptyMap(),
    /** Passer à l'épisode suivant de la file à la fin de chaque épisode. */
    val autoAdvance: Boolean = true,
    /** Reculer un peu quand l'écoute reprend après une longue pause. */
    val rewindOnResume: Boolean = true,
    val wifiOnly: Boolean = false,
    /** Effacer la copie du téléphone d'un épisode écouté jusqu'au bout. Jamais celle du serveur. */
    val removeAfterListening: Boolean = false,
    val theme: AppTheme = AppTheme.Night,
    /** Teinter les écrans avec les couleurs de la pochette. */
    val coverTints: Boolean = true,
    /** Donner à la barre de lecture la forme du son, quand le serveur la connaît. */
    val soundBar: Boolean = true,
    /** Laisser le fond du lecteur bouger à peine avec la voix. */
    val livingPlayer: Boolean = true,
    /** Charger les images de chapitres depuis le site du podcast (désactivé par défaut pour la vie privée). */
    val chapterImages: Boolean = false,
    /** Nouveaux épisodes à signaler. */
    val alerts: AlertSettings = AlertSettings(),
    /** La permission « réseau local » a déjà été demandée au premier lancement. */
    val localNetworkAsked: Boolean = false,
    /** Sections affichées dans la Bibliothèque et l'interface (désactivables si inutiles). */
    val showInbox: Boolean = true,
    val showFolders: Boolean = true,
    val showBookmarks: Boolean = true,
    val showPlaylists: Boolean = true,
    val showHistory: Boolean = true,
    /** Destination d'un « match » dans la boîte de réception : 0 = file d'attente, sinon ID de playlist. */
    val triageTargetPlaylistId: Long = 0L,
    /** Fenêtre récente affichée dans la boîte de réception en jours (21 = 3 semaines, 0 = tout). */
    val inboxDays: Int = 21,
) {
    companion object {
        val SKIP_BACK_CHOICES = listOf(5, 10, 15, 30)
        val SKIP_FORWARD_CHOICES = listOf(10, 15, 30, 45, 60)
        val INBOX_DAYS_CHOICES = listOf(7, 14, 21, 30, 90, 0)
    }
}

/** Garde ces réglages dans le même fichier que la connexion. */
class AppSettingsStore(context: Context, scope: CoroutineScope) {
    private val store = context.applicationContext.settings

    /** Null tant que le fichier n'est pas lu. */
    val state: StateFlow<AppSettings?> = store.data.map(::read).stateIn(scope, SharingStarted.Eagerly, null)

    suspend fun current(): AppSettings = state.filterNotNull().first()

    suspend fun migrateServer(from: String, to: String) {
        update { it.migrateServer(from, to) }
    }

    suspend fun update(change: (AppSettings) -> AppSettings) {
        store.edit {
            val new = change(read(it))
            it[SKIP_BACK] = new.skipBackSeconds
            it[SKIP_FORWARD] = new.skipForwardSeconds
            it[SPEED] = new.defaultSpeed
            it[PODCAST_SOUNDS] = writeSounds(new.podcastSounds)
            it[AUTO_ADVANCE] = new.autoAdvance
            it[REWIND_ON_RESUME] = new.rewindOnResume
            it[WIFI_ONLY] = new.wifiOnly
            it[REMOVE_AFTER] = new.removeAfterListening
            it[THEME] = new.theme.name
            it[COVER_TINTS] = new.coverTints
            it[SOUND_BAR] = new.soundBar
            it[LIVING_PLAYER] = new.livingPlayer
            it[CHAPTER_IMAGES] = new.chapterImages
            it[ALERTS] = writeAlerts(new.alerts)
            it[LOCAL_NETWORK_ASKED] = new.localNetworkAsked
            it[SHOW_INBOX] = new.showInbox
            it[SHOW_FOLDERS] = new.showFolders
            it[SHOW_BOOKMARKS] = new.showBookmarks
            it[SHOW_PLAYLISTS] = new.showPlaylists
            it[SHOW_HISTORY] = new.showHistory
            it[TRIAGE_TARGET_PLAYLIST] = new.triageTargetPlaylistId
            it[INBOX_DAYS] = new.inboxDays
        }
    }

    private fun read(saved: Preferences): AppSettings {
        val default = AppSettings()
        return AppSettings(
            skipBackSeconds = saved[SKIP_BACK] ?: default.skipBackSeconds,
            skipForwardSeconds = saved[SKIP_FORWARD] ?: default.skipForwardSeconds,
            defaultSpeed = saved[SPEED] ?: default.defaultSpeed,
            podcastSounds = readSounds(saved[PODCAST_SOUNDS]),
            autoAdvance = saved[AUTO_ADVANCE] ?: default.autoAdvance,
            rewindOnResume = saved[REWIND_ON_RESUME] ?: default.rewindOnResume,
            wifiOnly = saved[WIFI_ONLY] ?: default.wifiOnly,
            removeAfterListening = saved[REMOVE_AFTER] ?: default.removeAfterListening,
            theme = AppTheme.entries.firstOrNull { it.name == saved[THEME] } ?: default.theme,
            coverTints = saved[COVER_TINTS] ?: default.coverTints,
            soundBar = saved[SOUND_BAR] ?: default.soundBar,
            livingPlayer = saved[LIVING_PLAYER] ?: default.livingPlayer,
            chapterImages = saved[CHAPTER_IMAGES] ?: default.chapterImages,
            alerts = readAlerts(saved[ALERTS]),
            localNetworkAsked = saved[LOCAL_NETWORK_ASKED] ?: default.localNetworkAsked,
            showInbox = saved[SHOW_INBOX] ?: default.showInbox,
            showFolders = saved[SHOW_FOLDERS] ?: default.showFolders,
            showBookmarks = saved[SHOW_BOOKMARKS] ?: default.showBookmarks,
            showPlaylists = saved[SHOW_PLAYLISTS] ?: default.showPlaylists,
            showHistory = saved[SHOW_HISTORY] ?: default.showHistory,
            triageTargetPlaylistId = saved[TRIAGE_TARGET_PLAYLIST] ?: default.triageTargetPlaylistId,
            inboxDays = saved[INBOX_DAYS] ?: default.inboxDays,
        )
    }

    private companion object {
        val SKIP_BACK = intPreferencesKey("skip_back")
        val SKIP_FORWARD = intPreferencesKey("skip_forward")
        val SPEED = floatPreferencesKey("default_speed")
        val PODCAST_SOUNDS = stringPreferencesKey("podcast_sounds")
        val AUTO_ADVANCE = booleanPreferencesKey("auto_advance")
        val REWIND_ON_RESUME = booleanPreferencesKey("rewind_on_resume")
        val WIFI_ONLY = booleanPreferencesKey("wifi_only")
        val REMOVE_AFTER = booleanPreferencesKey("remove_after_listening")
        val THEME = stringPreferencesKey("theme")
        val COVER_TINTS = booleanPreferencesKey("cover_tints")
        val SOUND_BAR = booleanPreferencesKey("sound_bar")
        val LIVING_PLAYER = booleanPreferencesKey("living_player")
        val CHAPTER_IMAGES = booleanPreferencesKey("chapter_images")
        val ALERTS = stringPreferencesKey("alerts")
        val LOCAL_NETWORK_ASKED = booleanPreferencesKey("local_network_asked")
        val SHOW_INBOX = booleanPreferencesKey("show_inbox")
        val SHOW_FOLDERS = booleanPreferencesKey("show_folders")
        val SHOW_BOOKMARKS = booleanPreferencesKey("show_bookmarks")
        val SHOW_PLAYLISTS = booleanPreferencesKey("show_playlists")
        val SHOW_HISTORY = booleanPreferencesKey("show_history")
        val TRIAGE_TARGET_PLAYLIST = longPreferencesKey("triage_target_playlist")
        val INBOX_DAYS = intPreferencesKey("inbox_days")
    }
}
