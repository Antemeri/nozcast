package io.github.antemeri.nozcast.ui.screens.folders

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.coverTag
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

private val FolderColors = listOf(
    Color(0xFF2F463A) to Color(0xFFB1DBC0),
    Color(0xFF8A4630) to Color(0xFFF6C2A3),
    Color(0xFF4A5530) to Color(0xFFD7E2A8),
    Color(0xFF5A3540) to Color(0xFFEDBFC6),
    Color(0xFF6E5220) to Color(0xFFF2CF85),
    Color(0xFF2F4148) to Color(0xFFAFCFD8),
)

@Composable
fun FoldersScreen(
    state: FoldersUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onCreate: (String) -> Unit,
    onOpenFolder: (Long) -> Unit,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    var creating by rememberSaveable { mutableStateOf(false) }

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item(key = "header") {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 12.dp),
                ) {
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        ActionIcon(
                            R.drawable.ic_back,
                            stringResource(R.string.action_back),
                            onBack,
                            Modifier.offset(x = (-12).dp),
                        )
                        TextButton(onClick = { creating = true }) {
                            Text(stringResource(R.string.folders_new))
                        }
                    }
                    Text(
                        stringResource(R.string.folders_title),
                        Modifier.padding(top = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                }
            }
            if (state.error != null) {
                item(key = "error") {
                    val modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp)
                    if (state.folders.isEmpty()) ErrorPanel(state.error, onRefresh, onOpenSettings, modifier)
                    else ErrorBanner(state.error, onRefresh, modifier)
                }
            }
            if (state.loading && state.folders.isEmpty()) {
                item(key = "loading") { LoadingPanel() }
            }
            if (!state.loading && state.error == null && state.folders.isEmpty()) {
                item(key = "empty") {
                    Text(
                        stringResource(R.string.folders_empty),
                        Modifier.padding(horizontal = 18.dp, vertical = 16.dp),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            itemsIndexed(state.folders, key = { _, f -> f.id }) { index, folder ->
                val (bg, fg) = FolderColors[folder.id.mod(FolderColors.size)]
                val corner = PinchedCorner.entries[index % PinchedCorner.entries.size]
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable { onOpenFolder(folder.id) }
                        .padding(horizontal = 18.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    CoverArt(
                        CoverStyle(coverTag(folder.name), bg, fg),
                        bubbleShape(18.dp, 6.dp, corner),
                        tagSize = 20.dp,
                        Modifier.size(56.dp),
                    )
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                        Text(folder.name, style = MaterialTheme.typography.titleMedium)
                        Text(
                            pluralStringResource(R.plurals.folder_podcast_count, folder.podcastCount, folder.podcastCount),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }

    if (creating) {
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
fun FolderNameDialog(
    title: String,
    initial: String,
    confirmLabel: String,
    onConfirm: (String) -> Unit,
    onDismiss: () -> Unit,
) {
    var name by rememberSaveable(initial) { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            OutlinedTextField(
                value = name,
                onValueChange = { if (it.length <= 60) name = it },
                singleLine = true,
                placeholder = { Text(stringResource(R.string.folders_name_hint)) },
            )
        },
        confirmButton = {
            TextButton(onClick = { onConfirm(name) }, enabled = name.trim().isNotEmpty()) {
                Text(confirmLabel)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) }
        },
        containerColor = NozcastColors.SurfaceHigh,
    )
}
