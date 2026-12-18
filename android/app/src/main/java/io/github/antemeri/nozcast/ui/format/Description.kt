package io.github.antemeri.nozcast.ui.format

import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.LinkInteractionListener
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.fromHtml

private val Tag = Regex("</?[a-zA-Z][^>]*>")

/** Couleurs, polices et images choisies par l'auteur : illisibles ou inutiles sur notre fond sombre. */
private val Ignored = Regex("""<img\b[^>]*>|\s(style|color|face|size|bgcolor)\s*=\s*("[^"]*"|'[^']*')""", RegexOption.IGNORE_CASE)

private val WebAddress = Regex("""https?://[^\s<>"]*[^\s<>".,;:!?)\]]""")

/** Prépare le HTML d'une description. Un texte sans balises garde ses retours à la ligne. */
fun cleanDescription(html: String): String = html.trim().replace(Ignored, "").let { text ->
    if (Tag.containsMatchIn(text)) text else text.replace("\r\n", "\n").replace("\n", "<br>")
}

/** Vrai si le lien peut s'ouvrir : le HTML vient du flux, on n'accepte que des pages web. */
fun isWebLink(url: String): Boolean =
    url.startsWith("https://", ignoreCase = true) || url.startsWith("http://", ignoreCase = true)

/** Texte mis en forme, avec des liens qu'on peut toucher, même écrits sans balise. */
fun descriptionText(html: String, styles: TextLinkStyles, onOpen: (String) -> Unit): AnnotatedString {
    val listener = LinkInteractionListener { link -> (link as? LinkAnnotation.Url)?.let { onOpen(it.url) } }
    val text = AnnotatedString.fromHtml(cleanDescription(html), styles, listener)
    val end = text.text.trimEnd().length
    val trimmed = text.subSequence(0, end)
    return buildAnnotatedString {
        append(trimmed)
        WebAddress.findAll(trimmed.text).forEach { found ->
            val first = found.range.first
            val last = found.range.last + 1
            if (trimmed.getLinkAnnotations(first, last).isEmpty()) {
                addLink(LinkAnnotation.Url(found.value, styles, listener), first, last)
            }
        }
    }
}
