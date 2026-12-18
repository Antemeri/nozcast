package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.core.animate
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.Velocity
import kotlinx.coroutines.launch
import kotlin.math.max
import kotlin.math.roundToInt

/** Part de la hauteur au-delà de laquelle relâcher referme l'écran. */
private const val CLOSE_FRACTION = 0.25f

/** Un coup de doigt plus rapide que ça (px/s) referme l'écran, même court. */
private const val CLOSE_VELOCITY = 1_200f

/**
 * Referme l'écran quand on le tire vers le bas : il suit le doigt, puis part s'il a assez glissé,
 * sinon il revient. Marche par-dessus un contenu qui défile : le défilement passe d'abord, et
 * c'est seulement ce qui dépasse, une fois en haut de la liste, qui fait glisser l'écran.
 */
@Composable
fun Modifier.dragToCollapse(onCollapse: () -> Unit): Modifier {
    val scope = rememberCoroutineScope()
    val collapse by rememberUpdatedState(onCollapse)
    var drag by remember { mutableFloatStateOf(0f) }
    var height by remember { mutableFloatStateOf(0f) }

    val connection = remember {
        object : NestedScrollConnection {
            // Le doigt remonte alors que l'écran est déjà tiré : on le remet en place avant de défiler.
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                if (source != NestedScrollSource.UserInput || drag <= 0f || available.y >= 0f) return Offset.Zero
                val used = max(available.y, -drag)
                drag += used
                return Offset(0f, used)
            }

            // La liste est tout en haut et le doigt descend encore : c'est l'écran qui suit.
            override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
                if (source != NestedScrollSource.UserInput || available.y <= 0f) return Offset.Zero
                drag += available.y
                return Offset(0f, available.y)
            }

            override suspend fun onPreFling(available: Velocity): Velocity {
                if (drag <= 0f) return Velocity.Zero
                val close = drag > height * CLOSE_FRACTION || available.y > CLOSE_VELOCITY
                scope.launch {
                    animate(drag, if (close) height else 0f, animationSpec = tween(DRAG_SETTLE_MS)) { value, _ ->
                        drag = value
                    }
                    if (close) collapse()
                }
                return available
            }
        }
    }

    return this
        .onSizeChanged { height = it.height.toFloat() }
        .nestedScroll(connection)
        .offset { IntOffset(0, drag.roundToInt()) }
}

private const val DRAG_SETTLE_MS = 200
