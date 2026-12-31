package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.format.isWebLink
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/** Index du chapitre en cours pour [positionSeconds], ou -1 si aucun chapitre n'a commencé. */
fun currentChapterIndex(chapters: List<Chapter>, positionSeconds: Int): Int {
    if (chapters.isEmpty()) return -1
    var found = -1
    for (i in chapters.indices) {
        if (chapters[i].startSeconds.toInt() <= positionSeconds) found = i
    }
    return found
}

/** Adresse de l'image d'un chapitre, seulement si l'utilisateur a autorisé leur chargement. */
internal fun Chapter.displayedImageUrl(enabled: Boolean): String? =
    if (enabled) imageUrl?.takeIf(::isWebLink) else null

/**
 * Une ligne de chapitre (utilisée sur la fiche épisode et dans le panneau du lecteur) :
 * miniature optionnelle, horodatage, titre et lien externe optionnel.
 */
@Composable
fun ChapterRow(
    chapter: Chapter,
    enabled: Boolean,
    onPlayAt: (Int) -> Unit,
    modifier: Modifier = Modifier,
    active: Boolean = false,
    showImages: Boolean = false,
) {
    val start = chapter.startSeconds.toInt().coerceAtLeast(0)
    val browser = LocalUriHandler.current
    val link = chapter.url?.takeIf(::isWebLink)
    val image = chapter.displayedImageUrl(showImages)

    Row(
        modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(if (active) NozcastColors.SurfaceHigh else androidx.compose.ui.graphics.Color.Transparent)
            .clickable(enabled = enabled, onClickLabel = stringResource(R.string.action_play_chapter)) { onPlayAt(start) }
            .heightIn(min = 48.dp)
            .padding(horizontal = if (active) 10.dp else 0.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (image != null) {
            AsyncImage(
                model = image,
                contentDescription = null,
                modifier = Modifier.size(40.dp).clip(RoundedCornerShape(8.dp)),
                contentScale = ContentScale.Crop,
            )
        }
        Text(
            formatClock(start),
            Modifier.width(56.dp),
            style = MaterialTheme.typography.labelLarge.tabularNumbers(),
            fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
            color = if (active) NozcastColors.Terracotta else NozcastColors.TerracottaLight,
        )
        Text(
            chapter.title,
            Modifier.weight(1f),
            style = MaterialTheme.typography.bodyLarge,
            fontWeight = if (active) FontWeight.Bold else FontWeight.Normal,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        if (link != null) {
            ActionIcon(
                R.drawable.ic_open_in_new,
                stringResource(R.string.action_open_chapter_link),
                onClick = {
                    try {
                        browser.openUri(link)
                    } catch (_: Exception) {
                    }
                },
                iconSize = 18.dp,
                tint = NozcastColors.TextSecondary,
            )
        }
    }
}
