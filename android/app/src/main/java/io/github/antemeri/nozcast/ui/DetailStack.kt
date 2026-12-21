package io.github.antemeri.nozcast.ui

import android.os.Build
import android.os.SystemClock
import android.view.RoundedCorner
import androidx.activity.BackEventCompat
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.semantics.hideFromAccessibility
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.HasDefaultViewModelProviderFactory
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.ViewModelStoreOwner
import androidx.lifecycle.viewmodel.CreationExtras
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.max

/** Pages empilées au-dessus des onglets (sans dépendre des transitions figées de NavHost). */
sealed interface DetailPage {
    data object Phone : DetailPage
    data object History : DetailPage
    data object Inbox : DetailPage
    data object Bookmarks : DetailPage
    data object Folders : DetailPage
    data class FolderDetail(val id: Long) : DetailPage
    data object Explore : DetailPage
    data object Playlists : DetailPage
    data class PlaylistDetail(val id: Long) : DetailPage
    data object Stats : DetailPage
    data class Podcast(val id: Long) : DetailPage
    data class Episode(val id: Long) : DetailPage
}

/** Une occurrence précise dans la pile : deux visites du même podcast ont deux [uid] distincts. */
data class DetailEntry(val uid: Int, val page: DetailPage)

internal interface DetailHostController {
    fun onOpen(entry: DetailEntry)
    fun onPop()
    fun onClear()
}

/** Pile des pages de détail, persistée lors des rotations via [Saver]. */
@Stable
class DetailStackState internal constructor(
    initialEntries: List<DetailEntry> = emptyList(),
    initialNextUid: Int = 1,
) {
    val entries = mutableStateListOf<DetailEntry>().apply { addAll(initialEntries) }
    private var nextUid = initialNextUid
    internal var controller: DetailHostController? = null

    val isNotEmpty: Boolean get() = entries.isNotEmpty()
    val current: DetailPage? get() = entries.lastOrNull()?.page

    /** Empile une page sans dupliquer celle du sommet ni faire de détour si elle est juste dessous. */
    fun open(page: DetailPage) {
        when {
            entries.lastOrNull()?.page == page -> return
            entries.size >= 2 && entries[entries.lastIndex - 1].page == page -> {
                pop()
                return
            }
        }
        val entry = DetailEntry(nextUid++, page)
        val host = controller
        if (host != null) host.onOpen(entry) else entries.add(entry)
    }

    fun pop() {
        if (entries.isEmpty()) return
        val host = controller
        if (host != null) host.onPop() else entries.removeAt(entries.lastIndex)
    }

    fun clear() {
        val host = controller
        if (host != null) host.onClear() else entries.clear()
    }

    companion object {
        val Saver: Saver<DetailStackState, ArrayList<String>> = Saver(
            save = { state ->
                ArrayList(state.entries.map { entry -> encode(entry) })
            },
            restore = { saved ->
                val entries = saved.mapNotNull(::decode)
                val nextUid = (entries.maxOfOrNull { it.uid } ?: 0) + 1
                DetailStackState(entries, nextUid)
            },
        )

        private fun encode(entry: DetailEntry): String = when (val page = entry.page) {
            DetailPage.Phone -> "${entry.uid}:phone"
            DetailPage.History -> "${entry.uid}:history"
            DetailPage.Inbox -> "${entry.uid}:inbox"
            DetailPage.Bookmarks -> "${entry.uid}:bookmarks"
            DetailPage.Folders -> "${entry.uid}:folders"
            is DetailPage.FolderDetail -> "${entry.uid}:folder:${page.id}"
            DetailPage.Explore -> "${entry.uid}:explore"
            DetailPage.Playlists -> "${entry.uid}:playlists"
            is DetailPage.PlaylistDetail -> "${entry.uid}:playlist:${page.id}"
            DetailPage.Stats -> "${entry.uid}:stats"
            is DetailPage.Podcast -> "${entry.uid}:podcast:${page.id}"
            is DetailPage.Episode -> "${entry.uid}:episode:${page.id}"
        }

        private fun decode(raw: String): DetailEntry? {
            val parts = raw.split(':')
            val uid = parts.getOrNull(0)?.toIntOrNull() ?: return null
            val page = when (parts.getOrNull(1)) {
                "phone" -> DetailPage.Phone
                "history" -> DetailPage.History
                "inbox" -> DetailPage.Inbox
                "bookmarks" -> DetailPage.Bookmarks
                "folders" -> DetailPage.Folders
                "folder" -> DetailPage.FolderDetail(parts.getOrNull(2)?.toLongOrNull() ?: return null)
                "explore" -> DetailPage.Explore
                "playlists" -> DetailPage.Playlists
                "playlist" -> DetailPage.PlaylistDetail(parts.getOrNull(2)?.toLongOrNull() ?: return null)
                "stats" -> DetailPage.Stats
                "podcast" -> DetailPage.Podcast(parts.getOrNull(2)?.toLongOrNull() ?: return null)
                "episode" -> DetailPage.Episode(parts.getOrNull(2)?.toLongOrNull() ?: return null)
                else -> return null
            }
            return DetailEntry(uid, page)
        }
    }
}

@Composable
fun rememberDetailStackState(): DetailStackState =
    rememberSaveable(saver = DetailStackState.Saver) { DetailStackState() }

/**
 * Conserve un [ViewModelStore] par entrée tant qu'elle est dans la pile ou en cours de sortie,
 * et survit aux rotations (contrairement à un simple `remember`).
 */
internal class DetailStoresViewModel : ViewModel() {
    private val stores = mutableMapOf<Int, ViewModelStore>()

    fun store(uid: Int): ViewModelStore = stores.getOrPut(uid) { ViewModelStore() }

    fun release(uid: Int) {
        stores.remove(uid)?.clear()
    }

    fun retainOnly(activeUids: Set<Int>) {
        val stale = stores.keys.filter { it !in activeUids }
        stale.forEach(::release)
    }

    private fun releaseAll() {
        stores.values.forEach(ViewModelStore::clear)
        stores.clear()
    }

    override fun onCleared() {
        releaseAll()
    }
}

/**
 * Associe le [ViewModelStore] propre à une entrée aux [CreationExtras] de l'activité parente
 * (notamment `APPLICATION_KEY` dont les fabriques ont besoin pour retrouver `NozcastApplication`).
 */
internal class EntryViewModelStoreOwner(
    override val viewModelStore: ViewModelStore,
    private val parentDefaults: HasDefaultViewModelProviderFactory?,
) : ViewModelStoreOwner, HasDefaultViewModelProviderFactory {
    override val defaultViewModelProviderFactory: ViewModelProvider.Factory
        get() = parentDefaults?.defaultViewModelProviderFactory
            ?: error("Aucune fabrique ViewModel par défaut sur le parent")

    override val defaultViewModelCreationExtras: CreationExtras
        get() = parentDefaults?.defaultViewModelCreationExtras ?: CreationExtras.Empty
}

/** Mesure la vitesse de progression (en unités/seconde) sur la fin du geste retour. */
internal class BackVelocityTracker {
    private data class Sample(val timeMs: Long, val progress: Float)

    private val samples = ArrayDeque<Sample>(MAX_SAMPLES)

    fun record(timeMs: Long, progress: Float) {
        val last = samples.lastOrNull()
        if (last != null) {
            if (timeMs < last.timeMs || timeMs - last.timeMs > RESET_GAP_MS) {
                samples.clear()
            } else if (timeMs == last.timeMs) {
                samples.removeLast()
            }
        }
        if (samples.size == MAX_SAMPLES) samples.removeFirst()
        samples.addLast(Sample(timeMs, progress))
    }

    fun velocity(): Float {
        if (samples.size < 2) return 0f
        val newest = samples.last()
        var anchor = samples[samples.lastIndex - 1]
        // On remonte jusqu'à 80 ms en arrière pour lisser le bruit d'un seul rafraîchissement.
        for (i in samples.lastIndex - 1 downTo 0) {
            val candidate = samples[i]
            if (newest.timeMs - candidate.timeMs > WINDOW_MAX_MS) break
            anchor = candidate
        }
        val dtMs = newest.timeMs - anchor.timeMs
        if (dtMs <= 0L) return 0f
        return ((newest.progress - anchor.progress) / (dtMs / 1000f)).coerceIn(0f, MAX_VELOCITY)
    }

    private companion object {
        const val MAX_SAMPLES = 8
        const val RESET_GAP_MS = 120L
        const val WINDOW_MAX_MS = 80L
        const val MAX_VELOCITY = 10f
    }
}

/** Courbe d'assouplissement utilisée par AOSP/Material 3 pour le geste retour prédictif. */
private val BackGestureEasing = CubicBezierEasing(0.1f, 0.1f, 0f, 1f)

/** Ressorts critiques sans rebond : la validation prolonge la vitesse réelle du pouce. */
private val EnterSpring = spring<Float>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = 650f,
    visibilityThreshold = 0.005f,
)
private val CommitSpring = spring<Float>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = 700f,
    visibilityThreshold = 0.01f,
)
private val CancelSpring = spring<Float>(
    dampingRatio = Spring.DampingRatioNoBouncy,
    stiffness = Spring.StiffnessMediumLow,
)

private const val MAX_SHRINK = 0.10f
private const val SCRIM_MAX_ALPHA = 0.8f
private const val SCRIM_REDUCTION = 0.75f
private const val CORNER_RAMP_PROGRESS = 0.15f
private const val VERTICAL_DAMPING = 0.12f
private const val EXIT_EXTRA_SHIFT = 0.12f
private const val EXIT_EXTRA_SHRINK = 0.04f
private const val ENTER_SHIFT_DIVISOR = 7f
private const val ENTER_FADE_PORTION = 0.4f
private const val ENTER_SCRIM_ALPHA = 0.3f
private const val BUTTON_POP_SCRIM = 0.35f
private const val FALLBACK_CORNER_DP = 28f
private const val MAX_VERTICAL_SHIFT_DP = 32f
private const val SHIFT_MARGIN_DP = 8f

private class ExitingLayer(
    val entry: DetailEntry,
    val scale0: Float,
    val tx0: Float,
    val ty0: Float,
    val corner0: Float,
    val scrim0: Float,
    val direction: Float,
    val anim: Animatable<Float, AnimationVector1D>,
)

private class TransitionJobs {
    var enter: Job? = null
    var cancel: Job? = null
    var exit: Job? = null
}

private class LayerSpec(
    val entry: DetailEntry,
    val scale: Float,
    val tx: Float,
    val ty: Float,
    val cornerPx: Float,
    val alpha: Float,
    val scrimAlpha: Float,
    val blocksPointers: Boolean,
    val accessible: Boolean,
)

/**
 * Affiche la pile de détail au-dessus des onglets et pilote le geste retour en deux temps
 * comme `CrossActivityBackAnimation` : suivi direct sous le doigt, puis ressort à la validation.
 */
@Composable
fun DetailHost(
    state: DetailStackState,
    backEnabled: Boolean,
    modifier: Modifier = Modifier,
    content: @Composable (DetailPage) -> Unit,
) {
    val parentDefaults = LocalViewModelStoreOwner.current as? HasDefaultViewModelProviderFactory
    val stores = viewModel<DetailStoresViewModel>()
    val saveableStateHolder = rememberSaveableStateHolder()
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val screenCornerPx = rememberScreenCornerPx()
    val shiftMarginPx = with(density) { SHIFT_MARGIN_DP.dp.toPx() }
    val maxShiftYPx = with(density) { MAX_VERTICAL_SHIFT_DP.dp.toPx() }

    val windowWidthPx = LocalWindowInfo.current.containerSize.width.toFloat()
    var measuredWidthPx by remember { mutableFloatStateOf(0f) }
    val widthPx = if (measuredWidthPx > 0f) measuredWidthPx else windowWidthPx

    // État du geste retour en cours ou en cours d'annulation.
    var isDragging by remember { mutableStateOf(false) }
    var isCancelling by remember { mutableStateOf(false) }
    var dragProgress by remember { mutableFloatStateOf(0f) }
    var dragTy by remember { mutableFloatStateOf(0f) }
    var swipeDirection by remember { mutableFloatStateOf(1f) }

    // Animation d'entrée de la dernière page empilée.
    var enterAnim by remember { mutableStateOf(Animatable(1f)) }
    var enteringUid by remember { mutableStateOf<Int?>(null) }

    // Page retirée en train de finir sa sortie (toujours rendue au-dessus de la nouvelle page).
    var exiting by remember { mutableStateOf<ExitingLayer?>(null) }

    val jobs = remember { TransitionJobs() }

    fun finishExiting() {
        val layer = exiting ?: return
        exiting = null
        saveableStateHolder.removeState(layer.entry.uid)
        stores.release(layer.entry.uid)
    }

    fun startExit(
        entry: DetailEntry,
        scale0: Float,
        tx0: Float,
        ty0: Float,
        corner0: Float,
        scrim0: Float,
        direction: Float,
        initialVelocity: Float,
    ) {
        jobs.exit?.cancel()
        finishExiting()
        val anim = Animatable(0f)
        val layer = ExitingLayer(entry, scale0, tx0, ty0, corner0, scrim0, direction, anim)
        exiting = layer
        jobs.exit = scope.launch {
            try {
                anim.animateTo(1f, CommitSpring, initialVelocity = initialVelocity)
            } finally {
                if (exiting === layer) finishExiting()
            }
        }
    }

    fun maxShiftXPx() = max(0f, widthPx * 0.05f - shiftMarginPx)

    val hostController = remember(state) {
        object : DetailHostController {
            override fun onOpen(entry: DetailEntry) {
                jobs.cancel?.cancel()
                isCancelling = false
                isDragging = false
                dragProgress = 0f
                dragTy = 0f
                jobs.exit?.cancel()
                finishExiting()
                jobs.enter?.cancel()

                state.entries.add(entry)
                val anim = Animatable(0f)
                enterAnim = anim
                enteringUid = entry.uid
                jobs.enter = scope.launch {
                    try {
                        anim.animateTo(1f, EnterSpring)
                    } finally {
                        if (enterAnim === anim) enteringUid = null
                    }
                }
            }

            override fun onPop() {
                if (state.entries.isEmpty()) return
                jobs.cancel?.cancel()
                isCancelling = false
                isDragging = false
                dragProgress = 0f
                dragTy = 0f
                jobs.enter?.cancel()
                enteringUid = null
                val removed = state.entries.removeAt(state.entries.lastIndex)
                startExit(
                    entry = removed,
                    scale0 = 1f,
                    tx0 = 0f,
                    ty0 = 0f,
                    corner0 = 0f,
                    scrim0 = BUTTON_POP_SCRIM,
                    direction = 1f,
                    initialVelocity = 0f,
                )
            }

            override fun onClear() {
                jobs.cancel?.cancel()
                jobs.enter?.cancel()
                jobs.exit?.cancel()
                isCancelling = false
                isDragging = false
                dragProgress = 0f
                dragTy = 0f
                enteringUid = null
                val toRemove = buildList {
                    state.entries.forEach { add(it.uid) }
                    exiting?.let { add(it.entry.uid) }
                }
                exiting = null
                state.entries.clear()
                toRemove.forEach { uid ->
                    saveableStateHolder.removeState(uid)
                    stores.release(uid)
                }
            }
        }
    }

    DisposableEffect(state, hostController) {
        state.controller = hostController
        onDispose {
            if (state.controller === hostController) state.controller = null
        }
    }

    val activeUids = buildSet {
        state.entries.forEach { add(it.uid) }
        exiting?.let { add(it.entry.uid) }
    }
    LaunchedEffect(activeUids) {
        stores.retainOnly(activeUids)
    }

    // Appelé inconditionnellement comme demandé par PredictiveBackHandler (enabled contrôle l'activation).
    PredictiveBackHandler(enabled = backEnabled && state.isNotEmpty) { progress ->
        val tracker = BackVelocityTracker()
        var started = false
        var hasEvents = false
        var startTouchY = 0f

        jobs.cancel?.cancel()
        isCancelling = false
        jobs.enter?.cancel()
        enteringUid = null
        jobs.exit?.cancel()
        finishExiting()

        try {
            progress.collect { event ->
                // Il faut toujours consommer tout le flux, même si la pile est vide entre deux images.
                if (state.entries.isEmpty()) return@collect
                hasEvents = true
                if (!started) {
                    started = true
                    startTouchY = event.touchY
                }
                isDragging = true
                val clamped = event.progress.coerceIn(0f, 1f)
                dragProgress = BackGestureEasing.transform(clamped)
                swipeDirection = if (event.swipeEdge == BackEventCompat.EDGE_RIGHT) -1f else 1f
                dragTy = ((event.touchY - startTouchY) * VERTICAL_DAMPING).coerceIn(-maxShiftYPx, maxShiftYPx)
                val timeMs = event.frameTimeMillis.takeIf { it > 0L } ?: SystemClock.uptimeMillis()
                tracker.record(timeMs, clamped)
            }
            isDragging = false
            if (state.entries.isNotEmpty()) {
                if (hasEvents) {
                    val p = dragProgress
                    val scale0 = 1f - MAX_SHRINK * p
                    val tx0 = swipeDirection * maxShiftXPx() * p
                    val ty0 = dragTy
                    val corner0 = screenCornerPx * (p / CORNER_RAMP_PROGRESS).coerceIn(0f, 1f)
                    val scrim0 = SCRIM_MAX_ALPHA * (1f - SCRIM_REDUCTION * p)
                    val direction = swipeDirection
                    val velocity = tracker.velocity()
                    val removed = state.entries.removeAt(state.entries.lastIndex)
                    dragProgress = 0f
                    dragTy = 0f
                    startExit(removed, scale0, tx0, ty0, corner0, scrim0, direction, velocity)
                } else {
                    // Retour non prédictif (navigation par boutons).
                    hostController.onPop()
                }
            }
        } catch (cancelled: CancellationException) {
            isDragging = false
            val startProgress = dragProgress
            val startTy = dragTy
            if (startProgress > 0.0005f || abs(startTy) > 0.5f) {
                isCancelling = true
                // Lancer le retour sur un scope vivant : la coroutine du geste vient d'être annulée.
                jobs.cancel = scope.launch {
                    try {
                        if (startProgress > 0.0005f) {
                            animate(startProgress, 0f, animationSpec = CancelSpring) { value, _ ->
                                dragProgress = value
                                dragTy = startTy * (value / startProgress)
                            }
                        } else {
                            animate(startTy, 0f, animationSpec = CancelSpring) { value, _ ->
                                dragTy = value
                            }
                        }
                    } finally {
                        dragProgress = 0f
                        dragTy = 0f
                        isCancelling = false
                    }
                }
            } else {
                dragProgress = 0f
                dragTy = 0f
            }
            throw cancelled
        }
    }

    val top = state.entries.lastOrNull()
    val below = if (state.entries.size >= 2) state.entries[state.entries.lastIndex - 1] else null
    val activeExiting = exiting

    val isEntering = top != null && enteringUid == top.uid && enterAnim.value < 1f
    val showDragTransform = isDragging || isCancelling || dragProgress > 0.0005f

    // Une seule liste indexée par uid évite de démonter une page quand elle passe du dessous au sommet.
    val visibleLayers = buildList(3) {
        if (below != null && (isEntering || showDragTransform)) {
            add(
                LayerSpec(
                    entry = below,
                    scale = 1f,
                    tx = 0f,
                    ty = 0f,
                    cornerPx = 0f,
                    alpha = 1f,
                    scrimAlpha = 0f,
                    blocksPointers = false,
                    accessible = false,
                )
            )
        }
        if (top != null) {
            when {
                showDragTransform -> {
                    val p = dragProgress
                    add(
                        LayerSpec(
                            entry = top,
                            scale = 1f - MAX_SHRINK * p,
                            tx = swipeDirection * maxShiftXPx() * p,
                            ty = dragTy,
                            cornerPx = screenCornerPx * (p / CORNER_RAMP_PROGRESS).coerceIn(0f, 1f),
                            alpha = 1f,
                            scrimAlpha = SCRIM_MAX_ALPHA * (1f - SCRIM_REDUCTION * p),
                            blocksPointers = true,
                            accessible = true,
                        )
                    )
                }
                isEntering -> {
                    val t = enterAnim.value.coerceIn(0f, 1f)
                    add(
                        LayerSpec(
                            entry = top,
                            scale = 1f,
                            tx = widthPx * (1f - t) / ENTER_SHIFT_DIVISOR,
                            ty = 0f,
                            cornerPx = 0f,
                            alpha = (t / ENTER_FADE_PORTION).coerceIn(0f, 1f),
                            scrimAlpha = ENTER_SCRIM_ALPHA * t,
                            blocksPointers = true,
                            accessible = true,
                        )
                    )
                }
                else -> add(
                    LayerSpec(
                        entry = top,
                        scale = 1f,
                        tx = 0f,
                        ty = 0f,
                        cornerPx = 0f,
                        alpha = 1f,
                        scrimAlpha = 0f,
                        blocksPointers = true,
                        accessible = true,
                    )
                )
            }
        }
        if (activeExiting != null) {
            val c = activeExiting.anim.value
            add(
                LayerSpec(
                    entry = activeExiting.entry,
                    scale = (activeExiting.scale0 - EXIT_EXTRA_SHRINK * c).coerceAtLeast(0.8f),
                    tx = activeExiting.tx0 + activeExiting.direction * (widthPx * EXIT_EXTRA_SHIFT) * c,
                    ty = activeExiting.ty0,
                    cornerPx = activeExiting.corner0,
                    alpha = (1f - c).coerceIn(0f, 1f),
                    scrimAlpha = (activeExiting.scrim0 * (1f - c)).coerceIn(0f, 1f),
                    blocksPointers = false,
                    accessible = false,
                )
            )
        }
    }

    if (visibleLayers.isEmpty()) return

    val background = MaterialTheme.colorScheme.background
    Box(
        modifier
            .fillMaxSize()
            .onSizeChanged { measuredWidthPx = it.width.toFloat() },
    ) {
        visibleLayers.forEach { layer ->
            key(layer.entry.uid) {
                if (layer.scrimAlpha > 0f) {
                    Spacer(
                        Modifier
                            .fillMaxSize()
                            .background(Color.Black.copy(alpha = layer.scrimAlpha))
                    )
                }
                val layerModifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        scaleX = layer.scale
                        scaleY = layer.scale
                        translationX = layer.tx
                        translationY = layer.ty
                        alpha = layer.alpha
                        shape = RoundedCornerShape(layer.cornerPx)
                        clip = layer.cornerPx > 0.5f
                    }
                    .background(background)
                    .let { if (layer.blocksPointers) it.pointerInput(Unit) {} else it }
                    .let { if (layer.accessible) it else it.semantics { hideFromAccessibility() } }
                val entryOwner = remember(layer.entry.uid, parentDefaults) {
                    EntryViewModelStoreOwner(stores.store(layer.entry.uid), parentDefaults)
                }
                Box(layerModifier) {
                    CompositionLocalProvider(LocalViewModelStoreOwner provides entryOwner) {
                        saveableStateHolder.SaveableStateProvider(layer.entry.uid) {
                            content(layer.entry.page)
                        }
                    }
                }
            }
        }
    }
}

/** Lit le rayon réel des coins supérieurs de l'écran (API 31+), sinon 28 dp par défaut. */
@Composable
private fun rememberScreenCornerPx(): Float {
    val view = LocalView.current
    val fallback = with(LocalDensity.current) { FALLBACK_CORNER_DP.dp.toPx() }
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return fallback
    val insets = view.rootWindowInsets ?: return fallback
    val topLeft = insets.getRoundedCorner(RoundedCorner.POSITION_TOP_LEFT)?.radius ?: 0
    val topRight = insets.getRoundedCorner(RoundedCorner.POSITION_TOP_RIGHT)?.radius ?: 0
    val radius = max(topLeft, topRight)
    return if (radius > 0) radius.toFloat() else fallback
}
