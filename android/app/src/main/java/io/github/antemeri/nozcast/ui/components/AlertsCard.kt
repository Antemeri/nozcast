package io.github.antemeri.nozcast.ui.components

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.settings.AlertScope
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/**
 * De quoi demander la permission d'Android 13, à n'appeler qu'après un geste. La réponse n'est pas attendue : l'appli
 * relit ce qui est permis à chaque retour. Après deux refus, Android ne montre plus rien.
 */
@Composable
fun rememberNotificationRequest(): () -> Unit {
    val context = LocalContext.current
    val request = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    return {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) request.launch(Manifest.permission.POST_NOTIFICATIONS)
    }
}

/** La question de l'accueil. Chaque réponse l'enlève pour de bon : la suite se change dans les réglages. */
@Composable
fun AlertsCard(onChoose: (AlertScope) -> Unit, modifier: Modifier = Modifier) {
    Surface(modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = MaterialTheme.colorScheme.surface) {
        Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                stringResource(R.string.alerts_ask_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                stringResource(R.string.alerts_ask_body),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            FlowRow(
                Modifier.padding(top = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                ActionButton(stringResource(R.string.alerts_scope_favorites), { onChoose(AlertScope.Favorites) })
                ActionButton(stringResource(R.string.alerts_ask_all), { onChoose(AlertScope.Subscriptions) })
                TextButton({ onChoose(AlertScope.None) }) { Text(stringResource(R.string.alerts_ask_no)) }
            }
        }
    }
}

@Preview(widthDp = 390)
@Composable
private fun AlertsCardPreview() {
    NozcastTheme { AlertsCard({}, Modifier.padding(18.dp)) }
}
