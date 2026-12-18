package io.github.antemeri.nozcast.ui.components

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.pointsToLocalNetwork
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Android 17 (API 37) : sans cette permission, une appli qui vise l'API 37 ne joint pas le réseau local. */
private const val LOCAL_NETWORK_API = 37

fun Context.localNetworkAllowed() =
    Build.VERSION.SDK_INT < LOCAL_NETWORK_API ||
        checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK) == PackageManager.PERMISSION_GRANTED

/**
 * Au tout premier lancement, demande l'accès au réseau local : sans lui, un serveur chez soi reste
 * injoignable en Wi-Fi. La question n'est posée qu'une fois ([asked] est gardé dans les réglages) ;
 * si elle est refusée, l'écran d'erreur reprend le relais avec son bouton.
 */
@Composable
fun AskLocalNetworkOnce(asked: Boolean, onAsked: () -> Unit) {
    val context = LocalContext.current
    val request = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    LaunchedEffect(asked) {
        if (asked) return@LaunchedEffect
        onAsked()
        if (!context.localNetworkAllowed()) request.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
    }
}

/**
 * Explique pourquoi la connexion échoue en Wi-Fi alors qu'elle marche en 5G, et propose d'autoriser
 * le réseau local. Ne s'affiche que si l'échec vise une adresse privée et que la permission manque.
 * [onGranted] relance l'action qui avait échoué.
 */
@Composable
fun LocalNetworkHint(detail: String?, onGranted: () -> Unit, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    if (!detail.pointsToLocalNetwork()) return
    var allowed by remember(detail) { mutableStateOf(context.localNetworkAllowed()) }
    if (allowed) return
    // Après un refus, Android ne repose plus la question : il faut passer par les réglages de l'appli.
    var refused by rememberSaveable { mutableStateOf(false) }
    val request = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        allowed = granted
        refused = !granted
        if (granted) onGranted()
    }
    Surface(
        modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.small,
        color = NozcastColors.SurfaceHigh,
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                stringResource(R.string.local_network_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            Text(
                stringResource(if (refused) R.string.local_network_refused else R.string.local_network_body),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            ActionButton(
                stringResource(if (refused) R.string.local_network_open_settings else R.string.local_network_allow),
                onClick = {
                    if (refused) {
                        context.startActivity(
                            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null))
                        )
                    } else {
                        request.launch(Manifest.permission.ACCESS_LOCAL_NETWORK)
                    }
                },
                Modifier.padding(top = 6.dp),
            )
        }
    }
}
