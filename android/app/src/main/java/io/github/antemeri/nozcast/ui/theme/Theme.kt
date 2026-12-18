package io.github.antemeri.nozcast.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import io.github.antemeri.nozcast.settings.AppTheme

// Material désigne les couleurs par leur rôle : « primary » pour l'accent, « onPrimary »
// pour le texte posé dessus, etc. On branche la palette Nozcast sur ces rôles.
private fun nozcastColorScheme() = darkColorScheme(
    primary = NozcastColors.Terracotta,
    onPrimary = NozcastColors.OnTerracotta,
    primaryContainer = NozcastColors.Tint,
    onPrimaryContainer = NozcastColors.Text,
    inversePrimary = NozcastColors.Tint,
    secondary = NozcastColors.Sage,
    onSecondary = NozcastColors.OnSage,
    secondaryContainer = NozcastColors.SageContainer,
    onSecondaryContainer = NozcastColors.OnSageContainer,
    tertiary = NozcastColors.OnSageContainer,
    onTertiary = NozcastColors.OnSage,
    tertiaryContainer = NozcastColors.TintDeep,
    onTertiaryContainer = NozcastColors.Text,
    background = NozcastColors.Background,
    onBackground = NozcastColors.Text,
    surface = NozcastColors.Surface,
    onSurface = NozcastColors.Text,
    surfaceVariant = NozcastColors.SurfaceHigh,
    onSurfaceVariant = NozcastColors.TextSecondary,
    surfaceTint = NozcastColors.Terracotta,
    inverseSurface = NozcastColors.Text,
    inverseOnSurface = NozcastColors.Background,
    outline = NozcastColors.TextTertiary,
    outlineVariant = NozcastColors.Text.copy(alpha = 0.12f),
    surfaceDim = NozcastColors.Background,
    surfaceBright = NozcastColors.SurfaceHigh,
    surfaceContainerLowest = NozcastColors.Background,
    surfaceContainerLow = NozcastColors.Surface,
    surfaceContainer = NozcastColors.Surface,
    surfaceContainerHigh = NozcastColors.SurfaceHigh,
    surfaceContainerHighest = NozcastColors.SurfaceHigh,
)

/** Thème de l'appli : toujours sombre, sans les couleurs dynamiques d'Android. */
@Composable
fun NozcastTheme(theme: AppTheme = AppTheme.Night, content: @Composable () -> Unit) {
    // Écrit pendant la composition (seulement si différent) pour que la première image soit juste.
    NozcastColors.applyTheme(theme)
    val colorScheme = remember(theme) { nozcastColorScheme() }
    MaterialTheme(
        colorScheme = colorScheme,
        shapes = NozcastShapes,
        typography = NozcastTypography,
        content = content,
    )
}
