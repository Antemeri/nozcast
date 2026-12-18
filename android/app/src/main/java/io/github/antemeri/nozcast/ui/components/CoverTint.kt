package io.github.antemeri.nozcast.ui.components

import android.content.Context
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.palette.graphics.Palette
import coil3.SingletonImageLoader
import coil3.request.ImageRequest
import coil3.request.allowHardware
import coil3.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import java.util.concurrent.ConcurrentHashMap

/** Aussi lumineux que la teinte par défaut : le texte clair posé dessus reste aussi lisible. */
private const val TINT_LUMINANCE = 0.042f

/** En dessous, la couleur est presque grise et n'a rien à donner. */
private const val MIN_SATURATION = 0.15f

/** Part de terracotta mêlée à chaque teinte : un bleu ou un violet reste chaud et calme. */
private const val WARMTH = 0.18f

/** Faux : toutes les teintes de pochette retombent sur la teinte par défaut (réglage). */
val LocalCoverTints = compositionLocalOf { true }

/** Teintes déjà calculées, par adresse d'image. */
private val knownTints = ConcurrentHashMap<String, Color>()

/**
 * Teinte du haut d'écran tirée de la pochette. La teinte terracotta par défaut s'affiche en
 * attendant, et reste si la pochette est grise.
 */
@Composable
fun rememberCoverTint(cover: CoverStyle): Color {
    if (LocalInspectionMode.current || !LocalCoverTints.current) return NozcastColors.Tint
    val context = LocalContext.current
    val image = cover.smallImage
    // produceState lance le calcul en arrière-plan, et le relance si l'image change.
    val tint by produceState(image?.let(knownTints::get) ?: NozcastColors.Tint, image) {
        value = image?.let { knownTints[it] ?: imageTint(context, it) }
            ?: cover.background.toTint()?.deepTint() // pour que la pochette s'en détache
            ?: NozcastColors.Tint
    }
    return animateColorAsState(tint, tween(350), label = "teinte").value
}

/** Null si l'image ne peut pas être lue. */
private suspend fun imageTint(context: Context, image: String): Color? {
    val request = ImageRequest.Builder(context)
        .data(image)
        .size(128)
        .allowHardware(false) // Palette doit pouvoir lire les pixels
        .build()
    val bitmap = SingletonImageLoader.get(context).execute(request).image?.toBitmap() ?: return null
    return withContext(Dispatchers.Default) {
        val swatches = Palette.from(bitmap).clearFilters().generate().swatches
        // La couleur la plus présente, avec un avantage aux couleurs franches.
        val main = swatches
            .filter { it.hsl[1] >= MIN_SATURATION && it.hsl[2] in 0.08f..0.92f }
            .maxByOrNull { it.population * (0.3f + it.hsl[1]) }
        // Une pochette grise garde la teinte de l'appli.
        val tint = main?.let { Color(it.rgb).toTint() } ?: NozcastColors.Tint
        tint.also { knownTints[image] = it }
    }
}

/** Version sombre et douce de la couleur, dans l'ambiance de l'appli. Null si elle est trop grise. */
fun Color.toTint(): Color? {
    val max = maxOf(red, green, blue)
    val min = minOf(red, green, blue)
    val delta = max - min
    val lightness = (max + min) / 2
    if (delta == 0f) return null
    val saturation = delta / (1 - kotlin.math.abs(2 * lightness - 1))
    if (saturation < MIN_SATURATION) return null
    val hue = 60 * when (max) {
        red -> ((green - blue) / delta).mod(6f)
        green -> (blue - red) / delta + 2
        else -> (red - green) / delta + 4
    }
    // À clarté égale, un jaune paraît bien plus lumineux qu'un bleu : on descend jusqu'au même éclat.
    var dark = 0.27f
    fun at(lightness: Float) = lerp(
        Color.hsl(hue.mod(360f), saturation.coerceIn(0.25f, 0.42f), lightness),
        NozcastColors.Tint, WARMTH,
    )
    while (at(dark).luminance() > TINT_LUMINANCE) dark -= 0.005f
    return at(dark)
}

/** Teinte plus sombre, pour un panneau posé plus bas dans l'écran. */
fun Color.deepTint(): Color = lerp(this, NozcastColors.Background, 0.4f)
