package io.github.antemeri.nozcast.player

import androidx.media3.common.MediaItem
import org.junit.Assert.assertEquals
import org.junit.Test

class MediaLibraryTreeTest {
    @Test
    fun paginatesChildrenCleanly() {
        val items = (1..5).map { MediaItem.Builder().setMediaId(it.toString()).build() }
        assertEquals(listOf("1", "2"), MediaLibraryTree.paginate(items, page = 0, pageSize = 2).map { it.mediaId })
        assertEquals(listOf("3", "4"), MediaLibraryTree.paginate(items, page = 1, pageSize = 2).map { it.mediaId })
        assertEquals(listOf("5"), MediaLibraryTree.paginate(items, page = 2, pageSize = 2).map { it.mediaId })
        assertEquals(emptyList<String>(), MediaLibraryTree.paginate(items, page = 3, pageSize = 2).map { it.mediaId })
        assertEquals(emptyList<String>(), MediaLibraryTree.paginate(items, page = -1, pageSize = 2).map { it.mediaId })
    }
}
