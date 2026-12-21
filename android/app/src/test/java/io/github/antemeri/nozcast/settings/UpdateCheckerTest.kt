package io.github.antemeri.nozcast.settings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class UpdateCheckerTest {
    @Test
    fun comparesSemanticVersionsCorrectly() {
        assertTrue(UpdateChecker.isNewerVersion("0.2.0", "0.1.0"))
        assertTrue(UpdateChecker.isNewerVersion("1.0.0", "0.9.9"))
        assertTrue(UpdateChecker.isNewerVersion("0.1.1", "0.1.0"))
        assertTrue(UpdateChecker.isNewerVersion("android-v0.10.0", "0.9.0"))
        assertFalse(UpdateChecker.isNewerVersion("0.1.0", "0.1.0"))
        assertFalse(UpdateChecker.isNewerVersion("0.0.9", "0.1.0"))
        assertFalse(UpdateChecker.isNewerVersion("invalid", "0.1.0"))
    }

    @Test
    fun selectsFirstStableAndroidReleaseOnly() {
        val releases = listOf(
            GitHubRelease("server-v0.10.0", "https://github.com/Antemeri/nozcast/releases/tag/server-v0.10.0"),
            GitHubRelease("android-v0.3.0-rc1", "https://github.com/Antemeri/nozcast/releases/tag/android-v0.3.0-rc1", prerelease = true),
            GitHubRelease("android-v0.3.0", "https://github.com/Antemeri/nozcast/releases/tag/android-v0.3.0", draft = true),
            GitHubRelease("android-v0.2.0", "https://github.com/Antemeri/nozcast/releases/tag/android-v0.2.0"),
        )
        val found = UpdateChecker.latestAndroidRelease(releases)
        assertEquals("0.2.0", found?.version)
        assertEquals("https://github.com/Antemeri/nozcast/releases/tag/android-v0.2.0", found?.url)

        assertNull(UpdateChecker.latestAndroidRelease(listOf(releases.first())))
    }
}
