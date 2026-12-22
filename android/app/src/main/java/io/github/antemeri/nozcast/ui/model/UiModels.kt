package io.github.antemeri.nozcast.ui.model

import androidx.annotation.DrawableRes
import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import io.github.antemeri.nozcast.settings.Sound

// Ce que les écrans affichent. Ils ne connaissent ni le serveur ni le lecteur audio :
// on peut donc les dessiner avec de fausses données, et brancher les vraies plus tard.
// « @Immutable » promet à Compose que ces objets ne changent pas, pour éviter des dessins inutiles.

/**
 * Pochette. Les initiales sur fond de couleur s'affichent en attendant l'image, ou à sa place
 * si le podcast n'en a pas.
 */
@Immutable
data class CoverStyle(
    val tag: String,
    val background: Color,
    val foreground: Color,
    /** Image réduite (480 pixels), pour les listes. */
    val smallImage: String? = null,
    /** Image d'origine, pour les grandes pochettes. */
    val largeImage: String? = null,
    /** Icône à la place des initiales : la tuile d'une page de l'appli, pas d'un podcast. */
    @DrawableRes val icon: Int? = null,
)

/** Ce que « Plus de détails » montre d'un podcast, prêt à afficher. Les textes vides ne sont pas écrits. */
@Immutable
data class PodcastDetails(
    /** Place que les épisodes téléchargés prennent sur le serveur. */
    val bytes: Long,
    val author: String,
    val language: String,
    val website: String,
    /** Adresse du flux d'origine, chez l'auteur du podcast. */
    val feedUrl: String,
    /** Page du podcast dans l'application web de Nozcast. */
    val webUrl: String,
    val pendingCount: Int,
    val failedCount: Int,
    val lastChecked: String?,
    val lastError: String?,
)

@Immutable
data class PodcastUi(
    val id: Long,
    val title: String,
    val cover: CoverStyle,
    val episodeCount: Int,
    /** Épisodes téléchargés et pas encore écoutés. */
    val toHearCount: Int,
    val downloadedCount: Int = episodeCount,
    val newCount: Int = 0,
    /** Pas abonné : le serveur ne vérifie plus le flux et ne télécharge plus rien. */
    val paused: Boolean = false,
    val details: PodcastDetails? = null,
    val downloadMode: DownloadChoice = DownloadChoice.Auto,
    val maxNewPerCheck: Int = 3,
    /** Minutes entre deux vérifications ; 0 pour l'intervalle du serveur. */
    val checkEveryMinutes: Int = 0,
    /** Nombre maximal de copies gardées en mode automatique (0 : toutes). */
    val keepLast: Int = 0,
    /** Au-delà de [keepLast], ne supprimer que les épisodes écoutés. */
    val deletePlayedOnly: Boolean = false,
    val groupsEnabled: Boolean = false,
    val isFavorite: Boolean = false,
    val skipIntroSeconds: Int = 0,
    val skipOutroSeconds: Int = 0,
    val folderIds: List<Long> = emptyList(),
) {
    val allDownloaded get() = episodeCount > 0 && downloadedCount >= episodeCount
}

/** Ce que le serveur fait des nouveaux épisodes d'un podcast. */
enum class DownloadChoice(val api: String) {
    Auto("auto"), Manual("manual"), Stream("stream");

    companion object {
        fun of(api: String) = entries.firstOrNull { it.api == api } ?: Auto
    }
}

/** Contenu de l'accueil et de la bibliothèque. */
@Immutable
data class CatalogUi(
    val podcasts: List<PodcastUi>,
    /** Les mêmes, les plus utiles d'abord : l'accueil montre les premiers en tuiles. */
    val favorites: List<PodcastUi>,
    val resume: List<EpisodeUi>,
)

/** Podcast trouvé dans l'annuaire. [podcastId] est son numéro s'il est déjà suivi. */
@Immutable
data class DirectoryUi(
    val title: String,
    val author: String?,
    val feedUrl: String,
    val cover: CoverStyle,
    val podcastId: Long? = null,
    val paused: Boolean = false,
)

enum class CopyState { Waiting, Done, Failed, NoSpace }

/** Copie d'un épisode sur le téléphone, complète ou en train d'arriver. */
@Immutable
data class PhoneCopy(val episode: EpisodeUi, val state: CopyState, val bytes: Long = 0, val total: Long = 0) {
    val done get() = state == CopyState.Done

    /** Entre 0 et 1, ou null si rien n'est encore arrivé. */
    val progress get() = if (total > 0 && bytes > 0) bytes.toFloat() / total else null
}

/** Ce que le téléphone garde lui-même : la file d'attente et les épisodes téléchargés. */
@Immutable
data class ShelfUi(val queue: List<EpisodeUi> = emptyList(), val copies: List<PhoneCopy> = emptyList()) {
    private val queued = queue.mapTo(HashSet()) { it.id }
    private val byEpisode = copies.associateBy { it.episode.id }

    fun isQueued(episodeId: Long) = episodeId in queued
    fun copy(episodeId: Long): PhoneCopy? = byEpisode[episodeId]
}

enum class Listening { Unplayed, InProgress, Played }

@Immutable
data class EpisodeUi(
    val id: Long,
    val podcastId: Long,
    val podcastTitle: String,
    val title: String,
    val cover: CoverStyle,
    val durationSeconds: Int,
    val positionSeconds: Int = 0,
    val listening: Listening = Listening.Unplayed,
    val downloaded: Boolean = true,
    /** Vrai aussi pour un épisode que le serveur relaie sans l'avoir. */
    val playable: Boolean = downloaded,
    /** Date de publication, prête à afficher. */
    val date: String? = null,
    /** Dernière écoute connue du serveur, en millisecondes depuis 1970. */
    val listenedAtMs: Long = 0,
    val season: Int? = null,
    val number: Int? = null,
    /** Groupe de l'épisode, si son podcast en a. */
    val group: String? = null,
    val hasChapters: Boolean = false,
    val hasTranscript: Boolean = false,
    val skipIntroSeconds: Int = 0,
    val skipOutroSeconds: Int = 0,
    val dismissed: Boolean = false,
    /** Page web de l'épisode chez l'éditeur (vide si absente). */
    val link: String = "",
) {
    val remainingSeconds get() = (durationSeconds - positionSeconds).coerceAtLeast(0)
    val progress get() = if (durationSeconds > 0) positionSeconds.toFloat() / durationSeconds else 0f
}

@Immutable
data class PlayerUiState(
    val episode: EpisodeUi,
    /** Montrer « pause » plutôt que « lecture ». Vrai aussi pendant un chargement. */
    val playing: Boolean,
    /** Le son sort vraiment : la barre ondule. */
    val moving: Boolean = playing,
    val speed: Float,
    val sound: Sound = Sound(),
    val upNext: List<EpisodeUi> = emptyList(),
    val status: PlayerStatus = PlayerStatus.Ok,
    /** Durées des boutons de saut, d'après les réglages. */
    val skipBackSeconds: Int = 10,
    val skipForwardSeconds: Int = 30,
)

enum class PlayerStatus { Ok, Loading, Reconnecting, Failed }

/** Durées proposées. [minutes] est absent pour « fin de l'épisode ». */
enum class TimerDuration(val minutes: Int?) {
    Min10(10), Min15(15), Min20(20), Min30(30), Min45(45), EndOfEpisode(null)
}

enum class TimerOption { Auto, Shake, Fade, Rewind }

@Immutable
data class TimerUiState(
    /** Temps restant, ou null si aucun minuteur ne tourne. */
    val remainingSeconds: Int?,
    val endsAt: String,
    /** Lancé tout seul par la plage horaire. */
    val auto: Boolean = false,
    /** Le son baisse : la pause arrive dans moins de 30 s. */
    val fading: Boolean = false,
    /** Suit la fin de l'épisode, sans fondu ni prolongation. */
    val endOfEpisode: Boolean = false,
    val duration: TimerDuration,
    val options: Set<TimerOption>,
    /** Plage automatique, en minutes depuis minuit. */
    val fromMinute: Int,
    val toMinute: Int,
) {
    /** « Fin de l'épisode » choisi alors que rien n'est en cours : pas encore de compte à rebours. */
    val waiting get() = endOfEpisode && remainingSeconds == 0
    val countdownSeconds get() = remainingSeconds.takeUnless { waiting }
}
