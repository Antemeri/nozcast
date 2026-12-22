package io.github.antemeri.nozcast.ui.screens.library

import org.junit.Assert.assertEquals
import org.junit.Test

class LibraryShortcutsTest {
    private val opened = mutableListOf<Shortcut>()

    private fun open(shortcut: Shortcut): () -> Unit = { opened += shortcut }

    /** Tous les modules sont là, sauf ceux de [off]. */
    private fun tiles(phoneEpisodes: Int = 0, folders: Int = 0, playlists: Int = 0, off: Set<Shortcut> = emptySet()) =
        libraryShortcuts(
            phoneEpisodes, folders, playlists,
            onOpenPhone = open(Shortcut.Phone),
            onOpenInbox = open(Shortcut.Inbox).takeIf { Shortcut.Inbox !in off },
            onOpenFolders = open(Shortcut.Folders).takeIf { Shortcut.Folders !in off },
            onOpenBookmarks = open(Shortcut.Bookmarks).takeIf { Shortcut.Bookmarks !in off },
            onOpenPlaylists = open(Shortcut.Playlists).takeIf { Shortcut.Playlists !in off },
            onOpenHistory = open(Shortcut.History).takeIf { Shortcut.History !in off },
        )

    @Test
    fun thePhoneComesFirstThenTheModules() = assertEquals(
        listOf(
            Shortcut.Phone, Shortcut.Inbox, Shortcut.Folders,
            Shortcut.Bookmarks, Shortcut.Playlists, Shortcut.History,
        ),
        tiles(phoneEpisodes = 3).map { it.shortcut },
    )

    @Test
    fun aTileOpensItsOwnPage() {
        val tiles = tiles(phoneEpisodes = 1)
        tiles.forEach { it.onClick() }
        assertEquals(Shortcut.entries.toList(), opened)
        assertEquals(tiles.map { it.shortcut }, opened)
    }

    @Test
    fun aModuleSwitchedOffHasNoTile() = assertEquals(
        listOf(Shortcut.Inbox, Shortcut.Playlists, Shortcut.History),
        // Des dossiers existent, mais leur module est coupé : pas de tuile pour autant.
        tiles(folders = 4, off = setOf(Shortcut.Folders, Shortcut.Bookmarks)).map { it.shortcut },
    )

    @Test
    fun thePhoneNeedsCopiesAndNothingElse() {
        assertEquals(emptyList<ShortcutTile>(), libraryShortcuts(0, 0, 0, onOpenPhone = {}))
        assertEquals(listOf(Shortcut.Phone), libraryShortcuts(2, 0, 0, onOpenPhone = {}).map { it.shortcut })
    }

    @Test
    fun onlyKnownCountsAboveZeroAreWritten() {
        assertEquals(
            mapOf(
                Shortcut.Phone to 3, Shortcut.Inbox to null, Shortcut.Folders to 4,
                Shortcut.Bookmarks to null, Shortcut.Playlists to 2, Shortcut.History to null,
            ),
            tiles(phoneEpisodes = 3, folders = 4, playlists = 2).associate { it.shortcut to it.count },
        )
        assertEquals(listOf(null, null, null, null, null), tiles().map { it.count })
    }

    /** Sur un écran large de [screen] dp, dont 36 de marges. [widest] : la tuile de « Bookmarks », police normale. */
    private fun columns(count: Int, screen: Int, widest: Int = 132) =
        shortcutColumns(count, width = screen - 36, gap = 8, comfortable = 170, widest = widest)

    @Test
    fun twoColumnsOnAPhoneAndMoreOnAWideScreen() {
        assertEquals(listOf(2, 2, 2), listOf(320, 360, 430).map { columns(6, it) })
        assertEquals(listOf(3, 3, 6), listOf(600, 852, 1280).map { columns(6, it) })
    }

    @Test
    fun rowsAreAsEvenAsPossibleAndNeverStretched() {
        // Quatre de front tiendraient à 852 dp : trois et trois valent mieux que quatre et deux.
        assertEquals(3, columns(6, 852))
        assertEquals(3, columns(5, 852))
        assertEquals(4, columns(4, 852))
        // Une tuile seule garde sa largeur au lieu de remplir l'écran.
        assertEquals(4, columns(1, 852))
        assertEquals(2, columns(1, 360))
        assertEquals(6, columns(5, 1600))
    }

    @Test
    fun aWordIsNeverCutToKeepTwoColumns() {
        // « Bookmarks » avec une police à 1,3 : deux colonnes tiennent encore à 360 dp.
        assertEquals(2, columns(6, 360, widest = 156))
        // Police à 2 : les tuiles passent l'une sous l'autre.
        assertEquals(1, columns(6, 360, widest = 193))
        assertEquals(1, columns(6, 100, widest = 193))
    }

    @Test
    fun theCountGoesUnderANameThatNeedsAllTheRoom() {
        // « Sur le téléphone » et « 12 » dans une tuile de 158 dp : « téléphone » prend 65 dp, puis 87 à 1,3.
        assertEquals(80, nameWidth(width = 98, longestWord = 65, count = 18))
        assertEquals(98, nameWidth(width = 98, longestWord = 87, count = 23))
        assertEquals(20, nameWidth(width = 20, longestWord = 87, count = 23))
    }
}
