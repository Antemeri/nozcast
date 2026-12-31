package io.github.antemeri.nozcast.settings

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import java.util.concurrent.TimeUnit

@Serializable
data class GitHubRelease(
    @SerialName("tag_name") val tagName: String = "",
    @SerialName("html_url") val htmlUrl: String = "",
    val draft: Boolean = false,
    val prerelease: Boolean = false,
)

data class AppRelease(val version: String, val url: String)

sealed interface UpdateStatus {
    data object Idle : UpdateStatus
    data object Checking : UpdateStatus
    data object UpToDate : UpdateStatus
    data class Available(val version: String, val url: String) : UpdateStatus
    data object Failed : UpdateStatus
}

/**
 * Vérification manuelle des mises à jour sur GitHub Releases (tags `android-v*`,
 * compatible Obtainium). Aucun appel automatique en arrière-plan.
 */
object UpdateChecker {
    private const val RELEASES_URL = "https://api.github.com/repos/Antemeri/nozcast/releases"
    private const val PER_PAGE = 100
    private const val MAX_PAGES = 10
    private const val TAG_PREFIX = "android-v"
    private val json = Json { ignoreUnknownKeys = true }
    private val http = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(10, TimeUnit.SECONDS)
        .build()

    suspend fun check(currentVersion: String): UpdateStatus = check(currentVersion, RELEASES_URL)

    internal suspend fun check(
        currentVersion: String,
        releasesUrl: String,
        maxPages: Int = MAX_PAGES,
        perPage: Int = PER_PAGE,
    ): UpdateStatus = withContext(Dispatchers.IO) {
        try {
            val base = releasesUrl.toHttpUrl()
            for (page in 1..maxPages) {
                val url = base.newBuilder()
                    .setQueryParameter("per_page", perPage.toString())
                    .setQueryParameter("page", page.toString())
                    .build()
                val request = Request.Builder()
                    .url(url)
                    .header("Accept", "application/vnd.github+json")
                    .header("User-Agent", "Nozcast-Android/$currentVersion")
                    .build()
                val (releases, hasNext) = http.newCall(request).execute().use { response ->
                    if (!response.isSuccessful) return@withContext UpdateStatus.Failed
                    val body = response.body.string()
                    val list = json.decodeFromString<List<GitHubRelease>>(body)
                    val link = response.header("Link")
                    val next = if (link != null) link.contains("""rel="next"""") else list.size >= perPage
                    list to next
                }
                val latest = latestAndroidRelease(releases)
                if (latest != null) {
                    return@withContext if (isNewerVersion(latest.version, currentVersion)) {
                        UpdateStatus.Available(latest.version, latest.url)
                    } else {
                        UpdateStatus.UpToDate
                    }
                }
                if (releases.isEmpty() || !hasNext) break
            }
            UpdateStatus.Failed
        } catch (_: Exception) {
            UpdateStatus.Failed
        }
    }

    internal fun latestAndroidRelease(releases: List<GitHubRelease>): AppRelease? = releases
        .firstOrNull { !it.draft && !it.prerelease && it.tagName.startsWith(TAG_PREFIX) && it.htmlUrl.startsWith("https://") }
        ?.let { AppRelease(it.tagName.removePrefix(TAG_PREFIX), it.htmlUrl) }

    internal fun isNewerVersion(latest: String, current: String): Boolean {
        val a = parseVersion(latest)
        val b = parseVersion(current)
        if (a.isEmpty() || b.isEmpty()) return false
        val len = maxOf(a.size, b.size)
        for (i in 0 until len) {
            val va = a.getOrElse(i) { 0 }
            val vb = b.getOrElse(i) { 0 }
            if (va != vb) return va > vb
        }
        return false
    }

    private fun parseVersion(raw: String): List<Int> = raw
        .trim()
        .removePrefix(TAG_PREFIX)
        .removePrefix("v")
        .substringBefore('-')
        .split('.')
        .mapNotNull { it.toIntOrNull() }
}
