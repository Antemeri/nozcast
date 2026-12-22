package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawOutline
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import coil3.compose.AsyncImage
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PebbleShape
import io.github.antemeri.nozcast.ui.theme.Pebbles

/** Taches décoratives d'une pochette de remplacement. */
enum class CoverBlobs { None, One, Two }

/**
 * Pochette. Les initiales sont dessinées d'abord ; l'image du serveur les recouvre dès qu'elle
 * arrive, et elles restent s'il n'y en a pas. Elle est décorative : TalkBack l'ignore, car le
 * titre est toujours écrit à côté.
 */
@Composable
fun CoverArt(
    cover: CoverStyle,
    shape: Shape,
    tagSize: Dp,
    modifier: Modifier = Modifier,
    tagAlignment: Alignment = Alignment.Center,
    tagPadding: PaddingValues = PaddingValues(0.dp),
    blobs: CoverBlobs = CoverBlobs.None,
    title: String? = null,
    large: Boolean = false,
) {
    Box(
        modifier
            .clip(shape)
            .background(cover.background)
            .drawBehind {
                if (blobs == CoverBlobs.Two) {
                    drawPebble(
                        Pebbles.C,
                        NozcastColors.TintDeep.copy(alpha = 0.5f),
                        topLeft = Offset(size.width * -0.12f, size.height * -0.16f),
                        size = Size(size.width * 0.52f, size.height * 0.48f),
                    )
                }
                if (blobs != CoverBlobs.None) {
                    drawPebble(
                        Pebbles.B,
                        cover.foreground.copy(alpha = 0.2f),
                        topLeft = Offset(size.width * 0.35f, size.height * 0.43f),
                        size = Size(size.width * 0.85f, size.height * 0.79f),
                    )
                }
            }
            .clearAndSetSemantics {},
    ) {
        if (title != null) {
            Text(
                title,
                Modifier.padding(start = 30.dp, top = 26.dp, end = 30.dp),
                color = cover.foreground,
                style = MaterialTheme.typography.titleSmall,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (cover.icon != null) {
            Icon(
                painterResource(cover.icon), contentDescription = null,
                Modifier.align(tagAlignment).padding(tagPadding).size(tagSize * 1.25f), tint = cover.foreground,
            )
        } else {
            // Les initiales font partie du dessin : leur taille ne suit pas la police du système.
            val fontSize = with(LocalDensity.current) { tagSize.toSp() }
            Text(
                cover.tag,
                Modifier.align(tagAlignment).padding(tagPadding),
                color = cover.foreground,
                style = MaterialTheme.typography.displaySmall.copy(
                    fontSize = fontSize,
                    lineHeight = fontSize * 0.95f,
                    letterSpacing = if (tagSize > 30.dp) (-0.04).em else 0.em,
                ),
            )
        }
        // La petite image, souvent déjà en cache, patiente sous la grande.
        listOfNotNull(cover.smallImage, cover.largeImage.takeIf { large }).forEach { image ->
            AsyncImage(
                model = image,
                contentDescription = null,
                modifier = Modifier.matchParentSize(),
                contentScale = ContentScale.Crop,
            )
        }
    }
}

/** Dessine un galet à l'endroit voulu, sans créer d'élément de plus dans l'écran. */
fun DrawScope.drawPebble(shape: PebbleShape, color: Color, topLeft: Offset, size: Size) {
    translate(topLeft.x, topLeft.y) {
        drawOutline(shape.createOutline(size, layoutDirection, this), color)
    }
}

@Preview
@Composable
private fun CoverArtPreview() {
    NozcastTheme {
        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            SampleData.podcasts.take(3).forEach {
                CoverArt(
                    it.cover, MaterialTheme.shapes.large, tagSize = 34.dp, Modifier.size(136.dp),
                    blobs = CoverBlobs.One,
                )
            }
        }
    }
}
