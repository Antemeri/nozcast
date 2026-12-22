package io.github.antemeri.nozcast.ui.model

import java.text.Normalizer

/** Podcasts dont le titre contient ce texte. La liste est déjà sur le téléphone : pas de requête. */
fun List<PodcastUi>.matching(query: String): List<PodcastUi> {
    val text = query.trim().plain()
    return filter { text in it.title.plain() }
}

private val Accents = Regex("\\p{Mn}+")

/** Sans majuscules ni accents, comme la recherche du serveur. NFD sépare chaque lettre de son accent. */
internal fun String.plain() =
    Normalizer.normalize(this, Normalizer.Form.NFD).replace(Accents, "").lowercase().replace('’', '\'')
