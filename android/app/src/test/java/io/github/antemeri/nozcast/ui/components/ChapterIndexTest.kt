package io.github.antemeri.nozcast.ui.components

import org.junit.Assert.assertEquals
import org.junit.Test
import io.github.antemeri.nozcast.data.api.Chapter

class ChapterIndexTest {
    private val chapters = listOf(
        Chapter(10.0, "Intro"),
        Chapter(120.0, "Interview"),
        Chapter(600.0, "Conclusion"),
    )

    @Test
    fun findsActiveChapterAtAnyPosition() {
        assertEquals(-1, currentChapterIndex(emptyList(), 50))
        assertEquals(-1, currentChapterIndex(chapters, 5))
        assertEquals(0, currentChapterIndex(chapters, 10))
        assertEquals(0, currentChapterIndex(chapters, 119))
        assertEquals(1, currentChapterIndex(chapters, 120))
        assertEquals(1, currentChapterIndex(chapters, 599))
        assertEquals(2, currentChapterIndex(chapters, 900))
    }
}
