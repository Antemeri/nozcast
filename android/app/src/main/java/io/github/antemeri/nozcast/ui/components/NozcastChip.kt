package io.github.antemeri.nozcast.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/** Puce de filtre (« Tout », « Non écoutés »…). L'état choisi est aussi annoncé par TalkBack. */
@Composable
fun NozcastChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    shape: Shape = MaterialTheme.shapes.small,
    selectedColor: Color = MaterialTheme.colorScheme.primary,
    selectedContentColor: Color = MaterialTheme.colorScheme.onPrimary,
    textStyle: TextStyle = MaterialTheme.typography.labelMedium,
    minHeight: Dp = 34.dp,
    horizontalPadding: Dp = 14.dp,
) {
    val haptics = LocalHapticFeedback.current
    val colors = MaterialTheme.colorScheme
    val container by animateColorAsState(
        targetValue = if (selected) selectedColor else colors.surfaceVariant.copy(alpha = 0.9f),
        animationSpec = tween(durationMillis = 250),
        label = "fond de la puce",
    )
    val content by animateColorAsState(
        targetValue = if (selected) selectedContentColor else colors.onSurface,
        animationSpec = tween(durationMillis = 250),
        label = "texte de la puce",
    )

    Surface(
        selected = selected,
        onClick = {
            haptics.performHapticFeedback(HapticFeedbackType.ContextClick)
            onClick()
        },
        modifier = modifier,
        shape = shape,
        color = container,
        contentColor = content,
    ) {
        // heightIn : une hauteur minimale, plus si la police du système est agrandie.
        Box(
            modifier = Modifier
                .heightIn(min = minHeight)
                .padding(horizontal = horizontalPadding),
            contentAlignment = Alignment.Center,
        ) {
            Text(label, style = textStyle, maxLines = 1)
        }
    }
}

@Preview
@Composable
private fun NozcastChipPreview() {
    NozcastTheme {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            NozcastChip("Tout", selected = true, onClick = {})
            NozcastChip("Téléchargés", selected = false, onClick = {})
        }
    }
}
