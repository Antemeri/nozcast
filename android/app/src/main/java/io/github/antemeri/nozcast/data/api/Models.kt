package io.github.antemeri.nozcast.data.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// Réponses du serveur, réduites aux champs utiles à l'appli (docs/openapi.yaml).
// « @Serializable » crée le code qui transforme le JSON en objets Kotlin.

@Serializable
data class ServerStatus(
    val version: String,
    @SerialName("podcast_count") val podcastCount: Int,
    @SerialName("episode_count") val episodeCount: Int,
    @SerialName("downloaded_count") val downloadedCount: Int,
    // Détails ajoutés plus tard : un serveur plus ancien peut ne pas les donner.
    @SerialName("paused_count") val pausedCount: Int = 0,
    /** Podcasts auxquels on n'est pas abonné ; un serveur plus ancien ne donne que [pausedCount]. */
    @SerialName("unsubscribed_count") val unsubscribedCount: Int? = null,
    @SerialName("pending_count") val pendingCount: Int = 0,
    @SerialName("failed_count") val failedCount: Int = 0,
    @SerialName("feed_error_count") val feedErrorCount: Int = 0,
    @SerialName("downloaded_bytes") val downloadedBytes: Long = 0,
    /** Espace libre sur le disque des téléchargements ; négatif si le serveur ne le dit pas. */
    @SerialName("free_bytes") val freeBytes: Long = -1,
    /** Pourquoi le dossier des téléchargements est inutilisable ; absent si tout va bien. */
    @SerialName("downloads_error") val downloadsError: String? = null,
    /** Vrai si le serveur applique réellement les règles de suppression automatique (`keep_last`). */
    @SerialName("auto_delete") val autoDelete: Boolean = false,
)

@Serializable
data class PodcastList(val podcasts: List<Podcast>)

@Serializable
data class Podcast(
    val id: Long,
    val title: String,
    @SerialName("cover_url") val coverUrl: String,
    val paused: Boolean = false,
    @SerialName("episode_count") val episodeCount: Int,
    @SerialName("downloaded_count") val downloadedCount: Int,
    @SerialName("to_hear_count") val toHearCount: Int,
    // Les champs suivants ont une valeur par défaut : une copie gardée par une version plus ancienne reste lisible.
    val author: String = "",
    val link: String = "",
    val language: String = "",
    @SerialName("feed_url") val feedUrl: String = "",
    @SerialName("downloaded_bytes") val downloadedBytes: Long = 0,
    @SerialName("pending_count") val pendingCount: Int = 0,
    @SerialName("failed_count") val failedCount: Int = 0,
    @SerialName("last_checked_at") val lastCheckedAt: String? = null,
    @SerialName("last_error") val lastError: String? = null,
    /** Abonné : le flux est vérifié. Un serveur plus ancien ne le dit pas, [paused] fait alors foi. */
    val subscribed: Boolean? = null,
    @SerialName("download_mode") val downloadMode: String = DownloadMode.AUTO,
    @SerialName("max_new_per_check") val maxNewPerCheck: Int = 3,
    /** Minutes entre deux vérifications du flux ; 0 pour l'intervalle du serveur. */
    @SerialName("check_every_minutes") val checkEveryMinutes: Int = 0,
    /** Nombre maximal de copies gardées en mode automatique (0 : toutes). */
    @SerialName("keep_last") val keepLast: Int = 0,
    /** Au-delà de [keepLast], ne supprimer que les épisodes écoutés. */
    @SerialName("delete_played_only") val deletePlayedOnly: Boolean = false,
    @SerialName("groups_enabled") val groupsEnabled: Boolean = false,
    @SerialName("is_favorite") val isFavorite: Boolean = false,
    @SerialName("skip_intro_seconds") val skipIntroSeconds: Int = 0,
    @SerialName("skip_outro_seconds") val skipOutroSeconds: Int = 0,
    @SerialName("folder_ids") val folderIds: List<Long> = emptyList(),
)

@Serializable
data class NewPodcast(@SerialName("feed_url") val feedUrl: String)

@Serializable
data class DirectoryList(
    val results: List<DirectoryResult>,
    /** Annuaires configurés sur le serveur (ex. `apple`, `fyyd`, `podcastindex`). */
    val sources: List<String> = emptyList(),
)

/** Podcast trouvé dans l'annuaire, suivi ou non. */
@Serializable
data class DirectoryResult(
    val title: String,
    val author: String? = null,
    @SerialName("feed_url") val feedUrl: String,
    @SerialName("image_url") val imageUrl: String? = null,
    /** Présent seulement si le podcast est déjà suivi. */
    @SerialName("podcast_id") val podcastId: Long? = null,
    val paused: Boolean = false,
    val subscribed: Boolean? = null,
)

/** Abonné à ce résultat de l'annuaire ? Seulement s'il est déjà connu du serveur. */
val DirectoryResult.isSubscribed get() = subscribed ?: !paused

@Serializable
data class EpisodeList(val episodes: List<Episode>, val total: Int)

@Serializable
data class Episode(
    val id: Long,
    @SerialName("podcast_id") val podcastId: Long,
    @SerialName("podcast_title") val podcastTitle: String,
    val title: String,
    @SerialName("published_at") val publishedAt: String? = null,
    @SerialName("duration_seconds") val durationSeconds: Double,
    @SerialName("image_url") val imageUrl: String,
    val state: String,
    val listening: String,
    @SerialName("position_seconds") val positionSeconds: Double,
    /** Dernière écoute, sur n'importe quel appareil. */
    @SerialName("listened_at") val listenedAt: String? = null,
    /** HTML écrit par l'auteur du podcast. Présent seulement quand on demande un épisode seul. */
    val description: String? = null,
    /** Page web de l'épisode chez l'éditeur du podcast (peut être vide). */
    val link: String = "",
    /** Présente si le serveur peut donner l'audio : téléchargé, ou relayé depuis le site du podcast. */
    @SerialName("audio_url") val audioUrl: String? = null,
    val season: Int? = null,
    val number: Int? = null,
    @SerialName("has_chapters") val hasChapters: Boolean = false,
    @SerialName("has_transcript") val hasTranscript: Boolean = false,
    @SerialName("skip_intro_seconds") val skipIntroSeconds: Int = 0,
    @SerialName("skip_outro_seconds") val skipOutroSeconds: Int = 0,
    val dismissed: Boolean = false,
    /** Présent seulement si le podcast range ses épisodes en groupes. */
    val group: GroupRef? = null,
)

@Serializable
data class GroupRef(val id: Long, val name: String)

/** Qui fait la demande : le jeton est celui d'une personne du foyer. */
@Serializable
data class Me(
    val name: String,
    @SerialName("is_admin") val isAdmin: Boolean,
    @SerialName("auto_complete_percent") val autoCompletePercent: Int = 95,
)

@Serializable
data class MeSettingsPatch(
    @SerialName("auto_complete_percent") val autoCompletePercent: Int,
)

@Serializable
data class Bookmark(
    val id: Long,
    @SerialName("episode_id") val episodeId: Long,
    @SerialName("podcast_id") val podcastId: Long = 0,
    @SerialName("episode_title") val episodeTitle: String = "",
    @SerialName("podcast_title") val podcastTitle: String = "",
    @SerialName("position_seconds") val positionSeconds: Double,
    val note: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class PodcastPreferencesPatch(
    @SerialName("skip_intro_seconds") val skipIntroSeconds: Int? = null,
    @SerialName("skip_outro_seconds") val skipOutroSeconds: Int? = null,
)

@Serializable
data class MarkOlderRequest(@SerialName("episode_id") val episodeId: Long)

@Serializable
data class MarkedCount(val marked: Int = 0)

@Serializable
data class BatchEpisodesRequest(
    @SerialName("episode_ids") val episodeIds: List<Long>,
    val action: String,
)

@Serializable
data class BatchUpdatedCount(val updated: Int = 0)

@Serializable
data class DismissedCount(val dismissed: Int = 0)

@Serializable
data class Folder(
    val id: Long,
    val name: String,
    @SerialName("podcast_count") val podcastCount: Int = 0,
    @SerialName("podcast_ids") val podcastIds: List<Long> = emptyList(),
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class FolderList(val folders: List<Folder> = emptyList())

@Serializable
data class FolderDetail(
    val id: Long,
    val name: String,
    @SerialName("podcast_count") val podcastCount: Int = 0,
    @SerialName("podcast_ids") val podcastIds: List<Long> = emptyList(),
    @SerialName("created_at") val createdAt: String = "",
    val podcasts: List<Podcast> = emptyList(),
)

@Serializable
data class FolderName(val name: String)

@Serializable
data class FolderPodcast(@SerialName("podcast_id") val podcastId: Long)

@Serializable
data class FolderPodcastIds(@SerialName("podcast_ids") val podcastIds: List<Long>)

@Serializable
data class BookmarkList(val bookmarks: List<Bookmark> = emptyList())

@Serializable
data class NewBookmark(
    @SerialName("position_seconds") val positionSeconds: Double,
    val note: String = "",
)

/** Réglages d'un podcast. Un champ null n'est pas envoyé, et le serveur ne le change pas. */
@Serializable
data class PodcastSettings(
    @SerialName("download_mode") val downloadMode: String? = null,
    @SerialName("max_new_per_check") val maxNewPerCheck: Int? = null,
    @SerialName("check_every_minutes") val checkEveryMinutes: Int? = null,
    @SerialName("keep_last") val keepLast: Int? = null,
    @SerialName("delete_played_only") val deletePlayedOnly: Boolean? = null,
    @SerialName("confirm_deletion") val confirmDeletion: Boolean? = null,
)

@Serializable
data class QueuedCount(val queued: Int)

@Serializable
data class GroupList(val groups: List<Group>)

@Serializable
data class Group(
    val id: Long,
    val name: String,
    /** Null : le groupe suit le mode de son podcast. */
    @SerialName("download_mode") val downloadMode: String? = null,
    val episodes: Int = 0,
)

@Serializable
data class ChapterList(val chapters: List<Chapter>)

@Serializable
data class Chapter(
    @SerialName("start_seconds") val startSeconds: Double,
    val title: String,
    val url: String? = null,
    @SerialName("image_url") val imageUrl: String? = null,
)

/** Forme du son d'un épisode : son volume du début à la fin, de 0 (le plus calme) à 100 (le plus fort). */
@Serializable
data class Waveform(val levels: List<Int>)

@Serializable
data class TranscriptList(val segments: List<TranscriptSegment>)

/** Un passage de la transcription. Sans horaires (texte brut), [startSeconds] est absent. */
@Serializable
data class TranscriptSegment(
    @SerialName("start_seconds") val startSeconds: Double? = null,
    @SerialName("end_seconds") val endSeconds: Double? = null,
    val speaker: String? = null,
    val text: String,
)

@Serializable
data class QueuedEpisode(@SerialName("episode_id") val episodeId: Long, val first: Boolean)

@Serializable
data class QueueOrder(@SerialName("episode_ids") val episodeIds: List<Long>)

@Serializable
data class Playlist(
    val id: Long,
    val name: String,
    @SerialName("episode_count") val episodeCount: Int = 0,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class PlaylistList(val playlists: List<Playlist>)

@Serializable
data class PlaylistDetail(
    val id: Long,
    val name: String,
    @SerialName("episode_count") val episodeCount: Int = 0,
    @SerialName("created_at") val createdAt: String = "",
    val episodes: List<Episode> = emptyList(),
)

@Serializable
data class PlaylistName(val name: String)

@Serializable
data class PlaylistEpisode(@SerialName("episode_id") val episodeId: Long)

@Serializable
data class ExploreCategory(val id: String, val name: String)

@Serializable
data class ExplorePodcast(
    val rank: Int = 0,
    val genres: List<String> = emptyList(),
    val title: String,
    val author: String? = null,
    @SerialName("feed_url") val feedUrl: String,
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("podcast_id") val podcastId: Long? = null,
    val paused: Boolean = false,
    val subscribed: Boolean? = null,
)

val ExplorePodcast.isSubscribed get() = subscribed ?: !paused

@Serializable
data class ExploreResponse(
    val country: String,
    val countries: List<String> = emptyList(),
    val category: String = "",
    val categories: List<ExploreCategory> = emptyList(),
    val podcasts: List<ExplorePodcast> = emptyList(),
)

@Serializable
data class ExploreEpisode(
    val rank: Int = 0,
    val title: String,
    val show: String,
    @SerialName("page_url") val pageUrl: String? = null,
    @SerialName("feed_url") val feedUrl: String,
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("podcast_id") val podcastId: Long? = null,
    val paused: Boolean = false,
    val subscribed: Boolean? = null,
)

val ExploreEpisode.isSubscribed get() = subscribed ?: !paused

@Serializable
data class ExploreEpisodesResponse(
    val country: String,
    val episodes: List<ExploreEpisode> = emptyList(),
)

@Serializable
data class StatsPodcast(
    @SerialName("podcast_id") val podcastId: Long,
    val title: String,
    @SerialName("listened_seconds") val listenedSeconds: Double = 0.0,
    val sessions: Int = 0,
    val completed: Int = 0,
)

@Serializable
data class ListeningStats(
    val period: String = "30d",
    @SerialName("listened_seconds") val listenedSeconds: Double = 0.0,
    val sessions: Int = 0,
    @SerialName("episodes_started") val episodesStarted: Int = 0,
    @SerialName("episodes_finished") val episodesFinished: Int = 0,
    @SerialName("all_time_finished") val allTimeFinished: Int = 0,
    @SerialName("active_days") val activeDays: Int = 0,
    @SerialName("current_streak_days") val currentStreakDays: Int = 0,
    @SerialName("longest_streak_days") val longestStreakDays: Int = 0,
    @SerialName("avg_active_day_seconds") val avgActiveDaySeconds: Double = 0.0,
    @SerialName("web_seconds") val webSeconds: Double = 0.0,
    @SerialName("api_seconds") val apiSeconds: Double = 0.0,
    @SerialName("top_podcasts") val topPodcasts: List<StatsPodcast> = emptyList(),
    @SerialName("by_hour_seconds") val byHourSeconds: List<Double> = emptyList(),
    @SerialName("by_weekday_seconds") val byWeekdaySeconds: List<Double> = emptyList(),
)

/** Positions de lecture, envoyées puis renvoyées par le serveur. */
@Serializable
data class ProgressList(val progress: List<Progress>)

/** Positions changées sur le serveur. [revision] sert à ne demander ensuite que la suite. */
@Serializable
data class ProgressChanges(val progress: List<Progress>, val revision: Long)

@Serializable
data class Progress(
    @SerialName("episode_id") val episodeId: Long,
    @SerialName("position_seconds") val positionSeconds: Double,
    @SerialName("duration_seconds") val durationSeconds: Double,
    val played: Boolean,
    @SerialName("updated_at") val updatedAt: String,
    /** Seulement à l'envoi. Un serveur plus ancien l'ignore. */
    val marked: Boolean = false,
)

/** Abonné à ce podcast ? */
val Podcast.isSubscribed get() = subscribed ?: !paused

/** Vrai si cet épisode peut être écouté, même s'il n'est pas encore sur le serveur. */
val Episode.playable get() = state == ApiValues.DOWNLOADED || audioUrl != null

/** Valeurs de `state`, `listening` et `order` dans l'API. */
object ApiValues {
    const val DOWNLOADED = "downloaded"
    const val UNPLAYED = "unplayed"
    const val IN_PROGRESS = "in_progress"
    const val PLAYED = "played"
    const val NEWEST = "newest"
    const val OLDEST = "oldest"
    const val LISTENED = "listened"
    /** `group_id` pour les épisodes qui ne sont dans aucun groupe. */
    const val NO_GROUP = -1L
}

/** Valeurs de `download_mode` : ce que le serveur fait des nouveaux épisodes. */
object DownloadMode {
    const val AUTO = "auto"
    const val MANUAL = "manual"
    const val STREAM = "stream"
}
