package io.github.antemeri.nozcast

import android.content.Intent
import android.provider.MediaStore

/**
 * Ce qu'on peut demander à l'appli depuis l'extérieur : un raccourci de son icône, un partage, une commande vocale,
 * la notification. La liste est fermée : [MainActivity] s'ouvre depuis n'importe quelle appli du téléphone, et aucune
 * ne doit pouvoir lui désigner une page à son gré.
 */
sealed interface Launch {
    /** Le lecteur, depuis la notification ou le widget. */
    data object Player : Launch

    /** Relance le dernier épisode sans autre appui. */
    data object Resume : Launch

    data object Queue : Launch

    data object Inbox : Launch

    /** Ce qu'annonce la notification des nouveaux épisodes. Elle ne dit pas lequel : l'appli le relit elle-même. */
    data object News : Launch

    /** L'onglet « Chercher » avec ce texte. Vide : le champ attend, clavier ouvert. */
    data class Search(val text: String) : Launch

    /** Écoute ce que désignent ces mots dits à voix haute. */
    data class Listen(val words: String) : Launch
}

/** Raccourcis de l'icône, écrits aussi dans `res/xml/shortcuts.xml`. */
private const val ACTION_RESUME = "io.github.antemeri.nozcast.RESUME"
private const val ACTION_QUEUE = "io.github.antemeri.nozcast.QUEUE"
private const val ACTION_INBOX = "io.github.antemeri.nozcast.INBOX"
private const val ACTION_SEARCH = "io.github.antemeri.nozcast.SEARCH"

/** Ce que demande une action d'Android, ou null pour seulement ouvrir l'appli. */
internal fun launchOf(action: String?, sharedText: String? = null, spokenWords: String? = null): Launch? = when (action) {
    MainActivity.ACTION_OPEN_PLAYER -> Launch.Player
    MainActivity.ACTION_NEWS -> Launch.News
    ACTION_RESUME -> Launch.Resume
    ACTION_QUEUE -> Launch.Queue
    ACTION_INBOX -> Launch.Inbox
    ACTION_SEARCH -> Launch.Search("")
    Intent.ACTION_SEND -> Launch.Search(searchTextOf(sharedText.orEmpty()))
    // « Joue Nozcast », sans rien de plus précis, arrive avec une phrase vide.
    MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH ->
        spokenWords.orEmpty().trim().let { if (it.isEmpty()) Launch.Resume else Launch.Listen(it) }
    else -> null
}

private val Address = Regex("""https?://[^\s<>"«»“”]+""", RegexOption.IGNORE_CASE)
private val Blank = Regex("\\s+")

/** Bien assez pour un titre partagé, et la limite de l'annuaire du serveur. */
private const val MAX_TEXT = 100

/** Les applis partagent une phrase autour de l'adresse : on garde la première adresse, sinon le texte lui-même. */
private fun searchTextOf(shared: String): String =
    Address.find(shared)?.value?.withoutSentenceEnd()
        ?: shared.trim().replace(Blank, " ").take(MAX_TEXT).trim()

/** Le point final n'est pas dans l'adresse. Une parenthèse fermante y est si l'adresse l'a ouverte. */
private fun String.withoutSentenceEnd(): String {
    var address = this
    while (true) {
        val last = address.lastOrNull() ?: return address
        val outside = when (last) {
            ')' -> address.count { it == ')' } > address.count { it == '(' }
            ']' -> address.count { it == ']' } > address.count { it == '[' }
            else -> last in ".,;:!?'’…"
        }
        if (!outside) return address
        address = address.dropLast(1)
    }
}
