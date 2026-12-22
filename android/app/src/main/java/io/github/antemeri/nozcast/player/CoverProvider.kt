package io.github.antemeri.nozcast.player

import android.content.ContentProvider
import android.content.ContentValues
import android.database.Cursor
import android.net.Uri
import android.os.ParcelFileDescriptor
import coil3.SingletonImageLoader
import coil3.request.CachePolicy
import coil3.request.ImageRequest
import coil3.request.SuccessResult
import io.github.antemeri.nozcast.BuildConfig
import io.github.antemeri.nozcast.NozcastApplication
import java.io.FileNotFoundException
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/**
 * Donne les pochettes aux autres applications. Android Auto n'accepte que des adresses « content:// » : il ne va
 * pas chercher d'image sur Internet, et n'aurait pas le jeton que le serveur demande.
 *
 * En lecture seule, et seulement les pochettes du serveur réglé dans l'appli. Elles viennent du même cache que
 * celles des écrans : celles qui ont déjà été affichées marchent hors ligne.
 */
class CoverProvider : ContentProvider() {
    override fun onCreate() = true

    override fun getType(uri: Uri) = "image/*"

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        if (mode != "r") throw SecurityException("read only")
        val app = checkNotNull(context).applicationContext as NozcastApplication
        // Android appelle cette fonction sur un fil à part : elle a le droit d'attendre le réseau.
        val file = runBlocking {
            withTimeoutOrNull(WAIT) {
                val server = app.container.connections.current() ?: return@withTimeoutOrNull null
                val address = coverAddress(server.url, uri.encodedPath, uri.encodedQuery) ?: return@withTimeoutOrNull null
                val request = ImageRequest.Builder(app).data(address).memoryCachePolicy(CachePolicy.DISABLED).build()
                // Toujours par Coil, même si elle est dans le cache : il vérifie que c'est bien une image.
                if (SingletonImageLoader.get(app).execute(request) is SuccessResult) saved(app, address) else null
            }
        }
        return file ?: throw FileNotFoundException("no such cover")
    }

    /** Le fichier reste lisible une fois ouvert, même si le cache l'efface ensuite. */
    private fun saved(app: NozcastApplication, address: String): ParcelFileDescriptor? =
        SingletonImageLoader.get(app).diskCache?.openSnapshot(address)?.use {
            ParcelFileDescriptor.open(it.data.toFile(), ParcelFileDescriptor.MODE_READ_ONLY)
        }

    override fun query(uri: Uri, projection: Array<String>?, selection: String?, args: Array<String>?, order: String?): Cursor? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<String>?) = 0
    override fun delete(uri: Uri, selection: String?, args: Array<String>?) = 0

    private companion object {
        val WAIT = 20.seconds
    }
}

private const val COVERS = "content://${BuildConfig.APPLICATION_ID}.covers"
private val CoverPath = Regex("""/api/v1/(podcasts/\d+/cover|episodes/\d+/image)""")
private val CoverQuery = Regex("""size=[a-z]+""")

/** L'adresse à donner aux autres applications pour une pochette du serveur. Ne dit rien du serveur. */
internal fun sharedCover(image: String?): String? {
    val url = image?.toHttpUrlOrNull() ?: return null
    return COVERS + url.encodedPath + url.encodedQuery?.let { "?$it" }.orEmpty()
}

/** L'adresse de cette pochette sur le serveur, ou null pour tout ce qui n'est pas une pochette. */
internal fun coverAddress(server: HttpUrl, path: String?, query: String?): String? {
    if (path == null || !CoverPath.matches(path) || (query != null && !CoverQuery.matches(query))) return null
    return server.newBuilder().encodedPath(path).encodedQuery(query).build().toString()
}
