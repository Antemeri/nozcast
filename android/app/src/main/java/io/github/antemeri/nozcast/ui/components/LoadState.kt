package io.github.antemeri.nozcast.ui.components

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

@get:StringRes
val LoadError.title: Int
    get() = when (this) {
        LoadError.NotConfigured -> R.string.error_not_configured_title
        LoadError.Unauthorized -> R.string.error_unauthorized_title
        LoadError.Unreachable -> R.string.error_unreachable_title
        LoadError.DnsFailed -> R.string.error_dns_title
        LoadError.Refused -> R.string.error_refused_title
        LoadError.NoRoute -> R.string.error_no_route_title
        LoadError.Timeout -> R.string.error_timeout_title
        LoadError.Insecure -> R.string.error_insecure_title
        LoadError.Certificate -> R.string.error_certificate_title
        LoadError.NotNozcast -> R.string.error_not_nozcast_title
        LoadError.Server -> R.string.error_server_title
        LoadError.BadFeed -> R.string.error_bad_feed_title
        LoadError.BadRequest -> R.string.error_bad_request_title
        LoadError.Forbidden -> R.string.error_forbidden_title
        LoadError.NotFound -> R.string.error_not_found_title
        LoadError.Conflict -> R.string.error_conflict_title
        LoadError.Keystore -> R.string.error_keystore_title
    }

@get:StringRes
val LoadError.advice: Int
    get() = when (this) {
        LoadError.NotConfigured -> R.string.error_not_configured
        LoadError.Unauthorized -> R.string.error_unauthorized
        LoadError.Unreachable -> R.string.error_unreachable
        LoadError.DnsFailed -> R.string.error_dns
        LoadError.Refused -> R.string.error_refused
        LoadError.NoRoute -> R.string.error_no_route
        LoadError.Timeout -> R.string.error_timeout
        LoadError.Insecure -> R.string.error_insecure
        LoadError.Certificate -> R.string.error_certificate
        LoadError.NotNozcast -> R.string.error_not_nozcast
        LoadError.Server -> R.string.error_server
        LoadError.BadFeed -> R.string.error_bad_feed
        LoadError.BadRequest -> R.string.error_bad_request
        LoadError.Forbidden -> R.string.error_forbidden
        LoadError.NotFound -> R.string.error_not_found
        LoadError.Conflict -> R.string.error_conflict
        LoadError.Keystore -> R.string.error_keystore
    }

/** Réessayer ne sert à rien si c'est l'adresse ou le jeton qu'il faut corriger. */
private val LoadError.needsSettings
    get() = when (this) {
        LoadError.Unreachable, LoadError.Timeout, LoadError.Server, LoadError.BadFeed, LoadError.BadRequest,
        LoadError.Forbidden, LoadError.NotFound, LoadError.Conflict, LoadError.Keystore -> false
        else -> true
    }

@Composable
fun LoadingPanel(modifier: Modifier = Modifier) {
    val label = stringResource(R.string.loading)
    Box(modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) {
        CircularProgressIndicator(
            Modifier.size(36.dp).semantics { contentDescription = label },
            color = MaterialTheme.colorScheme.primary,
            trackColor = NozcastColors.SurfaceHigh,
            strokeWidth = 3.dp,
        )
    }
}

/** Échec sans rien d'autre à montrer : ce qui s'est passé, et quoi faire. */
@Composable
fun ErrorPanel(
    error: LoadError,
    onRetry: () -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
    detail: String? = null,
) {
    Surface(
        modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surface,
    ) {
        Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(error.title), style = MaterialTheme.typography.titleLarge)
            Text(
                stringResource(error.advice),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            TechnicalDetail(detail)
            LocalNetworkHint(detail, onGranted = onRetry, Modifier.padding(top = 8.dp))
            Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                val settings = stringResource(R.string.action_open_settings)
                val retry = stringResource(R.string.action_retry)
                if (error.needsSettings) {
                    ActionButton(settings, onOpenSettings)
                    if (error != LoadError.NotConfigured) TextButton(onRetry) { Text(retry) }
                } else {
                    ActionButton(retry, onRetry)
                    TextButton(onOpenSettings) { Text(settings) }
                }
            }
        }
    }
}

/** Cause technique, en petit : « UnknownHostException », « HTTP 404 »… Utile pour comprendre ou pour la copier. */
@Composable
fun TechnicalDetail(detail: String?, modifier: Modifier = Modifier) {
    if (detail.isNullOrBlank()) return
    Text(
        stringResource(R.string.error_detail, detail),
        modifier,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

/** Échec alors que d'anciennes données sont encore à l'écran : un simple bandeau. */
@Composable
fun ErrorBanner(error: LoadError, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    Surface(
        // liveRegion : TalkBack lit le bandeau dès qu'il apparaît.
        modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
        shape = MaterialTheme.shapes.small,
        color = NozcastColors.SurfaceHigh,
    ) {
        Row(
            Modifier.padding(start = 16.dp, end = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                stringResource(error.title),
                Modifier.weight(1f).padding(vertical = 8.dp),
                style = MaterialTheme.typography.bodyMedium,
            )
            TextButton(onRetry) { Text(stringResource(R.string.action_retry)) }
        }
    }
}

/** Bouton principal avec du texte. */
@Composable
fun ActionButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    Surface(
        onClick = onClick,
        modifier = modifier,
        enabled = enabled,
        shape = MaterialTheme.shapes.medium,
        color = MaterialTheme.colorScheme.primary.copy(alpha = if (enabled) 1f else 0.5f),
        contentColor = MaterialTheme.colorScheme.onPrimary,
    ) {
        Box(
            Modifier.heightIn(min = 48.dp).padding(horizontal = 20.dp, vertical = 8.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(text, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold)
        }
    }
}

@Preview(widthDp = 390)
@Composable
private fun LoadStatePreview() {
    NozcastTheme {
        Surface {
            Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
                ErrorPanel(LoadError.Unreachable, {}, {})
                ErrorPanel(LoadError.Unauthorized, {}, {})
                ErrorBanner(LoadError.Timeout, {})
            }
        }
    }
}
