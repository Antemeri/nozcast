package io.github.antemeri.nozcast.ui.components

import android.os.Build
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.BlurEffect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.inset
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.layer.CompositingStrategy
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.ui.theme.NozcastColors

// Tout ce qui se règle à l'œil est ici. Les hauteurs partent du haut de la zone adoucie.

/** Espace libre au-dessus de la barre du bas, où le contenu commence à fondre. */
val BarFade = 20.dp

/** Haut des icônes des onglets : le flou y est complet. Le mini-lecteur les place plus bas. */
private val IconsTop = BarFade + 7.dp

/** Haut de leurs libellés : plus bas, le voile ne change plus. */
private val LabelsTop = IconsTop + 26.dp

/** Rayon du flou. Plus grand, les textes et les formes fondent davantage. */
private val BlurRadius = 22.dp

/**
 * Clarté maximale du flou. Une pochette blanche ne gêne plus la lecture, et le voile peut rester
 * léger : les autres couleurs se devinent encore.
 */
internal val BlurCeiling = Color(0xFF6E6E6E)

/** Opacité du voile sombre à hauteur des icônes, puis des libellés. */
internal class Veil(val atIcons: Float, val atLabels: Float)

internal val VeilOnBlur = Veil(0.52f, 0.71f)

/** Sans flou, ce qui passe derrière reste net : le voile est bien plus dense. */
internal val VeilAlone = Veil(0.78f, 0.89f)

/**
 * Adoucit le bas du contenu, derrière une barre haute de [barHeight] : un flou qui apparaît peu à
 * peu, puis un voile sombre. Tout se passe au dessin : faire défiler ne recompose rien.
 */
fun Modifier.softenBehindBar(barHeight: () -> Dp): Modifier = drawWithCache {
    // Android 11 et avant ne savent pas flouter. Android 12 peut garder une image figée quand la
    // liste défile, défaut corrigé dans la 12L.
    val canBlur = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S_V2
    val background = NozcastColors.Background
    val veil = if (canBlur) VeilOnBlur else VeilAlone
    val shade = Brush.verticalGradient(
        0f to background.copy(alpha = 0f),
        IconsTop / LabelsTop to background.copy(alpha = veil.atIcons),
        1f to background.copy(alpha = veil.atLabels),
        endY = LabelsTop.toPx(),
    )
    fun DrawScope.drawShade() = inset(0f, size.height - barHeight().toPx(), 0f, 0f) { drawRect(shade) }

    if (!canBlur) return@drawWithCache onDrawWithContent {
        drawContent()
        drawShade()
    }

    val sharp = obtainGraphicsLayer()
    val blurred = obtainGraphicsLayer().apply {
        renderEffect = BlurEffect(BlurRadius.toPx(), BlurRadius.toPx())
        colorFilter = ColorFilter.tint(BlurCeiling, BlendMode.Darken)
    }
    val fading = obtainGraphicsLayer().apply { compositingStrategy = CompositingStrategy.Offscreen }
    // Le flou mélange aussi ce qui est juste au-dessus de la zone : cette marge n'est jamais montrée.
    val margin = BlurRadius.roundToPx()
    val fade = Brush.verticalGradient(
        listOf(Color.Transparent, Color.Black),
        startY = margin.toFloat(),
        endY = margin + IconsTop.toPx(),
    )
    onDrawWithContent {
        sharp.record { this@onDrawWithContent.drawContent() }
        drawLayer(sharp)

        val zone = IntSize(size.width.toInt(), margin + barHeight().roundToPx())
        val top = size.height - zone.height
        blurred.record(zone) {
            drawRect(background) // opaque, même pendant le fondu entre deux onglets
            translate(top = -top) { drawLayer(sharp) }
        }
        fading.record(zone) {
            drawLayer(blurred)
            drawRect(fade, blendMode = BlendMode.DstIn)
        }
        translate(top = top) { drawLayer(fading) }
        drawShade()
    }
}
