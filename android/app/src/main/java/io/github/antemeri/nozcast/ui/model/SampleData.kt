package io.github.antemeri.nozcast.ui.model

import androidx.compose.ui.graphics.Color

/** Fausses données de la maquette. Elles ne servent plus qu'aux previews. */
object SampleData {
    val podcasts = listOf(
        PodcastUi(
            1, "2 heures au large", CoverStyle("2h", Color(0xFF8A4630), Color(0xFFF6C2A3)),
            episodeCount = 214, toHearCount = 38, paused = true,
        ),
        PodcastUi(
            2, "Cap & Sillage", CoverStyle("Cs", Color(0xFF4A5530), Color(0xFFD7E2A8)),
            episodeCount = 96, toHearCount = 12, newCount = 2,
        ),
        PodcastUi(
            3, "Sous le capot", CoverStyle("Sc", Color(0xFF2F463A), Color(0xFFB1DBC0)),
            episodeCount = 58, toHearCount = 7, newCount = 1,
        ),
        PodcastUi(
            4, "Fréquence Nuit", CoverStyle("Fn", Color(0xFF5A3540), Color(0xFFEDBFC6)),
            episodeCount = 131, toHearCount = 40, newCount = 3, downloadedCount = 60,
        ),
        PodcastUi(
            5, "Histoires du soir", CoverStyle("Hs", Color(0xFF6E5220), Color(0xFFF2CF85)),
            episodeCount = 74, toHearCount = 1, newCount = 1,
        ),
    )

    private fun episode(
        id: Long,
        podcast: PodcastUi,
        title: String,
        duration: Int,
        position: Int = 0,
        listening: Listening = if (position > 0) Listening.InProgress else Listening.Unplayed,
    ) = EpisodeUi(
        id = id,
        podcastId = podcast.id,
        podcastTitle = podcast.title,
        title = title,
        cover = podcast.cover,
        durationSeconds = duration,
        positionSeconds = position,
        listening = listening,
    )

    private val episode187 = episode(1187, podcasts[0], "Épisode 187", duration = 7120, position = 2472)

    val resume = listOf(
        episode187,
        episode(2096, podcasts[1], "Préparer une longue traversée", duration = 2880, position = 1728),
        episode(3058, podcasts[2], "Monter son homelab", duration = 4320, position = 648),
    )

    val upNext = listOf(
        resume[1],
        resume[2],
        episode(4131, podcasts[3], "Les voix de minuit", duration = 3120),
    )

    val catalog = CatalogUi(podcasts, favorites = podcasts, resume = resume)

    val shelf = ShelfUi(
        queue = upNext,
        copies = listOf(
            PhoneCopy(resume[0], CopyState.Waiting, bytes = 41_000_000, total = 98_000_000),
            PhoneCopy(resume[1], CopyState.Done, bytes = 46_000_000, total = 46_000_000),
            PhoneCopy(resume[2], CopyState.NoSpace),
        ),
    )

    fun podcast(id: Long): PodcastUi = podcasts.firstOrNull { it.id == id } ?: podcasts.first()

    fun episodesOf(podcastId: Long): List<EpisodeUi> {
        val podcast = podcast(podcastId)
        val last = podcast.episodeCount
        return (last downTo (last - 27).coerceAtLeast(1)).map { number ->
            val id = podcast.id * 1000 + number
            val title = "Épisode $number"
            when {
                id == episode187.id -> episode187
                number == last -> episode(id, podcast, title, 112 * 60)
                number == last - 1 -> episode(id, podcast, title, 6960, position = 3132)
                number == last - 2 -> episode(id, podcast, title, 123 * 60, listening = Listening.Played)
                number == last - 3 -> episode(id, podcast, title, 107 * 60)
                else -> episode(
                    id, podcast, title, duration = (95 + number % 7 * 4) * 60,
                    listening = if (number % 4 == 0) Listening.Unplayed else Listening.Played,
                )
            }
        }
    }

    /** Un générique, une conversation, un temps calme, puis le générique de fin. */
    val soundLevels = List(240) { i ->
        val voice = 34 + (i * 37 % 23) - (i * 11 % 17)
        when {
            i < 12 || i > 226 -> 78 + i * 29 % 23
            i in 140..146 -> 4
            else -> voice
        }
    }

    val player = PlayerUiState(episode187, playing = true, speed = 1.2f, upNext = upNext)

    val timer = TimerUiState(
        remainingSeconds = 18 * 60 + 42,
        endsAt = "23:32",
        duration = TimerDuration.Min20,
        auto = true,
        options = TimerOption.entries.toSet(),
        fromMinute = 22 * 60,
        toMinute = 6 * 60,
    )
}
