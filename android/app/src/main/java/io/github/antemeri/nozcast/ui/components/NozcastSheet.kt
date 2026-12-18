package io.github.antemeri.nozcast.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/**
 * Panneau qui glisse depuis le bas. Il se ferme avec le geste de retour, en le tirant vers le bas
 * ou en touchant à côté. [content] reçoit de quoi le fermer en douceur.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NozcastSheet(onDismiss: () -> Unit, content: @Composable ColumnScope.(close: () -> Unit) -> Unit) {
    // Deux positions seulement : fermé ou entièrement ouvert, sans étape à mi-hauteur.
    val sheetState = rememberBottomSheetState(
        initialValue = SheetValue.Hidden,
        enabledValues = setOf(SheetValue.Hidden, SheetValue.Expanded),
    )
    val scope = rememberCoroutineScope()
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        shape = RoundedCornerShape(topStart = 44.dp, topEnd = 30.dp),
        containerColor = MaterialTheme.colorScheme.surface,
        contentColor = MaterialTheme.colorScheme.onSurface,
        scrimColor = NozcastColors.Scrim,
        dragHandle = {
            Box(
                Modifier
                    .padding(top = 12.dp)
                    .size(width = 40.dp, height = 5.dp)
                    .background(NozcastColors.Handle, CircleShape)
            )
        },
    ) {
        // Une coroutine (tâche qui peut attendre) : le panneau finit de descendre avant
        // d'être retiré de l'écran.
        content { scope.launch { sheetState.hide() }.invokeOnCompletion { onDismiss() } }
    }
}
