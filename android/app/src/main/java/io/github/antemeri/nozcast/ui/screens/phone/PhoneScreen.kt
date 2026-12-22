package io.github.antemeri.nozcast.ui.screens.phone

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.CoverEpisodeRow
import io.github.antemeri.nozcast.ui.components.ActionIcon
import io.github.antemeri.nozcast.ui.components.OrganicBlob
import io.github.antemeri.nozcast.ui.components.StatusBarScrim
import io.github.antemeri.nozcast.ui.components.organicBackground
import io.github.antemeri.nozcast.ui.format.sizeText
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.model.EpisodeUi
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.model.SampleData
import io.github.antemeri.nozcast.ui.model.ShelfUi
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/** « Pochette » des épisodes gardés sur le téléphone, dans l'accueil et la bibliothèque. */
val PhoneCover = CoverStyle("", Color(0xFF2F4148), Color(0xFFAFCFD8), icon = R.drawable.ic_phone)

/** « 3 épisodes · 72 Mo ». */
@Composable
fun phoneFacts(copies: List<PhoneCopy>): String =
    pluralStringResource(R.plurals.episode_count, copies.size, copies.size) + " · " +
        sizeText(copies.sumOf { it.bytes })

/** Épisodes gardés sur le téléphone, lisibles sans aucun réseau. */
@Composable
fun PhoneScreen(
    shelf: ShelfUi,
    contentPadding: PaddingValues,
    onBack: () -> Unit,
    onPlay: (EpisodeUi) -> Unit,
    onOpenEpisode: (EpisodeUi) -> Unit,
    onOpenMenu: (EpisodeUi) -> Unit,
) {
    val listState = rememberLazyListState()
    Box(Modifier.fillMaxSize()) {
        LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = contentPadding) {
            item {
                Column(
                    Modifier
                        .fillMaxWidth()
                        .organicBackground(OrganicBlob.Home, NozcastColors.TintDeep)
                        .statusBarsPadding()
                        .padding(start = 18.dp, top = 16.dp, end = 18.dp, bottom = 12.dp),
                ) {
                    ActionIcon(
                        R.drawable.ic_back, stringResource(R.string.action_back), onBack,
                        Modifier.offset(x = (-12).dp),
                    )
                    Text(
                        stringResource(R.string.phone_title),
                        Modifier.padding(top = 4.dp).semantics { heading() },
                        style = MaterialTheme.typography.headlineMedium,
                    )
                    Text(
                        if (shelf.copies.isEmpty()) stringResource(R.string.phone_empty) else phoneFacts(shelf.copies),
                        Modifier.padding(top = 4.dp),
                        style = MaterialTheme.typography.bodyMedium,
                        color = NozcastColors.OnTintSecondary,
                    )
                }
            }
            itemsIndexed(shelf.copies, key = { _, copy -> copy.episode.id }) { index, copy ->
                // Tout est sur le téléphone ici : on ne marque que ce qui n'y est pas encore.
                CoverEpisodeRow(
                    copy.episode, index, shelf.isQueued(copy.episode.id), copy.takeUnless { it.done },
                    onPlay = { onPlay(copy.episode) },
                    onOpen = { onOpenEpisode(copy.episode) },
                    onMenu = { onOpenMenu(copy.episode) },
                )
            }
        }
        StatusBarScrim(visible = listState.canScrollBackward)
    }
}

@Preview(widthDp = 390, heightDp = 600)
@Composable
private fun PhonePreview() {
    NozcastTheme {
        Surface(color = MaterialTheme.colorScheme.background) {
            PhoneScreen(SampleData.shelf, PaddingValues(0.dp), {}, {}, {}, {})
        }
    }
}
