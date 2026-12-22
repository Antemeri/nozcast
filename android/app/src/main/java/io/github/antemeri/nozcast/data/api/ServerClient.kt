package io.github.antemeri.nozcast.data.api

import kotlinx.serialization.json.Json
import io.github.antemeri.nozcast.settings.ServerConnection
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Response
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.toJavaDuration

/** Crée les clients réseau. Ils partagent tous les mêmes connexions ouvertes. */
class ServerClient(answerWithin: Duration = 20.seconds) {
    private val base = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(answerWithin.toJavaDuration())
        .addInterceptor(Patience)
        .build()

    // Un champ ajouté plus tard par le serveur ne doit pas casser l'appli.
    private val json = Json { ignoreUnknownKeys = true }

    fun api(connection: ServerConnection): NozcastApi = Retrofit.Builder()
        .baseUrl(connection.url)
        .client(http { connection })
        .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
        .build()
        .create(NozcastApi::class.java)

    /** Client HTTP qui ajoute le jeton du serveur donné par [connection]. Sert aux pochettes. */
    fun http(connection: () -> ServerConnection?): OkHttpClient =
        base.newBuilder().addInterceptor(TokenInterceptor(connection)).build()
}

/**
 * Secondes à attendre la réponse d'une demande qui fait lire au serveur un flux, la page qui y mène ou tout un épisode.
 * Écrit sur la route comme un en-tête, et retiré avant l'envoi.
 */
internal const val PATIENCE = "Nozcast-Patience"

/** Allonge l'attente de ces demandes, et d'elles seules. */
private val Patience = Interceptor { chain ->
    val request = chain.request()
    val seconds = request.header(PATIENCE)?.toInt() ?: return@Interceptor chain.proceed(request)
    chain.withReadTimeout(seconds, TimeUnit.SECONDS).proceed(request.newBuilder().removeHeader(PATIENCE).build())
}

/** Ajoute le jeton, et seulement aux requêtes vers notre serveur : il ne doit pas partir ailleurs. */
private class TokenInterceptor(private val connection: () -> ServerConnection?) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val server = connection()
        val ours = server != null && request.url.scheme == server.url.scheme &&
            request.url.host == server.url.host && request.url.port == server.url.port
        if (!ours) return chain.proceed(request)
        return chain.proceed(
            request.newBuilder().header("Authorization", "Bearer ${server.token}").build()
        )
    }
}
