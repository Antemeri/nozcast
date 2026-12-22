package io.github.antemeri.nozcast.ui.screens.podcast

import android.widget.Toast
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Folder
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.NozcastChip
import io.github.antemeri.nozcast.ui.format.sizeText
import io.github.antemeri.nozcast.ui.model.DownloadChoice
import io.github.antemeri.nozcast.ui.model.PodcastDetails
import io.github.antemeri.nozcast.ui.model.PodcastUi
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.screens.episode.Line
import io.github.antemeri.nozcast.ui.screens.folders.FolderNameDialog
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/** Ce que le menu demande au serveur. Réservé aux administrateurs : un membre ne les voit pas. */
class PodcastActions(
    val onMode: (DownloadChoice) -> Unit,
    val onMaxNew: (Int) -> Unit,
    val onCheckEvery: (Int) -> Unit,
    val onKeepLast: (Int) -> Unit,
    val onDeletePlayedOnly: (Boolean) -> Unit,
    val onConfirmDeletion: () -> Unit,
    val onCancelDeletion: () -> Unit,
    val onCheckNow: () -> Unit,
    val onDownloadAll: () -> Unit,
    val onUnsubscribe: () -> Unit,
    val onSubscribe: () -> Unit,
)

/** Intervalles proposés par le serveur, en minutes ; 0 pour le sien. */
private val CheckIntervals = listOf(0, 30, 60, 120, 360, 720, 1440)
private val SkipChoices = listOf(0, 15, 30, 45, 60, 90, 120)

private enum class Page { Menu, Details, Settings, Skip, Folders, Alerts }

/**
 * Panneau ouvert par « ⋯ » sur la page d'un podcast : le flux, la page web, le détail, les
 * préférences personnelles (notifications, saut intro/outro, dossiers), et pour un administrateur les réglages du serveur.
 */
@Composable
fun PodcastMenu(
    podcast: PodcastUi,
    autoDelete: Boolean,
    pendingDeletion: PendingDeletion?,
    actions: PodcastActions?,
    onDismiss: () -> Unit,
    onSaveSkip: ((Int, Int) -> Unit)? = null,
    folders: List<Folder> = emptyList(),
    onToggleFolder: ((Long, Boolean) -> Unit)? = null,
    onCreateFolder: ((String) -> Unit)? = null,
    alert: PodcastAlert? = null,
    onAlert: (PodcastAlert?) -> Unit = {},
) {
    val details = podcast.details ?: return
    val context = LocalContext.current
    val uris = LocalUriHandler.current
    // rememberSaveable : le panneau garde sa page après une rotation.
    var page by rememberSaveable { mutableStateOf(Page.Menu) }
    var confirm by rememberSaveable { mutableStateOf<Confirm?>(null) }
    val open: (String) -> Unit = { url ->
        runCatching { uris.openUri(url) }.onFailure {
            Toast.makeText(context, R.string.podcast_open_failed, Toast.LENGTH_SHORT).show()
        }
    }
    NozcastSheet(onDismiss) { close ->
        when (page) {
            Page.Details -> Details(podcast, details)
            Page.Settings -> if (actions != null) Settings(podcast, autoDelete, actions)
            Page.Skip -> if (onSaveSkip != null) {
                SkipPreferencesPage(
                    podcast = podcast,
                    onSave = { intro, outro -> onSaveSkip(intro, outro); close() },
                )
            }
            Page.Folders -> if (onToggleFolder != null) {
                PodcastFoldersPage(
                    podcastId = podcast.id,
                    folders = folders,
                    onToggle = onToggleFolder,
                    onCreate = onCreateFolder,
                )
            }
            Page.Alerts -> AlertsPage(alert, onChoose = { onAlert(it); close() })
            Page.Menu -> Menu(
                podcast, details, actions, alert,
                onOpenAlerts = { page = Page.Alerts },
                showSkip = onSaveSkip != null,
                showFolders = onToggleFolder != null,
                onOpenSkip = { page = Page.Skip },
                onOpenFolders = { page = Page.Folders },
                onOpenFeed = { open(details.feedUrl); close() },
                onOpenBrowser = { open(details.webUrl); close() },
                onOpenDetails = { page = Page.Details },
                onOpenSettings = { page = Page.Settings },
                onCheckNow = { actions?.onCheckNow?.invoke(); close() },
                onDownloadAll = { confirm = Confirm.DownloadAll },
                onUnsubscribe = { confirm = Confirm.Unsubscribe },
                onSubscribe = { actions?.onSubscribe?.invoke(); close() },
            )
        }
        when (confirm) {
            Confirm.DownloadAll -> ConfirmDialog(
                R.string.podcast_download_all_title,
                // « environ 0 » serait faux : des épisodes peuvent être en file ou en échec sans être comptés.
                (podcast.episodeCount - podcast.downloadedCount).coerceAtLeast(0).let { missing ->
                    if (missing > 0) stringResource(R.string.podcast_download_all_text, missing)
                    else stringResource(R.string.podcast_download_all_text_any)
                },
                R.string.podcast_download_all_confirm,
                onConfirm = { confirm = null; actions?.onDownloadAll?.invoke(); close() },
                onDismiss = { confirm = null },
            )
            Confirm.Unsubscribe -> ConfirmDialog(
                R.string.podcast_unsubscribe_title,
                stringResource(R.string.podcast_unsubscribe_text),
                R.string.podcast_menu_unsubscribe,
                onConfirm = { confirm = null; actions?.onUnsubscribe?.invoke(); close() },
                onDismiss = { confirm = null },
            )
            null -> Unit
        }
        if (pendingDeletion != null && actions != null) {
            DeletionConfirmDialog(pendingDeletion, actions.onConfirmDeletion, actions.onCancelDeletion)
        }
    }
}

@Composable
internal fun DeletionConfirmDialog(
    pending: PendingDeletion,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    val text = if (pending.count != null && pending.bytes != null) {
        pluralStringResource(
            R.plurals.podcast_keep_confirm_text,
            pending.count,
            pending.count,
            sizeText(pending.bytes),
        )
    } else {
        pending.serverMessage.ifBlank { stringResource(R.string.podcast_keep_confirm_fallback) }
    }
    ConfirmDialog(
        title = R.string.podcast_keep_confirm_title,
        text = text,
        confirmLabel = R.string.podcast_keep_confirm_button,
        onConfirm = onConfirm,
        onDismiss = onDismiss,
    )
}

private enum class Confirm { DownloadAll, Unsubscribe }

/** Les gestes qui engagent le serveur demandent une confirmation : un faux appui coûterait cher. */
@Composable
private fun ConfirmDialog(
    title: Int,
    text: String,
    confirmLabel: Int,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(title)) },
        text = { Text(text) },
        confirmButton = { TextButton(onConfirm) { Text(stringResource(confirmLabel)) } },
        dismissButton = { TextButton(onDismiss) { Text(stringResource(R.string.action_cancel)) } },
        containerColor = NozcastColors.SurfaceHigh,
    )
}

@Composable
private fun Menu(
    podcast: PodcastUi,
    details: PodcastDetails,
    actions: PodcastActions?,
    alert: PodcastAlert?,
    onOpenAlerts: () -> Unit,
    showSkip: Boolean,
    showFolders: Boolean,
    onOpenSkip: () -> Unit,
    onOpenFolders: () -> Unit,
    onOpenFeed: () -> Unit,
    onOpenBrowser: () -> Unit,
    onOpenDetails: () -> Unit,
    onOpenSettings: () -> Unit,
    onCheckNow: () -> Unit,
    onDownloadAll: () -> Unit,
    onUnsubscribe: () -> Unit,
    onSubscribe: () -> Unit,
) {
    Column(Modifier.padding(top = 18.dp, bottom = 12.dp)) {
        Text(
            podcast.title,
            Modifier.padding(horizontal = 24.dp).semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        HorizontalDivider(Modifier.padding(vertical = 12.dp), color = NozcastColors.Divider)
        // Sans abonnement, le serveur ne cherche pas ses nouveaux épisodes : il n'y aurait rien à signaler.
        if (!podcast.paused) {
            val title = stringResource(R.string.alerts_title)
            Line(R.drawable.ic_bell, if (alert == null) title else "$title · ${stringResource(alertLabel(alert))}", onOpenAlerts)
        }
        if (showSkip) {
            val skipSummary = if (podcast.skipIntroSeconds > 0 || podcast.skipOutroSeconds > 0) {
                stringResource(R.string.podcast_skip_summary, podcast.skipIntroSeconds, podcast.skipOutroSeconds)
            } else {
                stringResource(R.string.podcast_skip_title)
            }
            Line(R.drawable.ic_skip_forward, skipSummary, onOpenSkip)
        }
        if (showFolders) {
            Line(R.drawable.ic_folder, stringResource(R.string.folders_title), onOpenFolders)
        }
        // Sans adresse de flux (copie gardée par une version plus ancienne), pas de ligne qui ne ferait rien.
        if (details.feedUrl.isNotBlank()) Line(R.drawable.ic_rss, stringResource(R.string.podcast_menu_feed), onOpenFeed)
        Line(R.drawable.ic_open_in_new, stringResource(R.string.podcast_menu_browser), onOpenBrowser)
        Line(R.drawable.ic_info, stringResource(R.string.podcast_menu_details), onOpenDetails)
        if (actions != null) {
            HorizontalDivider(Modifier.padding(vertical = 8.dp), color = NozcastColors.Divider)
            if (podcast.paused) {
                Line(R.drawable.ic_check, stringResource(R.string.podcast_menu_subscribe), onSubscribe)
            } else {
                Line(R.drawable.ic_settings, stringResource(R.string.podcast_menu_settings), onOpenSettings)
                Line(R.drawable.ic_rss, stringResource(R.string.podcast_menu_check), onCheckNow)
                // En streaming, le serveur refuse tout téléchargement : pas de bouton qui échouerait.
                if (podcast.downloadMode != DownloadChoice.Stream) {
                    Line(R.drawable.ic_download, stringResource(R.string.podcast_menu_download_all), onDownloadAll)
                }
                Line(R.drawable.ic_close, stringResource(R.string.podcast_menu_unsubscribe), onUnsubscribe)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Settings(podcast: PodcastUi, autoDelete: Boolean, actions: PodcastActions) {
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(start = 24.dp, top = 18.dp, end = 24.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(
            stringResource(R.string.podcast_settings_title),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        Label(R.string.podcast_mode_label)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            DownloadChoice.entries.forEach { mode ->
                NozcastChip(
                    stringResource(modeLabel(mode)), podcast.downloadMode == mode, onClick = { actions.onMode(mode) },
                )
            }
        }
        Hint(modeHint(podcast.downloadMode))
        if (podcast.downloadMode == DownloadChoice.Auto) {
            Label(R.string.podcast_max_new, Modifier.padding(top = 10.dp))
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                val less = stringResource(R.string.podcast_max_new_less)
                val more = stringResource(R.string.podcast_max_new_more)
                TextButton(
                    { actions.onMaxNew(podcast.maxNewPerCheck - 1) },
                    Modifier.semantics { contentDescription = less },
                    enabled = podcast.maxNewPerCheck > 1,
                ) { Text("−", style = MaterialTheme.typography.titleLarge) }
                Text(podcast.maxNewPerCheck.toString(), style = MaterialTheme.typography.titleMedium)
                TextButton(
                    { actions.onMaxNew(podcast.maxNewPerCheck + 1) },
                    Modifier.semantics { contentDescription = more },
                    enabled = podcast.maxNewPerCheck < PodcastViewModel.MAX_NEW,
                ) { Text("+", style = MaterialTheme.typography.titleLarge) }
            }
            Hint(R.string.podcast_max_new_hint)
            Label(R.string.podcast_keep_last, Modifier.padding(top = 10.dp))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                PodcastViewModel.KEEP_CHOICES.forEach { count ->
                    NozcastChip(
                        keepLabel(count), podcast.keepLast == count, onClick = { actions.onKeepLast(count) },
                    )
                }
            }
            if (podcast.keepLast > 0) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.padding(top = 4.dp),
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(stringResource(R.string.podcast_delete_played_only), style = MaterialTheme.typography.bodyMedium)
                        Hint(R.string.podcast_delete_played_only_hint)
                    }
                    Switch(
                        checked = podcast.deletePlayedOnly,
                        onCheckedChange = actions.onDeletePlayedOnly,
                    )
                }
                Hint(if (autoDelete) R.string.podcast_keep_hint_active else R.string.podcast_keep_hint_inactive)
            } else {
                Hint(R.string.podcast_keep_hint_all)
            }
        }
        Label(R.string.podcast_check_every, Modifier.padding(top = 10.dp))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            CheckIntervals.forEach { minutes ->
                NozcastChip(
                    intervalLabel(minutes), podcast.checkEveryMinutes == minutes, onClick = { actions.onCheckEvery(minutes) },
                )
            }
        }
    }
}

@Composable
private fun keepLabel(count: Int): String = if (count == 0) {
    stringResource(R.string.podcast_keep_all)
} else {
    stringResource(R.string.podcast_keep_count, count)
}

private fun modeLabel(mode: DownloadChoice) = when (mode) {
    DownloadChoice.Auto -> R.string.podcast_mode_auto
    DownloadChoice.Manual -> R.string.podcast_mode_manual
    DownloadChoice.Stream -> R.string.podcast_mode_stream
}

private fun modeHint(mode: DownloadChoice) = when (mode) {
    DownloadChoice.Auto -> R.string.podcast_mode_auto_hint
    DownloadChoice.Manual -> R.string.podcast_mode_manual_hint
    DownloadChoice.Stream -> R.string.podcast_mode_stream_hint
}

@Composable
private fun intervalLabel(minutes: Int): String = when {
    minutes == 0 -> stringResource(R.string.podcast_check_server)
    minutes < 60 -> stringResource(R.string.podcast_check_minutes, minutes)
    else -> stringResource(R.string.podcast_check_hours, minutes / 60)
}

@Composable
private fun Label(text: Int, modifier: Modifier = Modifier) {
    Text(stringResource(text), modifier, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
private fun Hint(text: Int) {
    Text(stringResource(text), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
}

@Composable
private fun Details(podcast: PodcastUi, details: PodcastDetails) {
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(start = 24.dp, top = 18.dp, end = 24.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(
            podcast.title,
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        Fact(stringResource(R.string.podcast_detail_size), sizeText(details.bytes))
        Fact(
            stringResource(R.string.podcast_detail_episodes),
            pluralStringResource(R.plurals.episode_count, podcast.episodeCount, podcast.episodeCount) + " · " +
                stringResource(R.string.podcast_detail_downloaded, podcast.downloadedCount),
        )
        if (details.pendingCount > 0) Fact(stringResource(R.string.podcast_detail_pending), details.pendingCount.toString())
        if (details.failedCount > 0) Fact(stringResource(R.string.podcast_detail_failed), details.failedCount.toString())
        if (details.author.isNotBlank()) Fact(stringResource(R.string.podcast_detail_author), details.author)
        if (details.language.isNotBlank()) Fact(stringResource(R.string.podcast_detail_language), details.language)
        if (details.website.isNotBlank()) Fact(stringResource(R.string.podcast_detail_site), details.website)
        details.lastChecked?.let { Fact(stringResource(R.string.podcast_detail_checked), it) }
        details.lastError?.let { Fact(stringResource(R.string.podcast_detail_error), it, error = true) }
        if (details.feedUrl.isNotBlank()) Fact(stringResource(R.string.podcast_detail_feed), details.feedUrl)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SkipPreferencesPage(
    podcast: PodcastUi,
    onSave: (Int, Int) -> Unit,
) {
    var intro by rememberSaveable(podcast.id) { mutableIntStateOf(podcast.skipIntroSeconds) }
    var outro by rememberSaveable(podcast.id) { mutableIntStateOf(podcast.skipOutroSeconds) }

    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(start = 24.dp, top = 18.dp, end = 24.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(
            stringResource(R.string.podcast_skip_title),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        Hint(R.string.podcast_skip_help)
        Label(R.string.podcast_skip_intro, Modifier.padding(top = 6.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            TextButton({ intro = (intro - 5).coerceAtLeast(0) }, enabled = intro > 0) { Text("−5s") }
            Text("${intro} s", style = MaterialTheme.typography.titleMedium)
            TextButton({ intro = (intro + 5).coerceAtMost(600) }, enabled = intro < 600) { Text("+5s") }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SkipChoices.forEach { secs ->
                NozcastChip(
                    label = if (secs == 0) stringResource(R.string.podcast_skip_off) else "${secs}s",
                    selected = intro == secs,
                    onClick = { intro = secs },
                )
            }
        }
        Label(R.string.podcast_skip_outro, Modifier.padding(top = 8.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            TextButton({ outro = (outro - 5).coerceAtLeast(0) }, enabled = outro > 0) { Text("−5s") }
            Text("${outro} s", style = MaterialTheme.typography.titleMedium)
            TextButton({ outro = (outro + 5).coerceAtMost(600) }, enabled = outro < 600) { Text("+5s") }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SkipChoices.forEach { secs ->
                NozcastChip(
                    label = if (secs == 0) stringResource(R.string.podcast_skip_off) else "${secs}s",
                    selected = outro == secs,
                    onClick = { outro = secs },
                )
            }
        }
        Row(Modifier.fillMaxWidth().padding(top = 8.dp), horizontalArrangement = Arrangement.End) {
            TextButton(onClick = { onSave(intro, outro) }) {
                Text(stringResource(R.string.bookmark_save))
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AlertsPage(alert: PodcastAlert?, onChoose: (PodcastAlert?) -> Unit) {
    Column(
        Modifier.padding(start = 24.dp, top = 18.dp, end = 24.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(
            stringResource(R.string.alerts_title),
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.titleMedium,
        )
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            (listOf(null) + PodcastAlert.entries).forEach { choice ->
                NozcastChip(stringResource(alertLabel(choice)), alert == choice, onClick = { onChoose(choice) })
            }
        }
        Hint(R.string.alerts_podcast_hint)
    }
}

private fun alertLabel(alert: PodcastAlert?) = when (alert) {
    null -> R.string.alerts_podcast_general
    PodcastAlert.Always -> R.string.alerts_podcast_always
    PodcastAlert.Never -> R.string.alerts_podcast_never
}

@Composable
private fun PodcastFoldersPage(
    podcastId: Long,
    folders: List<Folder>,
    onToggle: (Long, Boolean) -> Unit,
    onCreate: ((String) -> Unit)?,
) {
    var creating by rememberSaveable { mutableStateOf(false) }
    Column(
        Modifier.verticalScroll(rememberScrollState()).padding(top = 18.dp, bottom = 18.dp),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 24.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                stringResource(R.string.folders_title),
                Modifier.semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            if (onCreate != null) {
                TextButton(onClick = { creating = true }) {
                    Text(stringResource(R.string.folders_new))
                }
            }
        }
        HorizontalDivider(Modifier.padding(vertical = 8.dp), color = NozcastColors.Divider)
        if (folders.isEmpty()) {
            Text(
                stringResource(R.string.folders_empty),
                Modifier.padding(horizontal = 24.dp, vertical = 12.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            folders.forEach { folder ->
                val checked = podcastId in folder.podcastIds
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable { onToggle(folder.id, checked) }
                        .padding(horizontal = 16.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Checkbox(checked = checked, onCheckedChange = { onToggle(folder.id, checked) })
                    Text(folder.name, style = MaterialTheme.typography.bodyLarge)
                }
            }
        }
    }
    if (creating && onCreate != null) {
        FolderNameDialog(
            title = stringResource(R.string.folders_new),
            initial = "",
            confirmLabel = stringResource(R.string.action_create),
            onConfirm = { name -> creating = false; onCreate(name) },
            onDismiss = { creating = false },
        )
    }
}

@Composable
private fun Fact(label: String, value: String, error: Boolean = false) {
    Column {
        Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(
            value,
            style = MaterialTheme.typography.bodyLarge,
            color = if (error) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
        )
    }
}

@Preview(widthDp = 390)
@Composable
private fun DetailsPreview() {
    val podcast = SampleData.podcast(1)
    NozcastTheme {
        Details(
            podcast,
            PodcastDetails(
                bytes = 3_400_000_000, author = "Radio Phare", language = "fr", website = "https://example.org",
                feedUrl = "https://example.org/feed.xml", webUrl = "https://nozcast.example.com/podcasts/1",
                pendingCount = 2, failedCount = 0, lastChecked = "17 déc. 2026 22:51", lastError = null,
            ),
        )
    }
}
