package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.api.ApiValues
import io.github.antemeri.nozcast.data.api.EpisodeList
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.Catalog
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.matching
import io.github.antemeri.nozcast.ui.model.plain
import io.github.antemeri.nozcast.ui.model.toUi
import io.github.antemeri.nozcast.ui.model.withLocal
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.time.Duration.Companion.seconds

/** Ce que le téléphone sait sans le serveur. */
internal class OnPhone(
    /** Dernier épisode lancé ici, terminé ou non. */
    val last: EpisodeUi? = null,
    val copies: List<EpisodeUi> = emptyList(),
    val queue: List<EpisodeUi> = emptyList(),
    val progress: Map<Long, LocalProgress> = emptyMap(),
) {
    private val copied = copies.mapTo(HashSet()) { it.id }

    fun has(episode: EpisodeUi) = episode.id in copied

    fun unfinished(): EpisodeUi? = last?.takeIf { progress[it.id]?.played != true }?.let { it.withLocal(progress[it.id]) }

    /** Une copie se lit même si le serveur n'a plus l'audio. */
    fun audible(episodes: List<EpisodeUi>) = episodes.map { if (has(it)) it.copy(playable = true) else it }.filter { it.playable }

    /**
     * Tous les épisodes connus ici : ceux des [lists] gardées du serveur, du plus récent au plus ancien, puis les
     * autres. Les copies passent devant : sans réseau, elles seules ont du son.
     */
    fun known(lists: List<EpisodeUi>) =
        audible((lists + copies + queue + listOfNotNull(last)).distinctBy { it.id }).sortedByDescending(::has)
}

/**
 * Choisit l'épisode à lancer quand personne ne l'a touché du doigt : raccourci de l'icône, tuile, commande vocale.
 * Le serveur répond d'abord ; sans lui, ce que le téléphone connaît.
 */
internal class EpisodeFinder(private val podcasts: PodcastRepository, private val phone: suspend () -> OnPhone) {

    /** Le dernier épisode lancé sur ce téléphone, s'il n'est pas terminé. Sans réseau. */
    suspend fun last(): EpisodeUi? = phone().unfinished()

    /** Ce qu'il y a à reprendre : le dernier épisode lancé ici, sinon le dernier commencé ailleurs. */
    suspend fun toResume(): EpisodeUi? {
        val phone = phone()
        return phone.unfinished()
            ?: phone.audible(library().started).withLocal(phone.progress).firstOrNull { it.listening == Listening.InProgress }
    }

    /** L'épisode que désigne une phrase dite à voix haute, ou null : mieux vaut le silence qu'un autre épisode. */
    suspend fun named(words: String): EpisodeUi? {
        if (words.isBlank()) return toResume()
        val title = SpokenTitle(words)
        val phone = phone()
        val library = library()
        val episodes = when {
            title.podcastNamed(library.podcasts) != null -> emptyList() // c'est lui : aucun titre à chercher
            else -> ask(library, title.query(library.podcasts))?.let(phone::audible)
                ?: phone.known(library.episodes)
        }
        return when (val choice = title.choose(library.podcasts, episodes)) {
            is Spoken.Podcast -> ofPodcast(choice.podcast.id, library, phone)
            is Spoken.Episode -> choice.episode.withLocal(phone.progress[choice.episode.id])
            Spoken.Last -> toResume()
            null -> null
        }
    }

    /**
     * Podcasts et épisodes qui portent ces mots, pour la recherche d'Android Auto. Les titres passent avant les
     * descriptions, où le serveur cherche aussi : au volant, on ne voit que les premières lignes.
     */
    suspend fun search(text: String): Pair<List<PodcastUi>, List<EpisodeUi>> {
        val phone = phone()
        val library = library()
        val words = text.trim().plain()
        val inTitle = { episode: EpisodeUi -> words in episode.title.plain() }
        val episodes = ask(library, text)?.let(phone::audible)?.sortedByDescending(inTitle)
            ?: phone.known(library.episodes).filter(inTitle)
        return library.podcasts.matching(text) to episodes.take(SHOWN)
    }

    private suspend fun ofPodcast(id: Long, library: Library, phone: OnPhone): EpisodeUi? {
        if (library.online) {
            // Deux demandes : un épisode commencé il y a longtemps ne serait pas parmi les plus récents.
            val pages = patiently {
                coroutineScope {
                    listOf(ApiValues.IN_PROGRESS, ApiValues.UNPLAYED)
                        .map { async { podcasts.episodes(id, state = null, listening = it, offset = 0, limit = PAGE) } }
                        .awaitAll()
                }
            }
            if (pages != null) return phone.audible(pages.flatMap { it.toUi() }).toHear(phone.progress)
        }
        val saved = loading(onError = {}) { podcasts.savedEpisodes(id, state = null, listening = null) }?.toUi().orEmpty()
        val known = phone.known(saved + library.episodes).filter { it.podcastId == id }
        return known.filter(phone::has).toHear(phone.progress) ?: known.toHear(phone.progress)
    }

    /** Épisodes que le serveur trouve avec ces mots, ou null s'il ne répond pas. */
    private suspend fun ask(library: Library, words: String): List<EpisodeUi>? = when {
        words.isBlank() -> emptyList()
        library.online -> patiently { podcasts.search(words, FOUND) }?.toUi()
        else -> null
    }

    /** La bibliothèque du serveur, ou sa dernière copie. */
    private class Library(private val catalog: Catalog?, val online: Boolean) {
        val podcasts = catalog?.run { podcasts.map { it.toUi(server) } }.orEmpty()

        /** Épisodes commencés, le dernier écouté d'abord. */
        val started by lazy { catalog?.run { inProgress.map { it.toUi(server) } }.orEmpty() }
        val episodes by lazy { catalog?.run { latestUnplayed.map { it.toUi(server) } }.orEmpty() + started }
    }

    private suspend fun library(): Library =
        patiently { podcasts.catalog() }?.let { Library(it, online = true) }
            ?: Library(loading(onError = {}) { podcasts.savedCatalog() }, online = false)

    /** Au volant, une réponse qui tarde ne vaut pas mieux que celle du téléphone. */
    private suspend fun <T> patiently(block: suspend () -> T): T? =
        withTimeoutOrNull(SERVER_PATIENCE) { loading(onError = {}, block) }

    private fun Pair<ServerConnection, EpisodeList>.toUi() = second.episodes.map { it.toUi(first) }

    private companion object {
        val SERVER_PATIENCE = 5.seconds

        /** Le serveur donne d'abord les plus récents, et cherche aussi dans les descriptions : le bon titre peut être loin. */
        const val FOUND = 200

        /** Personne ne lit plus loin en conduisant. */
        const val SHOWN = 50

        /** Comme la page d'un podcast, qui garde la même liste pour l'afficher sans réseau. */
        const val PAGE = 60
    }
}
