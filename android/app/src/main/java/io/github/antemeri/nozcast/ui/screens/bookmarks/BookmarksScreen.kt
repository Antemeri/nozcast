package io.github.antemeri.nozcast.ui.screens.bookmarks

import android.content.Intent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Bookmark
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.ErrorBanner
import io.github.antemeri.nozcast.ui.components.ErrorPanel
import io.github.antemeri.nozcast.ui.components.LoadingPanel
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.RefreshBox
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.formatClock
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.bubbleShape

@Composable
fun BookmarksScreen(
    state: BookmarksUiState,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onQueryChange: (String) -> Unit,
    onRefresh: () -> Unit,
    onOpenEpisode: (Long) -> Unit,
    onDelete: (Long) -> Unit,
    onExportMarkdown: (String) -> String,
    onOpenSettings: () -> Unit,
) {
    val listState = rememberLazyListState()
    val context = LocalContext.current
    val headingText = stringResource(R.string.bookmarks_export_heading)

    RefreshBox(refreshing = state.refreshing, onRefresh = onRefresh) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item(key = "header") {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 10.dp),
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
                        if (state.bookmarks.isNotEmpty()) {
                            val exportLabel = stringResource(R.string.bookmarks_export_md)
                            ActionIcon(
                                R.drawable.ic_share,
                                exportLabel,
                                onClick = {
                                    val md = onExportMarkdown(headingText)
                                    val send = Intent(Intent.ACTION_SEND).apply {
                                        type = "text/markdown"
                                        putExtra(Intent.EXTRA_SUBJECT, headingText)
                                        putExtra(Intent.EXTRA_TEXT, md)
                                    }
                                    context.startActivity(
                                        Intent.createChooser(send, exportLabel)
                                    )
                                },
                                tint = NozcastColors.TerracottaLight,
                            )
                        }
                    }
                    Text(
                        stringResource(R.string.episode_bookmarks),
                        Modifier.padding(top = 6.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    OutlinedTextField(
                        value = state.query,
                        onValueChange = onQueryChange,
                        modifier = Modifier.fillMaxWidth().padding(top = 10.dp),
                        singleLine = true,
                        placeholder = { Text(stringResource(R.string.bookmarks_search_hint)) },
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = NozcastColors.TerracottaLight,
                            unfocusedBorderColor = NozcastColors.Divider,
                        ),
                    )
                }
            }
            items(state.bookmarks, key = { it.id }) { bm ->
                BookmarkListRow(
                    bookmark = bm,
                    onClick = { onOpenEpisode(bm.episodeId) },
                    onDelete = { onDelete(bm.id) },
                )
            }
            item(key = "footer") {
                val modifier = Modifier.padding(horizontal = 18.dp, vertical = 16.dp)
                when {
                    state.error != null && state.bookmarks.isEmpty() ->
                        ErrorPanel(state.error, onRefresh, onOpenSettings, modifier)
                    state.error != null -> ErrorBanner(state.error, onRefresh, modifier)
                    state.loading -> LoadingPanel()
                    state.bookmarks.isEmpty() -> Text(
                        stringResource(
                            if (state.query.isNotBlank()) R.string.bookmarks_no_match
                            else R.string.bookmarks_all_empty
                        ),
                        modifier,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

@Composable
private fun BookmarkListRow(
    bookmark: Bookmark,
    onClick: () -> Unit,
    onDelete: () -> Unit,
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 18.dp, vertical = 5.dp)
            .clickable(onClick = onClick),
        shape = bubbleShape(18.dp, 6.dp),
        color = NozcastColors.Surface,
    ) {
        Row(
            Modifier.padding(start = 14.dp, top = 12.dp, end = 6.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Surface(
                shape = bubbleShape(10.dp, 4.dp),
                color = NozcastColors.SageContainer,
            ) {
                Text(
                    formatClock(bookmark.positionSeconds.toInt().coerceAtLeast(0)),
                    Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    style = MaterialTheme.typography.labelMedium,
                    color = NozcastColors.OnSageContainer,
                )
            }
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    bookmark.episodeTitle.ifBlank { "#${bookmark.episodeId}" },
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (bookmark.podcastTitle.isNotBlank()) {
                    Text(
                        bookmark.podcastTitle,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (bookmark.note.isNotBlank()) {
                    Text(
                        bookmark.note,
                        Modifier.padding(top = 2.dp),
                        style = MaterialTheme.typography.bodyMedium,
                    )
                }
            }
            ActionIcon(
                R.drawable.ic_close,
                stringResource(R.string.action_delete_bookmark),
                onDelete,
                tint = NozcastColors.TextSecondary,
            )
        }
    }
}
