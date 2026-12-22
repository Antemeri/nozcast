package io.github.antemeri.nozcast.ui.components

import android.os.PowerManager
import androidx.compose.foundation.layout.Spacer
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.MotionDurationScale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.preferredFrameRate
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay

// Tous les réglages du mouvement. Avec de vraies voix, le bord de la tache se déplace de 14 dp au plus,
// et de 1,4 dp au plus d'une image à l'autre.
internal const val SWELL = 0.03f // la tache grandit de 3 % quand on parle fort
internal const val FRAME_MS = 34 // un peu moins de 30 images par seconde
private const val RISE = FRAME_MS / 150f // gonfle en 150 ms environ
private const val FALL = FRAME_MS / 600f // retombe en 600
private const val REST = 0.01f // un demi-pixel à peine : c'est la forme normale

/** Le son attend une demi-seconde dans le lecteur avant de sortir du téléphone. Le fond attend avec lui. */
internal const val DELAY_MS = 500

/** Souffle du fond, image par image : suit la voix sans jamais partir ni s'arrêter d'un coup. */
internal class Breath {
    private val coming = FloatArray(DELAY_MS / FRAME_MS) // niveaux mesurés, mais pas encore entendus
    private var next = 0
    private var voice = 0f

    /** 0 : forme normale ; 1 : gonflé à fond. */
    var size = 0f
        private set

    /** Avance d'une image vers [level], ou vers le repos s'il est null. Rend faux une fois au repos. */
    fun step(level: Float?): Boolean {
        if (level == null) coming.fill(0f)
        val heard = coming[next]
        coming[next] = level ?: 0f
        next = (next + 1) % coming.size
        voice += (heard - voice) * if (heard > voice) RISE else FALL
        size += (voice - size) * RISE // second passage : sans lui, chaque mot ferait sursauter le fond
        if (level == null && size < REST) {
            voice = 0f
            size = 0f
        }
        return level != null || size > 0f
    }
}

/** [animationScale] vaut 0 quand les animations sont coupées dans les réglages d'Android. */
internal fun mayMove(animationScale: Float, savingPower: Boolean) = animationScale > 0f && !savingPower

/**
 * La tache de couleur du lecteur, qui respire à peine avec la voix. Elle a son calque à elle, dont seule
 * l'échelle change : rien n'est recomposé ni retracé, ni elle, ni ce qui est posé dessus.
 *
 * @param voice niveau de la voix, de 0 à 1 ; null quand le fond doit être au repos.
 */
@Composable
internal fun LivingBackground(tint: Color, voice: (() -> Float)?, modifier: Modifier = Modifier) {
    val breath = remember { Breath() }
    var scale by remember { mutableFloatStateOf(1f) }
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(voice != null, lifecycle) {
        val power = context.getSystemService(PowerManager::class.java)
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            var frame = 0
            var allowed = false
            do {
                // Revu une fois par seconde : l'économie de batterie peut commencer en pleine écoute.
                if (voice != null && frame++ % (1_000 / FRAME_MS) == 0) {
                    allowed = mayMove(coroutineContext[MotionDurationScale]?.scaleFactor ?: 1f, power.isPowerSaveMode)
                }
                val moving = breath.step(voice?.takeIf { allowed }?.invoke())
                scale = 1 + SWELL * breath.size
                delay(FRAME_MS.toLong()) // et non à chaque image de l'écran, qui peut en afficher 120 par seconde
            } while (moving)
        }
    }
    Spacer(
        modifier
            .preferredFrameRate(30f) // Android 15 et plus : l'écran peut ralentir aussi
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
                transformOrigin = TransformOrigin(0.5f, 0f) // le haut de l'écran ne bouge pas
            }
            .organicBackground(OrganicBlob.Player, tint),
    )
}
