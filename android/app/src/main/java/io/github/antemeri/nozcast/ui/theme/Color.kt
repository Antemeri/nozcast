package io.github.antemeri.nozcast.ui.theme

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import io.github.antemeri.nozcast.settings.AppTheme

/**
 * Palette Nozcast, reprise de la maquette.
 *
 * Les composants Material utilisent ces couleurs par leur rôle (MaterialTheme.colorScheme).
 * On ne vient les chercher directement ici que pour ce qui n'a pas de rôle Material.
 */
object NozcastColors {
    /**
     * Thème choisi dans les réglages. C'est un état Compose : les couleurs ci-dessous sont
     * calculées à chaque lecture, donc tous les écrans se recomposent quand il change.
     */
    var theme by mutableStateOf(AppTheme.Night)
        internal set

    val Background get() = when (theme) {
        AppTheme.Night -> Color(0xFF080706)
        AppTheme.Black -> Color(0xFF000000)
        AppTheme.Brown -> Color(0xFF12100D)
    }
    val Surface get() = when (theme) {
        AppTheme.Black -> Color(0xFF16120E)
        else -> Color(0xFF1E1914)
    }
    val SurfaceHigh get() = when (theme) {
        AppTheme.Black -> Color(0xFF231D17)
        else -> Color(0xFF2A231C)
    }
    /** Tuiles de l'accueil, entre les deux surfaces. */
    val Tile get() = when (theme) {
        AppTheme.Black -> Color(0xFF1D1813)
        else -> Color(0xFF261F19)
    }

    /** Appelé par [io.github.antemeri.nozcast.ui.theme.NozcastTheme] ; n'écrit que si la valeur change. */
    internal fun applyTheme(value: AppTheme) {
        if (theme != value) theme = value
    }

    val Text = Color(0xFFF5EDE0)
    val TextSecondary = Color(0xFFC4B7A4)
    val TextTertiary = Color(0xFF9E907C)

    val Terracotta = Color(0xFFE58B64)
    val OnTerracotta = Color(0xFF2A140A)

    /** Teinte du haut d'écran. Plus tard, elle viendra de la pochette. */
    val Tint = Color(0xFF5A2E1F)
    /** Version plus sombre de la teinte : accueil et panneaux du lecteur. */
    val TintDeep = Color(0xFF3A2218)
    /** Texte secondaire posé sur la teinte. */
    val OnTintSecondary = Color(0xFFE5CDBD)

    val Sage = Color(0xFFA9BC8E)
    val OnSage = Color(0xFF1C2414)
    val SageContainer = Color(0xFF26301F)
    val OnSageContainer = Color(0xFFC9D8B2)
    /** Compte à rebours : le texte le plus lumineux sur fond sauge. */
    val SageBright = Color(0xFFE2ECD0)

    /** Terracotta plus clair, pour une icône ou un texte posé sur [TintDeep]. */
    val TerracottaLight = Color(0xFFF2B08F)

    /** Bouton d'un interrupteur éteint, poignée d'un panneau. */
    val Handle = Color(0xFF433829)

    /** Séparateur entre deux lignes. */
    val Divider = Text.copy(alpha = 0.1f)

    /** Voile posé sur l'écran derrière un panneau. */
    val Scrim = Color(0xFF0B0907).copy(alpha = 0.72f)

    /** Partie non lue d'une barre de progression. */
    val Track = Text.copy(alpha = 0.28f)
}
