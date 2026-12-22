package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.data.db.LocalProgress

private const val MINUTE_MS = 60_000L
private const val HOUR_MS = 60 * MINUTE_MS
private const val DAY_MS = 24 * HOUR_MS

/**
 * Recule un peu dans un épisode laissé depuis [awayMs], pour retrouver le fil : plus la pause a été longue,
 * plus il en faut. Jamais dans une intro sautée, ni avant le début.
 */
internal fun rewound(positionMs: Long, awayMs: Long, skipIntroMs: Long): Long {
    val back = when {
        awayMs >= DAY_MS -> 20_000L
        awayMs >= HOUR_MS -> 10_000L
        awayMs >= 5 * MINUTE_MS -> 5_000L
        else -> 0L
    }
    return maxOf(positionMs - back, minOf(positionMs, skipIntroMs))
}

/** Temps écoulé depuis cette écoute, faite ici ou ailleurs. */
internal fun LocalProgress.awayMs(): Long = System.currentTimeMillis() - updatedAt

/** Depuis quand le lecteur se tait. Sans rien d'Android : se teste sans téléphone. */
internal class LongPause(private val now: () -> Long) {
    private var since: Long? = null

    /** Pause, ou appel qui suspend la lecture. Le premier des deux compte. */
    fun started() {
        if (since == null) since = now()
    }

    /**
     * L'épisode a changé de place pendant la pause, il y a [agoMs] : l'utilisateur vient de choisir où il
     * reprend, ou il a écouté la suite ailleurs.
     */
    fun moved(agoMs: Long = 0) {
        if (since != null) since = now() - agoMs
    }

    /** Un autre épisode est chargé : il a sa propre position de départ. */
    fun forgotten() {
        since = null
    }

    /** Le son reprend. Renvoie la durée de la pause, 0 s'il n'y en a pas eu. */
    fun ended(): Long = (since?.let { now() - it } ?: 0).also { since = null }
}
