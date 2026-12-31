package io.github.antemeri.nozcast.settings

import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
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

    @Test
    fun paginatesUntilStableAndroidReleaseIsFound() = runBlocking {
        val web = MockWebServer()
        web.start()
        try {
            // Page 1 : 100 versions serveur uniquement
            val page1 = (1..100).joinToString(prefix = "[", postfix = "]") {
                """{"tag_name":"server-v0.$it.0","html_url":"https://github.com/Antemeri/nozcast/releases/tag/server-v0.$it.0"}"""
            }
            val page2 = """[{"tag_name":"android-v0.8.0","html_url":"https://github.com/Antemeri/nozcast/releases/tag/android-v0.8.0"}]"""
            web.enqueue(MockResponse(code = 200, body = page1))
            web.enqueue(MockResponse(code = 200, body = page2))

            val status = UpdateChecker.check("0.7.1", releasesUrl = web.url("/releases").toString())
            assertEquals(
                UpdateStatus.Available("0.8.0", "https://github.com/Antemeri/nozcast/releases/tag/android-v0.8.0"),
                status,
            )
            assertEquals(2, web.requestCount)
            val req1 = web.takeRequest()
            val req2 = web.takeRequest()
            assertEquals("100", req1.url.queryParameter("per_page"))
            assertEquals("1", req1.url.queryParameter("page"))
            assertEquals("100", req2.url.queryParameter("per_page"))
            assertEquals("2", req2.url.queryParameter("page"))
        } finally {
            web.close()
        }
    }

    @Test
    fun returnsFailedWhenNoAndroidReleaseFoundAndStopsAtPageLimit() = runBlocking {
        val web = MockWebServer()
        web.start()
        try {
            val fullServerPage = (1..100).joinToString(prefix = "[", postfix = "]") {
                """{"tag_name":"server-v0.$it.0","html_url":"https://github.com/Antemeri/nozcast/releases/tag/server-v0.$it.0"}"""
            }
            repeat(5) { web.enqueue(MockResponse(code = 200, body = fullServerPage)) }

            val status = UpdateChecker.check("0.7.1", releasesUrl = web.url("/releases").toString(), maxPages = 3)
            assertEquals(UpdateStatus.Failed, status)
            assertEquals(3, web.requestCount)
        } finally {
            web.close()
        }
    }
}
