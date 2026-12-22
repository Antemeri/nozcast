package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.repository.AccountRepository

/**
 * Décide quand un épisode compte comme écouté, et quand sauter sa fin. Ce sont deux choses à part : un
 * épisode compte souvent comme écouté (à 95 %) avant d'arriver à la fin à sauter.
 */
internal class EpisodeEnd {
    enum class Step { Listening, Played, SkipOutro }

    /** Épisode qui compte comme écouté, encore affiché par le lecteur. */
    var played: String? = null
        private set
    private var skipped: String? = null

    /** À appeler pendant la lecture. [Step.Played] et [Step.SkipOutro] ne sont dits qu'une fois. */
    fun at(
        id: String, positionMs: Long, durationMs: Long,
        skipIntroMs: Long, skipOutroMs: Long, autoCompletePercent: Int,
    ): Step = when {
        id != skipped && shouldSkipOutro(positionMs, durationMs, skipIntroMs, skipOutroMs) -> {
            skipped = id
            played = id
            Step.SkipOutro
        }
        id != played && AccountRepository.shouldAutoComplete(positionMs, durationMs, autoCompletePercent) -> {
            played = id
            Step.Played
        }
        else -> Step.Listening
    }

    /** Le lecteur est arrivé au bout de l'épisode. */
    fun reached(id: String) {
        played = id
    }

    /** Le son reprend, là où il en était. */
    fun resumed() {
        played = null
    }

    /** L'utilisateur s'est déplacé dans l'épisode : tout est à redécider. */
    fun restarted() {
        played = null
        skipped = null
    }
}
