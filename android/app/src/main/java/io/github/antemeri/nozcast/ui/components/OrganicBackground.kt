package io.github.antemeri.nozcast.ui.components

import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.vector.PathParser
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Largeur des écrans de la maquette. La tache est agrandie d'autant sur un écran plus large. */
private const val MOCKUP_WIDTH = 390f

/** Les taches de fond de la maquette : position et tracé, copiés des fichiers HTML. */
enum class OrganicBlob(
    internal val left: Float,
    internal val top: Float,
    internal val pathData: String,
) {
    Home(
        -60f, -120f,
        "M60 40C150-10 330 0 430 50c90 46 100 150 40 210-62 62-170 40-250 90" +
            "C150 394 40 380 10 300-20 220-20 86 60 40Z",
    ),
    Player(
        -80f, -60f,
        "M80 40C190-20 400 0 500 80c80 64 70 200 10 290-58 88-170 110-270 150" +
            "C130 564 30 520 10 420-12 310-30 100 80 40Z",
    ),
    Podcast(
        -100f, -90f,
        "M90 50C200-10 440 0 540 90c76 68 40 180-30 230-74 52-180 40-270 80" +
            "C150 440 40 410 14 320-14 220-10 106 90 50Z",
    ),
}

/**
 * Dessine la grande tache de couleur en haut de l'écran, derrière le contenu.
 *
 * « drawWithCache » garde le tracé en mémoire : il n'est recalculé que si la taille change.
 */
fun Modifier.organicBackground(
    blob: OrganicBlob,
    tint: Color = NozcastColors.Tint,
): Modifier = drawWithCache {
    val path = PathParser().parsePathString(blob.pathData).toPath()
    val unit = size.width / MOCKUP_WIDTH
    onDrawBehind {
        translate(blob.left * unit, blob.top * unit) {
            scale(unit, pivot = Offset.Zero) {
                drawPath(path, tint)
            }
        }
    }
}
