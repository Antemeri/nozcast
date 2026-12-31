package io.github.antemeri.nozcast.ui.screens.player

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.data.api.Chapter
import io.github.antemeri.nozcast.ui.components.ChapterRow
import io.github.antemeri.nozcast.ui.components.NozcastSheet
import io.github.antemeri.nozcast.ui.components.currentChapterIndex
import io.github.antemeri.nozcast.ui.theme.NozcastColors

/** Panneau des chapitres ouvert depuis le lecteur plein écran. */
@Composable
fun ChaptersSheet(
    chapters: List<Chapter>,
    positionSeconds: Int,
    onDismiss: () -> Unit,
    onSeek: (Int) -> Unit,
    showChapterImages: Boolean = false,
) {
    val activeIndex = currentChapterIndex(chapters, positionSeconds)
    NozcastSheet(onDismiss) { close ->
        Column(
            Modifier
                .verticalScroll(rememberScrollState())
                .padding(start = 20.dp, top = 18.dp, end = 20.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                stringResource(R.string.episode_chapters),
                Modifier.padding(horizontal = 4.dp).semantics { heading() },
                style = MaterialTheme.typography.titleMedium,
            )
            HorizontalDivider(Modifier.padding(vertical = 10.dp), color = NozcastColors.Divider)
            chapters.forEachIndexed { index, chapter ->
                ChapterRow(
                    chapter = chapter,
                    enabled = true,
                    active = index == activeIndex,
                    showImages = showChapterImages,
                    onPlayAt = { secs -> onSeek(secs); close() },
                )
            }
        }
    }
}
