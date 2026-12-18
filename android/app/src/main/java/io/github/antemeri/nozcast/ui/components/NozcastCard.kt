package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/** Carte en forme de bulle : un aplat de couleur, sans ombre ni bordure. */
@Composable
fun NozcastCard(
    modifier: Modifier = Modifier,
    color: Color = MaterialTheme.colorScheme.surface,
    shape: Shape = MaterialTheme.shapes.large,
    contentPadding: PaddingValues = PaddingValues(horizontal = 18.dp, vertical = 16.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    Surface(
        modifier = modifier,
        color = color,
        contentColor = MaterialTheme.colorScheme.onSurface,
        shape = shape,
    ) {
        Column(Modifier.padding(contentPadding), content = content)
    }
}

@Preview
@Composable
private fun NozcastCardPreview() {
    NozcastTheme {
        NozcastCard {
            Text("À suivre", style = MaterialTheme.typography.titleMedium)
            Text("Préparer un trail long", style = MaterialTheme.typography.bodyMedium)
        }
    }
}
