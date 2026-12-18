package io.github.antemeri.nozcast.ui

import androidx.compose.runtime.saveable.SaverScope
import androidx.lifecycle.HasDefaultViewModelProviderFactory
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewmodel.CreationExtras
import androidx.lifecycle.viewmodel.MutableCreationExtras
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DetailStackTest {
    private val saverScope = SaverScope { true }

    private class SampleViewModel(val tag: String) : ViewModel()

    @Test
    fun entryOwnerForwardsParentCreationExtrasToViewModelFactory() {
        val key = object : CreationExtras.Key<String> {}
        val parent = object : HasDefaultViewModelProviderFactory {
            override val defaultViewModelCreationExtras: CreationExtras =
                MutableCreationExtras().apply { set(key, "nozcast-app") }
        }
        val stores = DetailStoresViewModel()
        val owner = EntryViewModelStoreOwner(stores.store(1), parent)
        val factory = viewModelFactory {
            initializer { SampleViewModel(checkNotNull(this[key])) }
        }

        val vm = ViewModelProvider.create(owner, factory)[SampleViewModel::class]

        assertEquals("nozcast-app", vm.tag)
        stores.release(1)
    }

    @Test
    fun openStacksPagesWithoutDuplicatingTop() {
        val stack = DetailStackState()

        stack.open(DetailPage.Podcast(42L))
        stack.open(DetailPage.Podcast(42L))
        stack.open(DetailPage.Episode(7L))

        assertEquals(listOf(DetailPage.Podcast(42L), DetailPage.Episode(7L)), stack.entries.map { it.page })
        assertEquals(DetailPage.Episode(7L), stack.current)
        assertTrue(stack.isNotEmpty)
    }

    @Test
    fun openPreviousPagePopsInsteadOfStackingDuplicate() {
        val stack = DetailStackState()
        stack.open(DetailPage.Podcast(1L))
        val podcastUid = stack.entries.single().uid
        stack.open(DetailPage.Episode(2L))

        stack.open(DetailPage.Podcast(1L))

        assertEquals(listOf(DetailPage.Podcast(1L)), stack.entries.map { it.page })
        assertEquals(podcastUid, stack.entries.single().uid)
    }

    @Test
    fun reopeningNonAdjacentPageGetsFreshUid() {
        val stack = DetailStackState()
        stack.open(DetailPage.Podcast(1L))
        val firstUid = stack.entries.first().uid
        stack.open(DetailPage.Episode(2L))
        stack.open(DetailPage.Phone)

        stack.open(DetailPage.Podcast(1L))

        assertEquals(4, stack.entries.size)
        assertEquals(DetailPage.Podcast(1L), stack.current)
        assertNotEquals(firstUid, stack.entries.last().uid)
    }

    @Test
    fun clearEmptiesStack() {
        val stack = DetailStackState()
        stack.open(DetailPage.Phone)
        stack.open(DetailPage.Podcast(3L))

        stack.clear()

        assertFalse(stack.isNotEmpty)
        assertNull(stack.current)
        assertTrue(stack.entries.isEmpty())
    }

    @Test
    fun saverRestoresEntriesAndContinuesUidSequence() {
        val original = DetailStackState()
        original.open(DetailPage.Phone)
        original.open(DetailPage.Podcast(10L))
        original.open(DetailPage.Episode(99L))
        val maxUid = original.entries.maxOf { it.uid }

        val saved = checkNotNull(with(DetailStackState.Saver) { saverScope.save(original) })
        val restored = checkNotNull(DetailStackState.Saver.restore(saved))

        assertEquals(original.entries.toList(), restored.entries.toList())
        restored.open(DetailPage.Podcast(11L))
        assertEquals(maxUid + 1, restored.entries.last().uid)
    }

    @Test
    fun velocityIsZeroWithoutEnoughSamples() {
        val tracker = BackVelocityTracker()

        assertEquals(0f, tracker.velocity(), 0.0001f)
        tracker.record(timeMs = 100L, progress = 0.1f)
        assertEquals(0f, tracker.velocity(), 0.0001f)
    }

    @Test
    fun velocityComputesProgressPerSecondAndCapsMaximum() {
        val tracker = BackVelocityTracker()
        tracker.record(timeMs = 0L, progress = 0.1f)
        tracker.record(timeMs = 50L, progress = 0.35f)
        assertEquals(5.0f, tracker.velocity(), 0.01f)

        val fast = BackVelocityTracker()
        fast.record(timeMs = 0L, progress = 0.0f)
        fast.record(timeMs = 20L, progress = 0.5f)
        assertEquals(10.0f, fast.velocity(), 0.01f)
    }

    @Test
    fun velocityResetsAfterLongPause() {
        val tracker = BackVelocityTracker()
        tracker.record(timeMs = 0L, progress = 0.1f)
        tracker.record(timeMs = 200L, progress = 0.5f)

        assertEquals(0f, tracker.velocity(), 0.0001f)
    }
}
