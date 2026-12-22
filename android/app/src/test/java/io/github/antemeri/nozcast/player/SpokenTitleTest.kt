package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.Listening
import io.github.antemeri.nozcast.ui.model.SampleData
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Ce que désigne une phrase dite à voix haute, au volant ou au téléphone. */
class SpokenTitleTest {
    private val podcasts = listOf("L'Heure du Phare", "Code & Marées", "Le Phare", "Émotions fortes", "Émission", "Go")
        .mapIndexed { index, title -> SampleData.podcast(1).copy(id = index + 1L, title = title) }

    private fun episode(id: Long, podcastId: Long, title: String) = SampleData.resume[0].copy(
        id = id, podcastId = podcastId, title = title, listening = Listening.Unplayed, positionSeconds = 0,
    )

    /** Du plus récent au plus ancien, comme les donne le serveur. */
    private val episodes = listOf(
        episode(90, 1, "La tempête de jeudi, heure par heure"),
        episode(80, 2, "Brume sur la baie"),
        episode(70, 2, "Brume sur la baie : ce qu'il faut savoir"),
        episode(60, 1, "Brume sur la baie"),
        episode(50, 1, "Rencontre avec la gardienne du phare"),
        episode(40, 4, "Émission spéciale"),
    )

    private fun said(text: String) = when (val found = SpokenTitle(text).choose(podcasts, episodes)) {
        is Spoken.Podcast -> "podcast ${found.podcast.id}"
        is Spoken.Episode -> "episode ${found.episode.id}"
        Spoken.Last -> "last"
        null -> null
    }

    @Test
    fun aPodcastIsFoundByItsName() {
        assertEquals("podcast 1", said("L'Heure du Phare"))
        assertEquals("podcast 1", said("l heure du phare"))
        assertEquals("podcast 1", said("L’HEURE DU PHARE !"))
        assertEquals("podcast 4", said("emotions fortes"))
        assertEquals("un nom court, dit en entier", "podcast 6", said("go"))
    }

    @Test
    fun anAmpersandIsSpoken() {
        assertEquals("podcast 2", said("code et marées"))
        assertEquals("podcast 2", said("code and marees"))
    }

    @Test
    fun theWordsAroundATitleDoNotCount() {
        assertEquals("podcast 1", said("le dernier épisode de l'heure du phare"))
        assertEquals("podcast 2", said("le podcast code et marées"))
        assertEquals("podcast 4", said("the latest episode of émotions fortes"))
        assertEquals("episode 90", said("l'épisode la tempête de jeudi heure par heure"))
    }

    @Test
    fun anExactNameWinsOverALongerOne() {
        assertEquals("podcast 3", said("le phare"))
        assertEquals("podcast 3", said("phare"))
        assertEquals("podcast 1", said("heure du phare"))
    }

    @Test
    fun anEpisodeIsFoundByItsTitle() {
        assertEquals("episode 90", said("la tempête de jeudi heure par heure"))
        assertEquals("episode 90", said("la tempête de jeudi"))
        assertEquals("episode 50", said("la gardienne du phare"))
        assertEquals("le titre exact avant celui qui le contient, le plus récent d'abord", "episode 80", said("brume sur la baie"))
        assertEquals("episode 70", said("ce qu'il faut savoir"))
    }

    @Test
    fun anEpisodeCanBeNamedWithItsPodcast() {
        assertEquals("episode 60", said("brume sur la baie de l'heure du phare"))
        assertEquals("episode 60", said("heure du phare, brume sur la baie"))
        assertEquals("episode 90", said("l'épisode la tempête de jeudi dans l'heure du phare"))
        assertNull("pas dans ce podcast", said("la gardienne du phare de code et marées"))
    }

    @Test
    fun nothingIsBetterThanSomethingElse() {
        assertNull(said("la cuisine moléculaire"))
        assertNull("« Émission » est un podcast, mais pas celui-là", said("une émission sur les baleines"))
        assertNull("des mots entiers", said("tempê"))
        assertNull("trop court pour deviner, même si un titre le contient", said("ce"))
    }

    @Test
    fun aVagueRequestIsTheLastEpisode() {
        assertEquals("last", said(""))
        assertEquals("last", said("un podcast"))
        assertEquals("last", said("le dernier épisode"))
        assertEquals("last", said("my podcast"))
    }

    @Test
    fun theServerIsAskedForTheTitleAlone() {
        assertEquals("tempete de jeudi", SpokenTitle("L'épisode la tempête de jeudi").query(podcasts))
        assertEquals("brume sur la baie", SpokenTitle("Brume sur la baie de L'Heure du Phare").query(podcasts))
        assertEquals("cuisine moleculaire", SpokenTitle("la cuisine moléculaire").query(podcasts))
    }

    // --- L'épisode d'un podcast ---

    private fun EpisodeUi.started(atMs: Long) = copy(listening = Listening.InProgress, positionSeconds = 60, listenedAtMs = atMs)
    private fun EpisodeUi.played() = copy(listening = Listening.Played)
    private fun toHear(vararg episodes: EpisodeUi, local: List<LocalProgress> = emptyList()) =
        episodes.toList().toHear(local.associateBy { it.episodeId })?.id

    private fun local(id: Long, positionMs: Long, updatedAt: Long, played: Boolean = false) =
        LocalProgress("https://example.org/", id, positionMs, 3_600_000, played, updatedAt, pending = true)

    @Test
    fun aStartedEpisodeComesFirstThenTheNewest() {
        val (new, middle, old) = episodes
        assertEquals("le plus récent non écouté", 90L, toHear(new, middle, old))
        assertEquals("celui qui est commencé", 70L, toHear(new, middle, old.started(1_000)))
        assertEquals("le dernier écouté des deux", 80L, toHear(new, middle.started(2_000), old.started(1_000)))
        assertEquals("le plus récent est écouté", 80L, toHear(new.played(), middle, old))
        assertNull("tout est écouté", toHear(new.played(), middle.played()))
        assertNull(toHear())
    }

    @Test
    fun anEpisodeWithoutSoundIsSkipped() {
        val (new, middle) = episodes
        assertEquals(80L, toHear(new.copy(playable = false), middle))
        assertEquals(90L, toHear(new, middle.started(1_000).copy(playable = false)))
    }

    @Test
    fun whatWasHeardOnThisPhoneCounts() {
        val (new, middle, old) = episodes
        assertEquals("commencé ici, sans réseau", 80L, toHear(new, middle, old, local = listOf(local(80, 60_000, 5_000))))
        assertEquals("terminé ici, sans réseau", 90L, toHear(new, middle.started(1_000), local = listOf(local(80, 0, 5_000, played = true))))
        assertEquals("le plus récemment écouté, ici ou ailleurs", 70L,
            toHear(new, middle.started(3_000), old.started(1_000), local = listOf(local(70, 60_000, 9_000))))
    }
}
