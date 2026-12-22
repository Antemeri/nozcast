package io.github.antemeri.nozcast.ui.screens.settings

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.LifecycleResumeEffect
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.alerts.alertsBlocked
import io.github.antemeri.nozcast.settings.AlertScope
import io.github.antemeri.nozcast.settings.AlertSettings
import io.github.antemeri.nozcast.settings.wanted
import io.github.antemeri.nozcast.ui.components.ChoiceOption
import io.github.antemeri.nozcast.ui.components.ChoiceRow
import io.github.antemeri.nozcast.ui.components.ChoiceSheet
import io.github.antemeri.nozcast.ui.components.OptionRow
import io.github.antemeri.nozcast.ui.components.TimeField
import io.github.antemeri.nozcast.ui.components.rememberNotificationRequest
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PinchedCorner

private enum class AlertChoice { Scope, Rhythm }

/** Nouveaux épisodes : pour quels podcasts et à quel rythme. Le reste n'apparaît que si quelqu'un attend. */
@Composable
internal fun AlertsSection(alerts: AlertSettings, onChange: ((AlertSettings) -> AlertSettings) -> Unit) {
    val context = LocalContext.current
    val askPermission = rememberNotificationRequest()
    var choice by rememberSaveable { mutableStateOf<AlertChoice?>(null) }
    var blocked by remember { mutableStateOf(context.alertsBlocked()) }
    LifecycleResumeEffect(Unit) {
        blocked = context.alertsBlocked() // au retour des réglages d'Android ou de sa question
        onPauseOrDispose {}
    }
    Section(R.string.alerts_title) {
        ChoiceRow(
            R.string.alerts_episodes, { choice = AlertChoice.Scope },
            value = stringResource(scopeLabel(alerts.scope)),
            subtitle = R.string.alerts_episodes_hint,
        )
        AnimatedVisibility(alerts.wanted) {
            Column {
                if (blocked) {
                    ChoiceRow(R.string.alerts_blocked, context::openNotificationSettings, subtitle = R.string.alerts_blocked_hint)
                }
                ChoiceRow(
                    R.string.alerts_rhythm, { choice = AlertChoice.Rhythm },
                    value = stringResource(rhythmLabel(alerts.daily)),
                )
                if (alerts.daily) {
                    TimeField(
                        R.string.timer_to, alerts.dailyMinute, { time -> onChange { it.copy(dailyMinute = time) } },
                        PinchedCorner.BottomStart, Modifier.fillMaxWidth().padding(top = 2.dp, bottom = 8.dp),
                        title = R.string.alerts_daily_time,
                    )
                } else {
                    OptionRow(R.string.alerts_quiet, R.string.alerts_quiet_hint, alerts.quiet) {
                        onChange { it.copy(quiet = !it.quiet) }
                    }
                }
                AnimatedVisibility(alerts.quiet && !alerts.daily) {
                    Row(Modifier.padding(top = 2.dp, bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        TimeField(
                            R.string.timer_from, alerts.quietFromMinute, { time -> onChange { it.copy(quietFromMinute = time) } },
                            PinchedCorner.BottomStart, Modifier.weight(1f),
                        )
                        TimeField(
                            R.string.timer_to, alerts.quietToMinute, { time -> onChange { it.copy(quietToMinute = time) } },
                            PinchedCorner.BottomEnd, Modifier.weight(1f),
                        )
                    }
                }
            }
        }
    }
    when (choice) {
        null -> Unit
        AlertChoice.Scope -> ChoiceSheet(
            title = stringResource(R.string.alerts_episodes),
            options = AlertScope.entries.map { ChoiceOption(it, stringResource(scopeLabel(it))) },
            selected = alerts.scope ?: AlertScope.None,
            onSelect = { scope ->
                onChange { it.copy(scope = scope) }
                if (scope != AlertScope.None) askPermission()
            },
            onDismiss = { choice = null },
        )
        AlertChoice.Rhythm -> ChoiceSheet(
            title = stringResource(R.string.alerts_rhythm),
            options = listOf(false, true).map { ChoiceOption(it, stringResource(rhythmLabel(it))) },
            selected = alerts.daily,
            onSelect = { daily -> onChange { it.copy(daily = daily) } },
            onDismiss = { choice = null },
        )
    }
}

private fun scopeLabel(scope: AlertScope?) = when (scope) {
    null, AlertScope.None -> R.string.alerts_scope_none
    AlertScope.Favorites -> R.string.alerts_scope_favorites
    AlertScope.Subscriptions -> R.string.alerts_scope_subscriptions
}

private fun rhythmLabel(daily: Boolean) = if (daily) R.string.alerts_daily else R.string.alerts_every_3_hours

/** Android ne repose plus la question après un refus : seule sa page de réglages les rend. */
private fun Context.openNotificationSettings() = startActivity(
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName)
    } else {
        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
    }
)

@Preview(widthDp = 390)
@Composable
private fun AlertsSectionPreview() {
    NozcastTheme {
        Surface {
            Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(20.dp)) {
                AlertsSection(AlertSettings()) {}
                AlertsSection(AlertSettings(AlertScope.Favorites)) {}
                AlertsSection(AlertSettings(AlertScope.Subscriptions, daily = true)) {}
            }
        }
    }
}
