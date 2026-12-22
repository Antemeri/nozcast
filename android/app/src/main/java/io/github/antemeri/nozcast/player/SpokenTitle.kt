package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.plain
import io.github.antemeri.nozcast.ui.model.withLocal
import java.util.Collections

/** Ce que désigne une phrase dite à voix haute. */
internal sealed interface Spoken {
    /** Rien de précis, comme « joue un podcast » : le dernier épisode. */
    data object Last : Spoken

    data class Podcast(val podcast: PodcastUi) : Spoken

    data class Episode(val episode: EpisodeUi) : Spoken
}

/**
 * Une phrase dite à voix haute, comparée aux titres sans accents, majuscules ni ponctuation. Mieux vaut ne rien
 * trouver que lancer autre chose : un titre se dit mot pour mot, en entier ou en partie.
 */
internal class SpokenTitle(text: String) {
    private val said = text.words()

    /** La phrase sans ce qui entoure un titre : « le dernier épisode de ». */
    private val title = said.withoutAround()

    /** Le podcast qui porte ce nom. Il n'y a alors aucun épisode à chercher. */
    fun podcastNamed(podcasts: List<PodcastUi>): PodcastUi? = podcasts.firstOrNull { isExactly(it.title) }

    /** Mots à demander au serveur, qui veut les trouver tous : sans le nom du podcast, qu'il ne cherche pas. */
    fun query(podcasts: List<PodcastUi>): String = (inside(podcasts).firstOrNull()?.second ?: title).joinToString(" ")

    /** Du plus sûr au moins sûr : un nom exact d'abord, puis un bout de nom. [episodes] va du plus récent au plus ancien. */
    fun choose(podcasts: List<PodcastUi>, episodes: List<EpisodeUi>): Spoken? {
        podcastNamed(podcasts)?.let { return Spoken.Podcast(it) }
        episodes.firstOrNull { isExactly(it.title) }?.let { return Spoken.Episode(it) }
        if (title.isEmpty()) return Spoken.Last
        if (title.letters < SHORTEST) return null
        podcasts.filter { title in it.title.words() }.minByOrNull { it.title.length }?.let { return Spoken.Podcast(it) }
        episodes.firstOrNull { title in it.title.words() }?.let { return Spoken.Episode(it) }
        return inside(podcasts).firstNotNullOfOrNull { (podcast, rest) ->
            val own = episodes.filter { it.podcastId == podcast.id }
            own.firstOrNull { it.title.words().withoutAround() == rest } ?: own.firstOrNull { rest in it.title.words() }
        }?.let(Spoken::Episode)
    }

    private fun isExactly(name: String): Boolean {
        val words = name.words()
        return words.isNotEmpty() && (words == said || (title.isNotEmpty() && words.withoutAround() == title))
    }

    /** « La tempête de jeudi, de L'Heure du Phare » : les podcasts nommés dans la phrase, et ce qu'elle dit d'autre. */
    private fun inside(podcasts: List<PodcastUi>): List<Pair<PodcastUi, List<String>>> = podcasts
        .map { it to it.title.words().withoutAround() }
        .filter { (_, name) -> name.letters >= SHORTEST && name in title }
        .sortedByDescending { (_, name) -> name.letters }
        .map { (podcast, name) ->
            val at = Collections.indexOfSubList(title, name)
            podcast to title.take(at).withoutAround() + title.drop(at + name.size).withoutAround()
        }
        .filter { (_, rest) -> rest.isNotEmpty() }

    private companion object {
        /** En dessous, un bout de nom se trouve partout. */
        const val SHORTEST = 3
    }
}

/** L'épisode d'un podcast à écouter : celui qui est commencé, sinon le plus récent pas encore écouté. */
internal fun List<EpisodeUi>.toHear(local: Map<Long, LocalProgress>): EpisodeUi? {
    val playable = filter { it.playable }.withLocal(local)
    return playable.filter { it.listening == Listening.InProgress }
        .maxByOrNull { maxOf(it.listenedAtMs, local[it.id]?.updatedAt ?: 0) }
        ?: playable.firstOrNull { it.listening == Listening.Unplayed }
}

private val BetweenWords = Regex("[^\\p{L}\\p{N}]+")

/** « Code & Marées » se dit « code et marées » : ces mots ne comptent pas. */
private val And = setOf("et", "and")

/** Ce qui entoure un titre dans une phrase, en français et en anglais. */
private val Around = (
    "le la les l un une de du des d mon ma mes sur dans podcast podcasts episode episodes emission emissions " +
        "dernier derniere derniers nouveau nouvel nouvelle suite joue lance mets ecoute ecouter reprends " +
        "the a an of from my in on latest last newest new show play listen to resume nozcast"
    ).split(" ").toSet()

private fun String.words() = plain().split(BetweenWords).filter { it.isNotEmpty() && it !in And }

private fun List<String>.withoutAround() = dropWhile(Around::contains).dropLastWhile(Around::contains)

private val List<String>.letters get() = sumOf { it.length }

/** Vrai si [words] se suivent dans cette liste. */
private operator fun List<String>.contains(words: List<String>) = Collections.indexOfSubList(this, words) >= 0
