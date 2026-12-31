package io.github.antemeri.nozcast.ui.screens.settings

import android.text.format.Formatter
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedSecureTextField
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import io.github.antemeri.nozcast.BuildConfig
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.ui.components.LocalNetworkHint
import io.github.antemeri.nozcast.ui.components.TechnicalDetail
import io.github.antemeri.nozcast.settings.AppLanguage
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.AppTheme
import io.github.antemeri.nozcast.settings.UpdateStatus
import io.github.antemeri.nozcast.ui.components.ActionButton
import io.github.antemeri.nozcast.ui.components.ChoiceOption
import io.github.antemeri.nozcast.ui.components.ChoiceRow
import io.github.antemeri.nozcast.ui.components.ChoiceSheet
import io.github.antemeri.nozcast.ui.components.NameAndValue
import io.github.antemeri.nozcast.ui.components.OptionRow
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.TimeField
import io.github.antemeri.nozcast.ui.components.advice
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.components.title
import io.github.antemeri.nozcast.ui.format.sizeText
import io.github.antemeri.nozcast.ui.format.speedText
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.TimerDuration
import io.github.antemeri.nozcast.ui.model.TimerOption
import io.github.antemeri.nozcast.ui.model.TimerUiState
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import kotlinx.coroutines.flow.first

/** Tout ce que l'écran peut demander. Les valeurs par défaut (ne rien faire) servent aux aperçus. */
class SettingsActions(
    val onAddressChange: (String) -> Unit = {},
    val onConnect: () -> Unit = {},
    val onEdit: () -> Unit = {},
    val onCancel: () -> Unit = {},
    val onRetry: () -> Unit = {},
    /** Change un réglage de l'appli : reçoit la fonction qui modifie les réglages actuels. */
    val onChangeApp: ((AppSettings) -> AppSettings) -> Unit = {},
    val onTimerDuration: (TimerDuration) -> Unit = {},
    val onTimerToggle: (TimerOption) -> Unit = {},
    val onTimerFrom: (Int) -> Unit = {},
    val onTimerTo: (Int) -> Unit = {},
    val onOpenPhone: () -> Unit = {},
    val onOpenStats: () -> Unit = {},
    val onScanQr: (String) -> Unit = {},
    val onCheckUpdate: () -> Unit = {},
    val onAutoComplete: (Int) -> Unit = {},
)

/** Les réglages à choix multiples : celui dont le panneau est ouvert. */
private enum class Choice { SkipBack, SkipForward, Speed, AutoComplete, TimerDuration, InboxWindow, Theme, Language }

private val SPEED_CHOICES = listOf(0.8f, 1f, 1.2f, 1.5f, 1.8f, 2f, 2.5f, 3f)

/** D'abord ce qu'on règle souvent. Le serveur est en bas, et passe en tête quand il a besoin de la personne. */
@Composable
fun SettingsScreen(
    state: SettingsUiState,
    app: AppSettings,
    timer: TimerUiState,
    phoneEpisodes: Int,
    phoneBytes: Long,
    contentPadding: PaddingValues,
    token: TextFieldState,
    actions: SettingsActions,
    autoCompletePercent: Int = AccountRepository.DEFAULT_AUTO_COMPLETE,
) {
    // Le temps de lire les réglages, rien : une section montrée trop tôt changerait aussitôt de place.
    if (!state.loaded) return
    val scroll = rememberScrollState()
    // rememberSaveable : le panneau ouvert survit à une rotation.
    var choice by rememberSaveable { mutableStateOf<Choice?>(null) }
    // Une fois en tête, il y reste jusqu'à ce qu'on quitte l'écran : la carte « Connecté » ne disparaît
    // pas sous les yeux de la personne qui vient de se connecter.
    var serverOnTop by rememberSaveable { mutableStateOf(state.serverFirst) }
    LaunchedEffect(state.serverFirst) {
        if (state.serverFirst) {
            // Plus bas dans la page, son arrivée décalerait ce qu'on est en train de toucher.
            snapshotFlow { scroll.value }.first { it == 0 }
            serverOnTop = true
        }
    }
    val details = state.details
    val statusOnTop = serverOnTop && details?.problem != null
    Box(Modifier.fillMaxSize().imePadding()) {
        Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(scroll)
                .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                .statusBarsPadding()
                .padding(contentPadding)
                .padding(horizontal = 18.dp, vertical = 24.dp),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
            // Un seul bloc : l'écart sous le titre s'ouvre avec la section au lieu de surgir d'un coup.
            Column {
                Text(
                    stringResource(R.string.tab_settings),
                    Modifier.semantics { heading() },
                    style = MaterialTheme.typography.headlineMedium,
                )
                AnimatedVisibility(
                    visible = serverOnTop,
                    enter = expandVertically(tween(250)) + fadeIn(tween(250)),
                ) {
                    Column(Modifier.padding(top = 20.dp), verticalArrangement = Arrangement.spacedBy(20.dp)) {
                        ServerSection(state, token, actions)
                        if (details != null && statusOnTop) ServerStatusSection(details)
                    }
                }
            }
            PlaybackSection(app, autoCompletePercent, showAutoComplete = state.host != null, actions, onChoose = { choice = it })
            TimerSection(timer, actions, onChoose = { choice = it })
            AlertsSection(app.alerts) { change -> actions.onChangeApp { it.copy(alerts = change(it.alerts)) } }
            DownloadsSection(app, phoneEpisodes, phoneBytes, actions)
            ModulesSection(app, actions, onChoose = { choice = it })
            AppearanceSection(app, actions, onChoose = { choice = it })
            // Là aussi pendant « Modifier » : la retirer ferait monter le formulaire qui s'ouvre dessous.
            if (state.host != null) {
                Section(R.string.stats_title) {
                    ChoiceRow(
                        title = R.string.stats_open,
                        value = "",
                        subtitle = R.string.stats_subtitle,
                        onClick = actions.onOpenStats,
                    )
                }
            }
            if (!serverOnTop) ServerSection(state, token, actions)
            if (details != null && !statusOnTop) ServerStatusSection(details)
            AboutSection(state.update, actions.onCheckUpdate)
        }
        StatusBarScrim(visible = scroll.canScrollBackward)
    }
    ChoicePanel(choice, app, autoCompletePercent, timer, actions, onDismiss = { choice = null })
}

/** Un titre, puis une carte qui réunit les lignes de la section. */
@Composable
internal fun Section(title: Int, content: @Composable ColumnScope.() -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(
            stringResource(title),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleLarge,
        )
        Surface(shape = MaterialTheme.shapes.large, color = MaterialTheme.colorScheme.surface) {
            Column(Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 8.dp), content = content)
        }
    }
}

// --- Serveur ---

@Composable
private fun ServerSection(state: SettingsUiState, token: TextFieldState, actions: SettingsActions) {
    Section(R.string.settings_server) {
        if (state.showForm) ServerForm(state, token, actions) else ServerSummary(state, actions)
    }
}

/** Serveur enregistré : son nom, l'état de la connexion, et « Modifier ». */
@Composable
private fun ServerSummary(state: SettingsUiState, actions: SettingsActions) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = 6.dp),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Column(Modifier.weight(1f).padding(top = 6.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                state.host.orEmpty(),
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold,
            )
            // Le texte change sans que l'écran bouge : TalkBack l'annonce.
            Column(Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite }) {
                when (val check = state.check) {
                    ServerCheck.Checking -> Text(
                        stringResource(R.string.settings_checking),
                        style = MaterialTheme.typography.bodyMedium,
                        color = NozcastColors.TextSecondary,
                    )
                    is ServerCheck.Ok -> {
                        StatusLine(R.drawable.ic_check, NozcastColors.Sage, stringResource(R.string.settings_connected))
                        Text(
                            pluralStringResource(R.plurals.podcast_count, check.podcasts, check.podcasts) + " · " +
                                pluralStringResource(R.plurals.downloaded_count, check.downloaded, check.downloaded),
                            style = MaterialTheme.typography.bodyMedium,
                            color = NozcastColors.TextSecondary,
                        )
                    }
                    is ServerCheck.Failed -> {
                        // Icône et texte : l'échec ne repose pas sur la seule couleur.
                        StatusLine(R.drawable.ic_close, NozcastColors.TerracottaLight, stringResource(check.error.title))
                        Text(
                            stringResource(check.error.advice),
                            style = MaterialTheme.typography.bodyMedium,
                            color = NozcastColors.TextSecondary,
                        )
                        TechnicalDetail(check.detail)
                        LocalNetworkHint(check.detail, onGranted = actions.onRetry)
                    }
                }
            }
            if (state.check is ServerCheck.Failed) {
                TextButton(onClick = actions.onRetry) { Text(stringResource(R.string.action_retry)) }
            }
        }
        TextButton(onClick = actions.onEdit) { Text(stringResource(R.string.settings_edit)) }
    }
}

/** État du serveur : ses chiffres, et un signe clair quand quelque chose ne va pas. */
@Composable
private fun ServerStatusSection(details: ServerDetails) {
    Section(R.string.settings_server_status) {
        FactRow(R.string.server_version, details.version)
        FactRow(
            R.string.server_podcasts,
            pluralStringResource(R.plurals.podcast_count, details.podcasts, details.podcasts) +
                if (details.paused > 0) " · " + stringResource(R.string.server_paused_count, details.paused) else "",
        )
        FactRow(
            R.string.server_downloaded,
            stringResource(R.string.server_downloaded_value, details.downloaded, details.episodes, sizeText(details.bytes)),
        )
        if (details.pending > 0) FactRow(R.string.server_pending, details.pending.toString())
        if (details.failed > 0) FactRow(R.string.server_failed, details.failed.toString(), warning = true)
        if (details.feedErrors > 0) FactRow(R.string.server_feed_errors, details.feedErrors.toString(), warning = true)
        details.freeBytes?.let { FactRow(R.string.server_free, sizeText(it)) }
        details.problem?.let {
            Column(Modifier.padding(vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                // Icône et texte : le problème ne repose pas sur la seule couleur.
                StatusLine(R.drawable.ic_close, NozcastColors.TerracottaLight, stringResource(R.string.server_problem))
                TechnicalDetail(it)
            }
        }
    }
}

/** Une ligne « nom … valeur », sans action. [warning] colore la valeur et la rend plus visible. */
@Composable
private fun FactRow(label: Int, value: String, warning: Boolean = false) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 44.dp).semantics(mergeDescendants = true) {},
        verticalAlignment = Alignment.CenterVertically,
    ) {
        NameAndValue(
            Modifier.weight(1f).padding(vertical = 4.dp),
            name = {
                Text(
                    stringResource(label),
                    style = MaterialTheme.typography.bodyMedium, color = NozcastColors.TextSecondary,
                )
            },
            value = {
                Text(
                    value,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = if (warning) FontWeight.Bold else FontWeight.Medium,
                    color = if (warning) NozcastColors.TerracottaLight else MaterialTheme.colorScheme.onSurface,
                )
            },
        )
    }
}

@Composable
private fun StatusLine(icon: Int, tint: androidx.compose.ui.graphics.Color, text: String) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Icon(painterResource(icon), contentDescription = null, Modifier.size(16.dp), tint = tint)
        Text(text, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = tint)
    }
}

/** Adresse et jeton : pour une première connexion, ou après « Modifier ». */
@Composable
private fun ServerForm(state: SettingsUiState, token: TextFieldState, actions: SettingsActions) {
    val focus = LocalFocusManager.current
    val qrPrompt = stringResource(R.string.settings_qr_prompt)
    val qrScanner = rememberLauncherForActivityResult(ScanContract()) { scanned ->
        scanned.contents?.let { actions.onScanQr(it) }
    }
    val connect = {
        focus.clearFocus() // ferme le clavier
        actions.onConnect()
    }
    Column(Modifier.padding(vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        OutlinedButton(
            onClick = {
                focus.clearFocus()
                qrScanner.launch(
                    ScanOptions()
                        .setDesiredBarcodeFormats(ScanOptions.QR_CODE)
                        .setBeepEnabled(false)
                        .setOrientationLocked(false)
                        .setPrompt(qrPrompt)
                )
            },
            modifier = Modifier.fillMaxWidth(),
            enabled = !state.testing,
        ) {
            Text(stringResource(R.string.settings_scan_qr))
        }
        val colors = OutlinedTextFieldDefaults.colors(
            unfocusedBorderColor = NozcastColors.TextTertiary,
            disabledBorderColor = NozcastColors.Handle,
        )
        OutlinedTextField(
            value = state.address,
            onValueChange = actions.onAddressChange,
            modifier = Modifier.fillMaxWidth(),
            enabled = !state.testing,
            label = { Text(stringResource(R.string.settings_address)) },
            supportingText = { Text(stringResource(R.string.settings_address_hint)) },
            singleLine = true,
            keyboardOptions = KeyboardOptions(
                autoCorrectEnabled = false,
                keyboardType = KeyboardType.Uri,
                imeAction = ImeAction.Next,
            ),
            shape = MaterialTheme.shapes.small,
            colors = colors,
        )
        // Champ « secret » : texte masqué, et le clavier ne l'apprend pas.
        OutlinedSecureTextField(
            state = token,
            modifier = Modifier.fillMaxWidth(),
            enabled = !state.testing,
            label = { Text(stringResource(R.string.settings_token)) },
            supportingText = {
                Text(
                    stringResource(
                        if (state.tokenSaved) R.string.settings_token_saved_hint
                        else R.string.settings_token_hint
                    )
                )
            },
            keyboardOptions = KeyboardOptions(
                autoCorrectEnabled = false,
                keyboardType = KeyboardType.Password,
                imeAction = ImeAction.Go,
            ),
            onKeyboardAction = { connect() },
            shape = MaterialTheme.shapes.small,
            colors = colors,
        )
        ActionButton(
            stringResource(if (state.testing) R.string.settings_testing else R.string.settings_connect),
            onClick = connect,
            modifier = Modifier.fillMaxWidth(),
            enabled = !state.testing,
        )
        // Annuler n'a de sens que s'il y a une connexion à retrouver.
        if (state.host != null) {
            TextButton(
                onClick = {
                    focus.clearFocus()
                    actions.onCancel()
                },
                Modifier.fillMaxWidth(),
                enabled = !state.testing,
            ) { Text(stringResource(R.string.action_cancel)) }
        }
        state.result?.let { ResultPanel(it, onGranted = connect) }
    }
}

@Composable
private fun ResultPanel(result: TestResult, onGranted: () -> Unit) {
    val success = result is TestResult.Success
    val title: String
    val text: String
    when (result) {
        is TestResult.Success -> {
            title = stringResource(R.string.settings_connected)
            text = pluralStringResource(R.plurals.podcast_count, result.podcasts, result.podcasts) + " · " +
                pluralStringResource(R.plurals.downloaded_count, result.downloaded, result.downloaded)
        }
        is TestResult.Failure -> {
            title = stringResource(result.error.title)
            text = stringResource(result.error.advice)
        }
        TestResult.BadAddress -> {
            title = stringResource(R.string.error_address_title)
            text = stringResource(R.string.settings_address_hint)
        }
        TestResult.MissingToken -> {
            title = stringResource(R.string.error_token_title)
            text = stringResource(R.string.settings_token_hint)
        }
        TestResult.BadQr -> {
            title = stringResource(R.string.error_qr_title)
            text = stringResource(R.string.error_qr_hint)
        }
    }
    Surface(
        Modifier.fillMaxWidth().semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
        shape = MaterialTheme.shapes.small,
        color = if (success) NozcastColors.SageContainer else NozcastColors.TintDeep,
        contentColor = if (success) NozcastColors.OnSageContainer else NozcastColors.Text,
    ) {
        Row(
            Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                painterResource(if (success) R.drawable.ic_check else R.drawable.ic_close),
                contentDescription = null,
                Modifier.size(18.dp),
                tint = if (success) NozcastColors.OnSageContainer else NozcastColors.TerracottaLight,
            )
            Column {
                Text(title, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Bold)
                Text(text, style = MaterialTheme.typography.bodyMedium)
                if (result is TestResult.Failure) {
                    TechnicalDetail(result.detail)
                    LocalNetworkHint(result.detail, onGranted, Modifier.padding(top = 8.dp))
                }
            }
        }
    }
}

// --- Réglages ---

@Composable
private fun PlaybackSection(
    app: AppSettings,
    autoCompletePercent: Int,
    showAutoComplete: Boolean,
    actions: SettingsActions,
    onChoose: (Choice) -> Unit,
) {
    Section(R.string.settings_section_playback) {
        ChoiceRow(
            R.string.settings_skip_back, { onChoose(Choice.SkipBack) },
            value = stringResource(R.string.settings_seconds, app.skipBackSeconds),
        )
        ChoiceRow(
            R.string.settings_skip_forward, { onChoose(Choice.SkipForward) },
            value = stringResource(R.string.settings_seconds, app.skipForwardSeconds),
        )
        ChoiceRow(
            R.string.settings_speed, { onChoose(Choice.Speed) },
            value = speedText(app.defaultSpeed),
            subtitle = R.string.settings_speed_hint,
        )
        if (showAutoComplete) {
            ChoiceRow(
                R.string.settings_auto_complete, { onChoose(Choice.AutoComplete) },
                value = autoCompleteLabel(autoCompletePercent),
                subtitle = R.string.settings_auto_complete_hint,
            )
        }
        OptionRow(R.string.settings_auto_advance, R.string.settings_auto_advance_hint, app.autoAdvance) {
            actions.onChangeApp { it.copy(autoAdvance = !it.autoAdvance) }
        }
        OptionRow(R.string.settings_rewind, R.string.settings_rewind_hint, app.rewindOnResume) {
            actions.onChangeApp { it.copy(rewindOnResume = !it.rewindOnResume) }
        }
    }
}

@Composable
private fun TimerSection(timer: TimerUiState, actions: SettingsActions, onChoose: (Choice) -> Unit) {
    Section(R.string.settings_section_timer) {
        ChoiceRow(
            R.string.timer_duration, { onChoose(Choice.TimerDuration) },
            value = durationLabel(timer.duration),
        )
        val auto = TimerOption.Auto in timer.options
        OptionRow(R.string.timer_auto_title, R.string.timer_auto_subtitle, auto) {
            actions.onTimerToggle(TimerOption.Auto)
        }
        AnimatedVisibility(
            visible = auto,
            enter = expandVertically(tween(250)) + fadeIn(tween(250)),
            exit = shrinkVertically(tween(250)) + fadeOut(tween(200)),
        ) {
            Row(
                Modifier.padding(top = 2.dp, bottom = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                TimeField(
                    R.string.timer_from, timer.fromMinute, actions.onTimerFrom,
                    PinchedCorner.BottomStart, Modifier.weight(1f),
                )
                TimeField(
                    R.string.timer_to, timer.toMinute, actions.onTimerTo,
                    PinchedCorner.BottomEnd, Modifier.weight(1f),
                )
            }
        }
        OptionRow(R.string.timer_shake_title, R.string.timer_shake_subtitle, TimerOption.Shake in timer.options) {
            actions.onTimerToggle(TimerOption.Shake)
        }
        OptionRow(R.string.settings_timer_fade, R.string.settings_timer_fade_hint, TimerOption.Fade in timer.options) {
            actions.onTimerToggle(TimerOption.Fade)
        }
        OptionRow(R.string.timer_rewind_title, R.string.timer_rewind_subtitle, TimerOption.Rewind in timer.options) {
            actions.onTimerToggle(TimerOption.Rewind)
        }
    }
}

@Composable
private fun DownloadsSection(app: AppSettings, episodes: Int, bytes: Long, actions: SettingsActions) {
    Section(R.string.settings_section_downloads) {
        OptionRow(R.string.settings_wifi_only, R.string.settings_wifi_only_hint, app.wifiOnly) {
            actions.onChangeApp { it.copy(wifiOnly = !it.wifiOnly) }
        }
        OptionRow(R.string.settings_remove_after, R.string.settings_remove_after_hint, app.removeAfterListening) {
            actions.onChangeApp { it.copy(removeAfterListening = !it.removeAfterListening) }
        }
        ChoiceRow(
            R.string.settings_phone_usage, actions.onOpenPhone,
            value = if (episodes == 0) {
                stringResource(R.string.settings_phone_usage_empty)
            } else {
                pluralStringResource(R.plurals.episode_count, episodes, episodes) + " · " +
                    Formatter.formatShortFileSize(LocalContext.current, bytes)
            },
        )
    }
}

@Composable
private fun ModulesSection(app: AppSettings, actions: SettingsActions, onChoose: (Choice) -> Unit) {
    Section(R.string.settings_section_modules) {
        OptionRow(R.string.inbox_title, R.string.settings_module_inbox_hint, app.showInbox) {
            actions.onChangeApp { it.copy(showInbox = !it.showInbox) }
        }
        if (app.showInbox) {
            ChoiceRow(
                R.string.settings_inbox_window,
                onClick = { onChoose(Choice.InboxWindow) },
                value = inboxWindowLabel(app.inboxDays),
            )
        }
        OptionRow(R.string.folders_title, R.string.settings_module_folders_hint, app.showFolders) {
            actions.onChangeApp { it.copy(showFolders = !it.showFolders) }
        }
        OptionRow(R.string.episode_bookmarks, R.string.settings_module_bookmarks_hint, app.showBookmarks) {
            actions.onChangeApp { it.copy(showBookmarks = !it.showBookmarks) }
        }
        OptionRow(R.string.playlists_title, R.string.settings_module_playlists_hint, app.showPlaylists) {
            actions.onChangeApp { it.copy(showPlaylists = !it.showPlaylists) }
        }
        OptionRow(R.string.history_title, R.string.settings_module_history_hint, app.showHistory) {
            actions.onChangeApp { it.copy(showHistory = !it.showHistory) }
        }
    }
}

@Composable
private fun AppearanceSection(app: AppSettings, actions: SettingsActions, onChoose: (Choice) -> Unit) {
    Section(R.string.settings_section_appearance) {
        ChoiceRow(R.string.settings_theme, { onChoose(Choice.Theme) }, value = themeLabel(app.theme))
        OptionRow(R.string.settings_sound_bar, R.string.settings_sound_bar_hint, app.soundBar) {
            actions.onChangeApp { it.copy(soundBar = !it.soundBar) }
        }
        OptionRow(R.string.settings_cover_tints, R.string.settings_cover_tints_hint, app.coverTints) {
            actions.onChangeApp { it.copy(coverTints = !it.coverTints) }
        }
        OptionRow(R.string.settings_living_player, R.string.settings_living_player_hint, app.livingPlayer) {
            actions.onChangeApp { it.copy(livingPlayer = !it.livingPlayer) }
        }
        OptionRow(R.string.settings_chapter_images, R.string.settings_chapter_images_hint, app.chapterImages) {
            actions.onChangeApp { it.copy(chapterImages = !it.chapterImages) }
        }
        // Android 13+ seulement : en dessous, l'appli suit la langue du téléphone.
        if (AppLanguage.isSupported) {
            val context = LocalContext.current
            ChoiceRow(
                R.string.settings_language, { onChoose(Choice.Language) },
                value = languageLabel(AppLanguage.current(context)),
            )
        }
    }
}

/** Le panneau de choix qui correspond à la ligne touchée, s'il y en a un. */
@Composable
private fun ChoicePanel(
    choice: Choice?,
    app: AppSettings,
    autoCompletePercent: Int,
    timer: TimerUiState,
    actions: SettingsActions,
    onDismiss: () -> Unit,
) {
    when (choice) {
        null -> Unit
        Choice.SkipBack -> ChoiceSheet(
            title = stringResource(R.string.settings_skip_back),
            options = AppSettings.SKIP_BACK_CHOICES.map {
                ChoiceOption(it, stringResource(R.string.settings_seconds, it))
            },
            selected = app.skipBackSeconds,
            onSelect = { seconds -> actions.onChangeApp { it.copy(skipBackSeconds = seconds) } },
            onDismiss = onDismiss,
        )
        Choice.SkipForward -> ChoiceSheet(
            title = stringResource(R.string.settings_skip_forward),
            options = AppSettings.SKIP_FORWARD_CHOICES.map {
                ChoiceOption(it, stringResource(R.string.settings_seconds, it))
            },
            selected = app.skipForwardSeconds,
            onSelect = { seconds -> actions.onChangeApp { it.copy(skipForwardSeconds = seconds) } },
            onDismiss = onDismiss,
        )
        Choice.Speed -> ChoiceSheet(
            title = stringResource(R.string.settings_speed),
            options = SPEED_CHOICES.map { ChoiceOption(it, speedText(it)) },
            selected = app.defaultSpeed,
            onSelect = { speed -> actions.onChangeApp { it.copy(defaultSpeed = speed) } },
            onDismiss = onDismiss,
        )
        Choice.AutoComplete -> ChoiceSheet(
            title = stringResource(R.string.settings_auto_complete),
            options = AccountRepository.AUTO_COMPLETE_CHOICES.map { pct ->
                ChoiceOption(pct, autoCompleteLabel(pct))
            },
            selected = autoCompletePercent,
            onSelect = actions.onAutoComplete,
            onDismiss = onDismiss,
        )
        Choice.TimerDuration -> ChoiceSheet(
            title = stringResource(R.string.timer_duration),
            options = TimerDuration.entries.map { ChoiceOption(it, durationLabel(it)) },
            selected = timer.duration,
            onSelect = actions.onTimerDuration,
            onDismiss = onDismiss,
        )
        Choice.InboxWindow -> ChoiceSheet(
            title = stringResource(R.string.settings_inbox_window),
            options = AppSettings.INBOX_DAYS_CHOICES.map { days ->
                ChoiceOption(days, inboxWindowLabel(days))
            },
            selected = app.inboxDays,
            onSelect = { days -> actions.onChangeApp { it.copy(inboxDays = days) } },
            onDismiss = onDismiss,
        )
        Choice.Theme -> ChoiceSheet(
            title = stringResource(R.string.settings_theme),
            options = AppTheme.entries.map { ChoiceOption(it, themeLabel(it), themeHint(it)) },
            selected = app.theme,
            onSelect = { theme -> actions.onChangeApp { it.copy(theme = theme) } },
            onDismiss = onDismiss,
        )
        Choice.Language -> {
            val context = LocalContext.current
            ChoiceSheet(
                title = stringResource(R.string.settings_language),
                options = AppLanguage.entries.map { ChoiceOption(it, languageLabel(it)) },
                selected = AppLanguage.current(context),
                // Android recrée l'activité dans la nouvelle langue.
                onSelect = { AppLanguage.apply(context, it) },
                onDismiss = onDismiss,
            )
        }
    }
}

@Composable
private fun autoCompleteLabel(percent: Int): String = when (percent) {
    0 -> stringResource(R.string.settings_auto_complete_off)
    95 -> stringResource(R.string.settings_auto_complete_recommended, percent)
    else -> stringResource(R.string.settings_auto_complete_pct, percent)
}

@Composable
private fun inboxWindowLabel(days: Int): String = stringResource(
    when (days) {
        7 -> R.string.inbox_window_7
        14 -> R.string.inbox_window_14
        21 -> R.string.inbox_window_21
        30 -> R.string.inbox_window_30
        90 -> R.string.inbox_window_90
        else -> R.string.inbox_window_all
    }
)

@Composable
private fun durationLabel(duration: TimerDuration): String =
    duration.minutes?.let { stringResource(R.string.duration_minutes, it) }
        ?: stringResource(R.string.timer_end_of_episode)

@Composable
private fun themeLabel(theme: AppTheme): String = stringResource(
    when (theme) {
        AppTheme.Night -> R.string.settings_theme_night
        AppTheme.Black -> R.string.settings_theme_black
        AppTheme.Brown -> R.string.settings_theme_brown
    }
)

@Composable
private fun languageLabel(language: AppLanguage): String = stringResource(
    when (language) {
        AppLanguage.System -> R.string.settings_language_system
        AppLanguage.French -> R.string.settings_language_french
        AppLanguage.English -> R.string.settings_language_english
    }
)

@Composable
private fun themeHint(theme: AppTheme): String = stringResource(
    when (theme) {
        AppTheme.Night -> R.string.settings_theme_night_hint
        AppTheme.Black -> R.string.settings_theme_black_hint
        AppTheme.Brown -> R.string.settings_theme_brown_hint
    }
)

// --- À propos & mises à jour ---

@Composable
private fun AboutSection(update: UpdateStatus, onCheckUpdate: () -> Unit) {
    val browser = LocalUriHandler.current
    Section(R.string.settings_section_about) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            // Décoratif : la version, à côté, suffit à TalkBack.
            Image(painterResource(R.drawable.logo_nozcast), contentDescription = null, Modifier.size(40.dp))
            FactRow(R.string.server_version, BuildConfig.VERSION_NAME)
        }
        when (update) {
            UpdateStatus.Idle -> Unit
            UpdateStatus.Checking -> Text(
                stringResource(R.string.settings_update_checking),
                Modifier.padding(vertical = 4.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = NozcastColors.TextSecondary,
            )
            UpdateStatus.UpToDate -> StatusLine(
                R.drawable.ic_check, NozcastColors.Sage, stringResource(R.string.settings_update_latest),
            )
            is UpdateStatus.Available -> Column(
                Modifier.padding(vertical = 6.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    stringResource(R.string.settings_update_available, update.version),
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Bold,
                    color = NozcastColors.TerracottaLight,
                )
                ActionButton(
                    text = stringResource(R.string.settings_update_download),
                    onClick = {
                        try {
                            browser.openUri(update.url)
                        } catch (_: Exception) {
                        }
                    },
                )
            }
            UpdateStatus.Failed -> Text(
                stringResource(R.string.settings_update_failed),
                Modifier.padding(vertical = 4.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = NozcastColors.TerracottaLight,
            )
        }
        TextButton(
            onClick = onCheckUpdate,
            enabled = update != UpdateStatus.Checking,
        ) {
            Text(stringResource(R.string.settings_update_check))
        }
    }
}

// --- Aperçus ---

@Composable
private fun SettingsPreview(state: SettingsUiState) {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            SettingsScreen(
                state, AppSettings(), SampleData.timer, 6, 412_000_000L,
                PaddingValues(0.dp), TextFieldState(), SettingsActions(),
            )
        }
    }
}

private val ConnectedState = SettingsUiState(
    loaded = true, host = "nozcast.example.com", tokenSaved = true,
    check = ServerCheck.Ok(
        52, 6,
        ServerDetails("1.4.0", 52, 3, 1840, 6, 3_400_000_000L, 12, 2, 1, 212_000_000_000L, null),
    ),
)

@Preview(widthDp = 390, heightDp = 2000)
@Preview(name = "Téléphone couché", widthDp = 852, heightDp = 393)
@Composable
private fun SettingsConnectedPreview() = SettingsPreview(ConnectedState)

@Preview(widthDp = 390, heightDp = 700)
@Composable
private fun SettingsErrorPreview() =
    SettingsPreview(ConnectedState.copy(check = ServerCheck.Failed(LoadError.Unauthorized)))

@Preview(widthDp = 390, heightDp = 900)
@Composable
private fun SettingsServerProblemPreview() = SettingsPreview(
    ConnectedState.copy(
        check = ServerCheck.Ok(52, 6, ConnectedState.details?.copy(problem = "read-only file system")),
    ),
)

/** Le bas de l'écran, que les autres aperçus ne montrent pas : « Modifier » ouvre le formulaire sur place. */
@Preview(widthDp = 390)
@Composable
private fun SettingsFormPreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            Column(Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(20.dp)) {
                ServerSection(
                    ConnectedState.copy(editing = true, result = TestResult.Failure(LoadError.Unreachable)),
                    TextFieldState(), SettingsActions(),
                )
                AboutSection(UpdateStatus.UpToDate, onCheckUpdate = {})
            }
        }
    }
}

@Preview(widthDp = 390, heightDp = 700)
@Composable
private fun SettingsFirstConnectionPreview() = SettingsPreview(SettingsUiState(loaded = true))
