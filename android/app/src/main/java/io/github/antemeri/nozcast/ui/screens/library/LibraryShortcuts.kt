package io.github.antemeri.nozcast.ui.screens.library

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.IntrinsicMeasurable
import androidx.compose.ui.layout.IntrinsicMeasureScope
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.Measurable
import androidx.compose.ui.layout.MeasurePolicy
import androidx.compose.ui.layout.MeasureResult
import androidx.compose.ui.layout.MeasureScope
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.components.CoverArt
import io.github.antemeri.nozcast.ui.model.CoverStyle
import io.github.antemeri.nozcast.ui.screens.phone.PhoneCover
import io.github.antemeri.nozcast.ui.theme.PinchedCorner
import io.github.antemeri.nozcast.ui.theme.bubbleShape

/** Une page que la bibliothèque ouvre. [counted] dit en toutes lettres ce que compte le nombre de sa tuile. */
internal enum class Shortcut(
    val title: Int,
    val cover: CoverStyle,
    val corner: PinchedCorner,
    val counted: Int? = null,
) {
    Phone(R.string.phone_title, PhoneCover, PinchedCorner.BottomEnd, R.plurals.episode_count),
    Inbox(
        R.string.inbox_title,
        CoverStyle("", Color(0xFF8A4630), Color(0xFFF6C2A3), icon = R.drawable.ic_inbox), PinchedCorner.TopEnd,
    ),
    Folders(
        R.string.folders_title,
        CoverStyle("", Color(0xFF2F463A), Color(0xFFB1DBC0), icon = R.drawable.ic_folder), PinchedCorner.BottomEnd,
        R.plurals.folders_count,
    ),
    Bookmarks(
        R.string.episode_bookmarks,
        CoverStyle("", Color(0xFF6E5220), Color(0xFFF2CF85), icon = R.drawable.ic_bookmark), PinchedCorner.TopStart,
    ),
    Playlists(
        R.string.playlists_title,
        CoverStyle("", Color(0xFF4A5530), Color(0xFFD7E2A8), icon = R.drawable.ic_queue), PinchedCorner.TopStart,
        R.plurals.playlists_count,
    ),
    History(
        R.string.history_title,
        CoverStyle("", Color(0xFF2F4148), Color(0xFFAFCFD8), icon = R.drawable.ic_history), PinchedCorner.BottomStart,
    ),
}

/** Une tuile : la page qu'elle ouvre, et le nombre à écrire, null s'il est inconnu ou nul. */
internal class ShortcutTile(val shortcut: Shortcut, val count: Int?, val onClick: () -> Unit)

/**
 * Les tuiles de la bibliothèque, dans l'ordre. Un module coupé n'a pas d'action, donc pas de tuile.
 * Le téléphone vient en premier dès qu'il garde un épisode : sans réseau, c'est tout ce qu'on peut écouter.
 */
internal fun libraryShortcuts(
    phoneEpisodes: Int,
    folders: Int,
    playlists: Int,
    onOpenPhone: () -> Unit,
    onOpenInbox: (() -> Unit)? = null,
    onOpenFolders: (() -> Unit)? = null,
    onOpenBookmarks: (() -> Unit)? = null,
    onOpenPlaylists: (() -> Unit)? = null,
    onOpenHistory: (() -> Unit)? = null,
): List<ShortcutTile> {
    fun tile(shortcut: Shortcut, onClick: (() -> Unit)?, count: Int = 0) =
        onClick?.let { ShortcutTile(shortcut, count.takeIf { it > 0 }, it) }
    return listOfNotNull(
        tile(Shortcut.Phone, onOpenPhone.takeIf { phoneEpisodes > 0 }, phoneEpisodes),
        tile(Shortcut.Inbox, onOpenInbox),
        tile(Shortcut.Folders, onOpenFolders, folders),
        tile(Shortcut.Bookmarks, onOpenBookmarks),
        tile(Shortcut.Playlists, onOpenPlaylists, playlists),
        tile(Shortcut.History, onOpenHistory),
    )
}

/**
 * Nombre de tuiles de front : deux sur un téléphone, davantage quand chacune garde la largeur
 * [comfortable]. Aucune n'est moins large que [widest], la place du mot le plus long : avec une très
 * grande police, elles passent l'une sous l'autre. Les rangées sont aussi égales que possible :
 * trois et trois plutôt que quatre et deux.
 */
internal fun shortcutColumns(count: Int, width: Int, gap: Int, comfortable: Int, widest: Int): Int {
    fun fitting(tile: Int) = (width + gap) / (tile + gap)
    val most = fitting(comfortable).coerceIn(2, Shortcut.entries.size).coerceAtMost(maxOf(1, fitting(widest)))
    val rows = (count + most - 1) / most
    return if (rows <= 1) most else (count + rows - 1) / rows
}

/** Largeur laissée au nom : à côté du nombre, ou toute la ligne s'il fallait sinon couper un mot. */
internal fun nameWidth(width: Int, longestWord: Int, count: Int): Int =
    (width - count).takeIf { it >= longestWord } ?: width

/** Les raccourcis en grille, tous visibles d'un coup : ils ne repoussent plus les podcasts hors de l'écran. */
@Composable
internal fun ShortcutGrid(tiles: List<ShortcutTile>, modifier: Modifier = Modifier) =
    Layout({ tiles.forEach { Tile(it) } }, modifier, TileGrid)

/** Des tuiles de même largeur : une dernière rangée incomplète laisse un vide au lieu de s'étirer. */
internal object TileGrid : MeasurePolicy {
    override fun MeasureScope.measure(measurables: List<Measurable>, constraints: Constraints): MeasureResult {
        val gap = 8.dp.roundToPx()
        val columns = shortcutColumns(
            measurables.size, constraints.maxWidth, gap, comfortable = 170.dp.roundToPx(),
            widest = measurables.maxOf { it.minIntrinsicWidth(Constraints.Infinity) },
        )
        val width = (constraints.maxWidth - gap * (columns - 1)) / columns
        // Dans une rangée, toutes les tuiles prennent la hauteur de la plus haute.
        val rows = measurables.chunked(columns).map { row ->
            val height = row.maxOf { it.minIntrinsicHeight(width) }
            row.map { it.measure(Constraints.fixed(width, height)) }
        }
        return layout(constraints.maxWidth, rows.sumOf { it.first().height + gap } - gap) {
            var y = 0
            rows.forEach { row ->
                row.forEachIndexed { column, tile -> tile.placeRelative(column * (width + gap), y) }
                y += row.first().height + gap
            }
        }
    }
}

/** TalkBack lit la tuile comme un seul bouton, avec ce que le nombre compte : « Dossiers, 4 dossiers ». */
@Composable
private fun Tile(tile: ShortcutTile) {
    val shortcut = tile.shortcut
    val name = stringResource(shortcut.title)
    val counted = if (tile.count != null && shortcut.counted != null) {
        pluralStringResource(shortcut.counted, tile.count, tile.count)
    } else {
        null
    }
    Surface(
        onClick = tile.onClick,
        modifier = Modifier.semantics {
            role = Role.Button
            contentDescription = listOfNotNull(name, counted).joinToString(", ")
        },
        shape = bubbleShape(16.dp, 6.dp),
        color = MaterialTheme.colorScheme.surface,
    ) {
        Row(
            Modifier
                .heightIn(min = 52.dp)
                .padding(start = 8.dp, top = 6.dp, end = 10.dp, bottom = 6.dp)
                .clearAndSetSemantics {},
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            CoverArt(shortcut.cover, bubbleShape(11.dp, 4.dp, shortcut.corner), tagSize = 16.dp, Modifier.size(34.dp))
            val nameStyle = MaterialTheme.typography.titleSmall.copy(fontSize = 14.sp, lineHeight = 17.sp)
            if (tile.count == null) {
                Text(name, Modifier.weight(1f), style = nameStyle)
            } else {
                Layout(
                    {
                        Text(name, style = nameStyle)
                        Text(
                            tile.count.toString(),
                            style = MaterialTheme.typography.labelMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    },
                    Modifier.weight(1f),
                    NameAndCount,
                )
            }
        }
    }
}

/** Le nom à gauche et le nombre à droite, ou dessous sur un écran étroit avec une grande police. */
internal object NameAndCount : MeasurePolicy {
    override fun MeasureScope.measure(measurables: List<Measurable>, constraints: Constraints): MeasureResult {
        val width = constraints.maxWidth
        val forName = forName(measurables, width)
        val name = measurables[0].measure(Constraints(maxWidth = forName))
        val count = measurables[1].measure(Constraints(maxWidth = width))
        if (forName == width) {
            return layout(width, name.height + count.height) {
                name.placeRelative(0, 0)
                count.placeRelative(0, name.height)
            }
        }
        val height = maxOf(name.height, count.height)
        return layout(width, height) {
            name.placeRelative(0, (height - name.height) / 2)
            count.placeRelative(width - count.width, (height - count.height) / 2)
        }
    }

    // La grille demande ces deux mesures avant de choisir ses colonnes et la hauteur de ses rangées.
    override fun IntrinsicMeasureScope.minIntrinsicWidth(measurables: List<IntrinsicMeasurable>, height: Int): Int =
        measurables.maxOf { it.minIntrinsicWidth(height) }

    override fun IntrinsicMeasureScope.minIntrinsicHeight(measurables: List<IntrinsicMeasurable>, width: Int): Int {
        val forName = forName(measurables, width)
        val name = measurables[0].minIntrinsicHeight(forName)
        val count = measurables[1].minIntrinsicHeight(width)
        return if (forName == width) name + count else maxOf(name, count)
    }

    private fun IntrinsicMeasureScope.forName(measurables: List<IntrinsicMeasurable>, width: Int): Int = nameWidth(
        width,
        longestWord = measurables[0].minIntrinsicWidth(Constraints.Infinity),
        count = measurables[1].maxIntrinsicWidth(Constraints.Infinity) + 4.dp.roundToPx(),
    )
}
