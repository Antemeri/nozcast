package io.github.antemeri.nozcast.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R

// Un fichier par graisse : les polices variables demandent Android 8, l'appli accepte Android 7.
val Figtree = FontFamily(
    Font(R.font.figtree_regular, FontWeight.Normal),
    Font(R.font.figtree_medium, FontWeight.Medium),
    Font(R.font.figtree_semibold, FontWeight.SemiBold),
    Font(R.font.figtree_bold, FontWeight.Bold),
    Font(R.font.figtree_extrabold, FontWeight.ExtraBold),
)

// « sp » : comme dp, mais suit la taille de police choisie dans les réglages du téléphone.
private fun figtree(
    weight: FontWeight,
    size: TextUnit,
    lineHeight: TextUnit,
    letterSpacing: TextUnit = 0.em,
) = TextStyle(
    fontFamily = Figtree,
    fontWeight = weight,
    fontSize = size,
    lineHeight = lineHeight,
    letterSpacing = letterSpacing,
)

/** Tailles relevées dans la maquette, rangées dans les noms prévus par Material. */
val NozcastTypography = Typography(
    // Grands nombres (compte à rebours du minuteur)
    displayLarge = figtree(FontWeight.ExtraBold, 64.sp, 64.sp, (-0.03).em),
    displayMedium = figtree(FontWeight.ExtraBold, 50.sp, 50.sp, (-0.03).em),
    displaySmall = figtree(FontWeight.ExtraBold, 34.sp, 38.sp, (-0.03).em),
    // Titres d'écran
    headlineLarge = figtree(FontWeight.ExtraBold, 30.sp, 32.sp, (-0.02).em),
    headlineMedium = figtree(FontWeight.ExtraBold, 26.sp, 31.sp, (-0.02).em),
    headlineSmall = figtree(FontWeight.ExtraBold, 24.sp, 29.sp, (-0.02).em),
    // Titres de section, puis titres d'épisode
    titleLarge = figtree(FontWeight.ExtraBold, 22.sp, 26.sp, (-0.01).em),
    titleMedium = figtree(FontWeight.ExtraBold, 17.sp, 22.sp),
    titleSmall = figtree(FontWeight.Bold, 15.sp, 20.sp),
    // Texte courant
    bodyLarge = figtree(FontWeight.Normal, 16.sp, 24.sp),
    bodyMedium = figtree(FontWeight.Normal, 14.sp, 20.sp),
    bodySmall = figtree(FontWeight.Normal, 13.sp, 18.sp),
    // Boutons, puces, barre de navigation
    labelLarge = figtree(FontWeight.Bold, 15.sp, 20.sp),
    labelMedium = figtree(FontWeight.SemiBold, 14.sp, 18.sp),
    labelSmall = figtree(FontWeight.Medium, 12.sp, 16.sp),
)

/** Chiffres de largeur fixe : un compte à rebours ne tremble pas à chaque seconde. */
fun TextStyle.tabularNumbers(): TextStyle = copy(fontFeatureSettings = "tnum")
