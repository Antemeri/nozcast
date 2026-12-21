package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.wrapContentSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.lerp
import androidx.compose.ui.util.lerp
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.theme.bubbleShape
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlin.math.PI
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.sin

/** Seuil en dessous duquel relâcher le glissement referme le lecteur vers le mini-lecteur. */
private const val COLLAPSE_THRESHOLD = 0.78f

/** Coup de doigt vers le bas (px/s) qui referme directement, même court. */
private const val COLLAPSE_VELOCITY_PX = 1_100f

/** Ressort d'ouverture fluide façon Apple Music (aucun rebond agressif). */
val PlayerExpandSpring = spring<Float>(
    dampingRatio = 0.88f,
    stiffness = 380f,
)

/** Ressort de fermeture qui vient se poser dans le mini-lecteur sans saut. */
val PlayerCollapseSpring = spring<Float>(
    dampingRatio = 0.92f,
    stiffness = 430f,
)

val PlayerBackCancelSpring = spring<Float>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = Spring.StiffnessMediumLow,
)

/**
 * État continu de la transition morphique entre le mini-lecteur (0f) et le lecteur plein écran (1f).
 *
 * Pilote en temps réel :
 * - les dimensions, la position et l'arrondi du conteneur ;
 * - la trajectoire partagée de la pochette ;
 * - le fondu croisé entre le contenu compact et le lecteur complet ;
 * - le recul subtil de la couche principale en arrière-plan.
 */
@Stable
class PlayerMorphState(initialExpanded: Boolean) {
    val expansion = Animatable(if (initialExpanded) 1f else 0f)
    var isDragging by mutableStateOf(false)
    var dragExpansion by mutableFloatStateOf(if (initialExpanded) 1f else 0f)
    var backProgress by mutableFloatStateOf(0f)
    var pendingCollapseVelocity by mutableFloatStateOf(0f)

    /** Coordonnées mesurées en pixels dans la racine de l'application. */
    var rootSize by mutableStateOf(IntSize.Zero)
    var miniBounds by mutableStateOf<Rect?>(null)
    var miniCoverBounds by mutableStateOf<Rect?>(null)
    var fullCoverBounds by mutableStateOf<Rect?>(null)

    /** Avancement effectif du morphisme : 0f = mini-lecteur posé en bas, 1f = plein écran. */
    val progress: Float
        get() {
            val base = if (isDragging) dragExpansion else expansion.value
            return (base * (1f - 0.16f * backProgress)).coerceIn(0f, 1f)
        }

    val isVisible: Boolean get() = progress > 0.001f
    val isMorphing: Boolean get() = progress > 0.001f && progress < 0.999f

    fun nestedScrollConnection(
        scope: CoroutineScope,
        onCollapse: () -> Unit,
    ): NestedScrollConnection = object : NestedScrollConnection {
        private fun travelPx(): Float {
            val h = rootSize.height.toFloat()
            val miniH = miniBounds?.height ?: 160f
            return (h - miniH).coerceAtLeast(320f)
        }

        // Si on remonte le doigt alors que le lecteur est déjà en train de se replier.
        override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
            if (source != NestedScrollSource.UserInput || !isDragging || available.y >= 0f) return Offset.Zero
            val travel = travelPx()
            val prev = dragExpansion
            val next = (prev - available.y / travel).coerceAtMost(1f)
            dragExpansion = next
            val consumedY = -(next - prev) * travel
            if (next >= 0.999f) {
                isDragging = false
                scope.launch { expansion.snapTo(1f) }
            }
            return Offset(0f, consumedY)
        }

        // La liste est tout en haut et le doigt descend : le lecteur commence à se morpher vers le bas.
        override fun onPostScroll(
            consumed: Offset,
            available: Offset,
            source: NestedScrollSource,
        ): Offset {
            if (source != NestedScrollSource.UserInput || available.y <= 0f) return Offset.Zero
            val travel = travelPx()
            if (!isDragging) {
                isDragging = true
                dragExpansion = expansion.value
            }
            val next = (dragExpansion - available.y / travel).coerceIn(0f, 1f)
            dragExpansion = next
            return Offset(0f, available.y)
        }

        override suspend fun onPreFling(available: Velocity): Velocity {
            if (!isDragging) return Velocity.Zero
            val current = dragExpansion
            val travel = travelPx()
            expansion.snapTo(current)
            isDragging = false
            val close = current < COLLAPSE_THRESHOLD || available.y > COLLAPSE_VELOCITY_PX
            if (close) {
                pendingCollapseVelocity = (-available.y / travel).coerceIn(-6f, 0f)
                onCollapse()
            } else {
                scope.launch { expansion.animateTo(1f, PlayerExpandSpring) }
            }
            return available
        }
    }
}

@Composable
fun rememberPlayerMorphState(initialExpanded: Boolean): PlayerMorphState =
    remember { PlayerMorphState(initialExpanded) }

/**
 * Superposition morphique qui transforme le mini-lecteur en lecteur plein écran (et inversement)
 * en gardant le contenu plein écran à taille fixe pour éviter tout réagencement de texte.
 */
@Composable
fun MorphingPlayerOverlay(
    morph: PlayerMorphState,
    episode: EpisodeUi,
    playing: Boolean,
    onCollapse: () -> Unit,
    scope: CoroutineScope,
    fullContent: @Composable (hideCover: Boolean) -> Unit,
    miniContent: @Composable (hideCover: Boolean) -> Unit,
) {
    val t = morph.progress
    if (t <= 0.001f) return
    val rootW = morph.rootSize.width.toFloat()
    val rootH = morph.rootSize.height.toFloat()
    if (rootW <= 0f || rootH <= 0f) return

    val density = LocalDensity.current
    val miniTint = rememberCoverTint(episode.cover)
    val fullBg = MaterialTheme.colorScheme.background
    val isMorphing = t < 0.999f

    val miniRect = morph.miniBounds ?: with(density) {
        val side = 10.dp.toPx()
        val mh = 62.dp.toPx()
        val bottomGap = 76.dp.toPx()
        Rect(side, rootH - bottomGap - mh, rootW - side, rootH - bottomGap)
    }

    val edgeT = t.pow(1.5f)
    val cardLeft = lerp(miniRect.left, 0f, edgeT)
    val cardRight = lerp(miniRect.right, rootW, edgeT)
    val cardTop = lerp(miniRect.top, 0f, t)
    val cardBottom = lerp(miniRect.bottom, rootH, edgeT)
    val cardX = cardLeft
    val cardY = cardTop
    val cardW = (cardRight - cardLeft).coerceAtLeast(1f)
    val cardH = (cardBottom - cardTop).coerceAtLeast(1f)
    val midArc = sin(t * PI).toFloat()
    val cardShape = bubbleShape(
        radius = lerp(20.dp, 0.dp, t) + 14.dp * midArc,
        pinched = lerp(8.dp, 0.dp, t) + 10.dp * midArc,
    )
    val cardColor = lerp(miniTint, fullBg, (t * 1.45f).coerceIn(0f, 1f))
    val dragConnection = remember(morph, scope, onCollapse) {
        morph.nestedScrollConnection(scope, onCollapse)
    }

    Box(Modifier.fillMaxSize()) {
        // Voile d'assombrissement sur la couche principale, qui absorbe les appuis pendant le morphisme.
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.52f * t))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = {},
                )
        )

        val elevationDp = if (isMorphing) (18f * midArc).dp else 0.dp
        val cardWDp = with(density) { cardW.toDp() }
        val cardHDp = with(density) { cardH.toDp() }
        val rootWDp = with(density) { rootW.toDp() }
        val rootHDp = with(density) { rootH.toDp() }
        val miniHDp = with(density) { miniRect.height.toDp() }

        Box(
            Modifier
                .offset { IntOffset(cardX.roundToInt(), cardY.roundToInt()) }
                .size(cardWDp, cardHDp)
                .shadow(elevation = elevationDp, shape = cardShape, clip = false)
                .clip(cardShape)
                .background(cardColor)
                .nestedScroll(dragConnection),
        ) {
            // 1. Lecteur plein écran : mesuré à sa vraie taille d'écran pour zéro reflow de texte.
            // Il s'efface rapidement dès le milieu du repli pour laisser place au mini-lecteur et éviter
            // tout chevauchement avec la pochette en vol.
            val fullAlpha = ((t - 0.50f) / 0.42f).coerceIn(0f, 1f)
            val fullScale = lerp(0.92f, 1f, t)
            val statusDriftPx = with(density) { 28.dp.toPx() } * (1f - t)
            Box(
                Modifier
                    .wrapContentSize(align = Alignment.TopCenter, unbounded = true)
                    .size(rootWDp, rootHDp)
                    .graphicsLayer {
                        alpha = fullAlpha
                        scaleX = fullScale
                        scaleY = fullScale
                        translationY = -statusDriftPx
                    },
            ) {
                fullContent(isMorphing)
            }

            // 2. Contenu du mini-lecteur : apparaît doucement quand la carte rejoint la barre du bas.
            if (t < 0.52f) {
                val miniAlpha = (1f - t / 0.42f).coerceIn(0f, 1f)
                Box(
                    Modifier
                        .align(Alignment.TopStart)
                        .fillMaxWidth()
                        .height(miniHDp)
                        .graphicsLayer { alpha = miniAlpha },
                ) {
                    miniContent(isMorphing)
                }
            }

            // 3. Pochette partagée qui vole entre le mini-lecteur et le grand lecteur.
            // Si le lecteur est en pause, elle vise directement la taille repliée (88 %) et
            // la désaturation légère (72 %) pour éviter tout saut à l'arrivée.
            if (isMorphing) {
                val startCover = morph.miniCoverBounds ?: with(density) {
                    val pad = 8.dp.toPx()
                    val sz = 46.dp.toPx()
                    val top = miniRect.top + (miniRect.height - sz) / 2f
                    Rect(miniRect.left + pad, top, miniRect.left + pad + sz, top + sz)
                }
                val rawEnd = morph.fullCoverBounds ?: with(density) {
                    val maxW = 420.dp.toPx()
                    val cw = (rootW - 60.dp.toPx()).coerceAtMost(maxW).coerceAtLeast(160f)
                    val ch = cw * (310f / 330f)
                    val left = (rootW - cw) / 2f
                    val top = 112.dp.toPx()
                    Rect(left, top, left + cw, top + ch)
                }
                val endScale = if (playing) 1f else 0.88f
                val endCover = if (endScale < 0.999f) {
                    val hw = rawEnd.width * endScale / 2f
                    val hh = rawEnd.height * endScale / 2f
                    Rect(rawEnd.center.x - hw, rawEnd.center.y - hh, rawEnd.center.x + hw, rawEnd.center.y + hh)
                } else rawEnd
                // La pochette suit une trajectoire lissée à l'intérieur de la carte qui rétrécit.
                val cLeft = lerp(startCover.left, endCover.left, t) - cardX
                val cTop = lerp(startCover.top, endCover.top, t) - cardY
                val cW = lerp(startCover.width, endCover.width, t)
                val cH = lerp(startCover.height, endCover.height, t)
                val coverShape = bubbleShape(
                    radius = lerp(14.dp, 44.dp * endScale, t),
                    pinched = lerp(5.dp, 14.dp * endScale, t),
                )
                val coverTagSize = lerp(16.dp, 112.dp * endScale, t)
                val coverStartPad = lerp(0.dp, 26.dp * endScale, t)
                val coverBottomPad = lerp(0.dp, 20.dp * endScale, t)
                val flySaturation = lerp(1f, if (playing) 1f else 0.72f, t)
                val flyDim = lerp(0f, if (playing) 0f else 0.06f, t)
                CoverArt(
                    cover = episode.cover,
                    shape = coverShape,
                    tagSize = coverTagSize,
                    modifier = Modifier
                        .offset { IntOffset(cLeft.roundToInt(), cTop.roundToInt()) }
                        .size(with(density) { cW.toDp() }, with(density) { cH.toDp() })
                        .shadow((12f * midArc).dp, coverShape, clip = false)
                        .drawWithContent {
                            if (flySaturation < 0.99f) {
                                val paint = Paint().apply {
                                    colorFilter = ColorFilter.colorMatrix(
                                        ColorMatrix().apply { setToSaturation(flySaturation) }
                                    )
                                }
                                drawIntoCanvas { canvas ->
                                    canvas.saveLayer(Rect(0f, 0f, size.width, size.height), paint)
                                    drawContent()
                                    canvas.restore()
                                }
                            } else {
                                drawContent()
                            }
                            if (flyDim > 0.005f) {
                                drawRect(Color.Black.copy(alpha = flyDim))
                            }
                        },
                    tagAlignment = if (t < 0.35f) Alignment.Center else Alignment.BottomStart,
                    tagPadding = PaddingValues(start = coverStartPad, bottom = coverBottomPad),
                    blobs = if (t > 0.30f) CoverBlobs.Two else CoverBlobs.None,
                    title = if (t > 0.72f) episode.podcastTitle else null,
                    large = true,
                )
            }
        }
    }
}
