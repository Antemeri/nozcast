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

/** Crée les clients réseau. Ils partagent tous les mêmes connexions ouvertes. */
class ServerClient {
    private val base = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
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
