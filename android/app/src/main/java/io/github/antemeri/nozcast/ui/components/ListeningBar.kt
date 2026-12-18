package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Petite barre droite : où en est l'écoute d'un épisode. */
@Composable
fun ListeningBar(progress: Float, modifier: Modifier = Modifier) {
    Box(modifier.height(4.dp).background(NozcastColors.Text.copy(alpha = 0.15f), CircleShape)) {
        Box(
            Modifier
                .fillMaxWidth(progress.coerceIn(0f, 1f))
                .height(4.dp)
                .background(MaterialTheme.colorScheme.primary, CircleShape)
        )
    }
}
