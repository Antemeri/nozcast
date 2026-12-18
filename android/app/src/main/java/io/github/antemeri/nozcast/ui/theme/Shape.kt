package io.github.antemeri.nozcast.ui.theme

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Shapes
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp

/** Le coin « pincé » d'une bulle. */
enum class PinchedCorner { BottomStart, BottomEnd, TopEnd, TopStart }

/** Bulle : trois coins ronds et un coin pincé. */
fun bubbleShape(
    radius: Dp,
    pinched: Dp,
    corner: PinchedCorner = PinchedCorner.BottomStart,
) = RoundedCornerShape(
    topStart = if (corner == PinchedCorner.TopStart) pinched else radius,
    topEnd = if (corner == PinchedCorner.TopEnd) pinched else radius,
    bottomEnd = if (corner == PinchedCorner.BottomEnd) pinched else radius,
    bottomStart = if (corner == PinchedCorner.BottomStart) pinched else radius,
)

/**
 * Galet : un rond irrégulier.
 *
 * Chaque coin a un rayon horizontal et un rayon vertical différents, en fraction de la taille,
 * comme `border-radius: 46% 54% 58% 42% / 44% 48% 52% 56%` en CSS. Ordre des valeurs :
 * haut gauche, haut droit, bas droit, bas gauche. RoundedCornerShape ne sait pas le faire,
 * d'où cette forme maison.
 */
class PebbleShape(
    private val horizontal: List<Float>,
    private val vertical: List<Float>,
) : Shape {
    init {
        require(horizontal.size == 4 && vertical.size == 4) { "Un galet a quatre coins" }
    }

    override fun createOutline(
        size: Size,
        layoutDirection: LayoutDirection,
        density: Density,
    ): Outline {
        fun corner(i: Int) = CornerRadius(size.width * horizontal[i], size.height * vertical[i])
        return Outline.Rounded(
            RoundRect(
                left = 0f,
                top = 0f,
                right = size.width,
                bottom = size.height,
                topLeftCornerRadius = corner(0),
                topRightCornerRadius = corner(1),
                bottomRightCornerRadius = corner(2),
                bottomLeftCornerRadius = corner(3),
            )
        )
    }
}

/** Les galets de la maquette. On les alterne pour que deux voisins diffèrent. */
object Pebbles {
    val A = PebbleShape(listOf(.46f, .54f, .58f, .42f), listOf(.44f, .48f, .52f, .56f))
    val B = PebbleShape(listOf(.58f, .42f, .38f, .62f), listOf(.52f, .58f, .42f, .48f))
    val C = PebbleShape(listOf(.40f, .60f, .55f, .45f), listOf(.58f, .42f, .58f, .42f))

    val D = PebbleShape(listOf(.52f, .48f, .64f, .36f), listOf(.40f, .56f, .44f, .60f))

    private val all = listOf(A, B, C, D)
    fun at(index: Int): PebbleShape = all[index.mod(all.size)]
}

val NozcastShapes = Shapes(
    extraSmall = bubbleShape(14.dp, 5.dp),
    small = bubbleShape(17.dp, 6.dp),
    medium = bubbleShape(20.dp, 8.dp),
    large = bubbleShape(28.dp, 10.dp),
    extraLarge = bubbleShape(44.dp, 14.dp),
)
