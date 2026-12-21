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

/** Horodatages de type `04:12` ou `1:12:30` dans une description d'épisode. */
private val Timestamp = Regex("""(?<![\d:/.])(?:(\d{1,2}):)?(\d{1,2}):(\d{2})(?![\d:/.])""")

data class TimestampMatch(val range: IntRange, val seconds: Int, val label: String)

/** Repère les horodatages valides dans un texte brut ; ignore ceux au-delà de [maxSeconds] si connu. */
fun findTimestamps(text: String, maxSeconds: Int = 0): List<TimestampMatch> {
    if (text.isEmpty()) return emptyList()
    val out = mutableListOf<TimestampMatch>()
    Timestamp.findAll(text).forEach { match ->
        val hText = match.groupValues[1]
        val m = match.groupValues[2].toIntOrNull() ?: return@forEach
        val s = match.groupValues[3].toIntOrNull() ?: return@forEach
        if (s !in 0..59) return@forEach
        val total = if (hText.isNotEmpty()) {
            val h = hText.toIntOrNull() ?: return@forEach
            if (m !in 0..59 || h > 24) return@forEach
            h * 3600 + m * 60 + s
        } else {
            if (m > 180) return@forEach
            m * 60 + s
        }
        if (maxSeconds > 0 && total >= maxSeconds) return@forEach
        out += TimestampMatch(match.range, total, match.value)
    }
    return out
}

/** Prépare le HTML d'une description. Un texte sans balises garde ses retours à la ligne. */
fun cleanDescription(html: String): String = html.trim().replace(Ignored, "").let { text ->
    if (Tag.containsMatchIn(text)) text else text.replace("\r\n", "\n").replace("\n", "<br>")
}

/** Vrai si le lien peut s'ouvrir : le HTML vient du flux, on n'accepte que des pages web. */
fun isWebLink(url: String): Boolean =
    url.startsWith("https://", ignoreCase = true) || url.startsWith("http://", ignoreCase = true)

/**
 * Texte mis en forme, avec des liens web et des horodatages qu'on peut toucher.
 * Les horodatages déjà dans un lien web ou au-delà de [maxSeconds] ne sont pas transformés.
 */
fun descriptionText(
    html: String,
    styles: TextLinkStyles,
    onOpen: (String) -> Unit,
    maxSeconds: Int = 0,
    onSeek: ((Int) -> Unit)? = null,
): AnnotatedString {
    val listener = LinkInteractionListener { link -> (link as? LinkAnnotation.Url)?.let { onOpen(it.url) } }
    val text = AnnotatedString.fromHtml(cleanDescription(html), styles, listener)
    val end = text.text.trimEnd().length
    val trimmed = text.subSequence(0, end)
    return buildAnnotatedString {
        append(trimmed)
        val occupied = mutableListOf<IntRange>()
        trimmed.getLinkAnnotations(0, trimmed.length).forEach { ann ->
            occupied += ann.start until ann.end
        }
        WebAddress.findAll(trimmed.text).forEach { found ->
            val first = found.range.first
            val last = found.range.last + 1
            if (occupied.none { first < it.last + 1 && it.first < last }) {
                addLink(LinkAnnotation.Url(found.value, styles, listener), first, last)
                occupied += first until last
            }
        }
        if (onSeek != null) {
            findTimestamps(trimmed.text, maxSeconds).forEach { ts ->
                val first = ts.range.first
                val last = ts.range.last + 1
                if (occupied.none { first < it.last + 1 && it.first < last }) {
                    addLink(
                        LinkAnnotation.Clickable(
                            tag = "timestamp:${ts.seconds}",
                            styles = styles,
                            linkInteractionListener = LinkInteractionListener { onSeek(ts.seconds) },
                        ),
                        first,
                        last,
                    )
                    occupied += first until last
                }
            }
        }
    }
}
