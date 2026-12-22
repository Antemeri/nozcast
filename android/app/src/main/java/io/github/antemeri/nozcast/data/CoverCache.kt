package io.github.antemeri.nozcast.data

import coil3.annotation.ExperimentalCoilApi
import coil3.network.CacheStrategy
import coil3.network.CacheStrategy.ReadResult
import coil3.network.CacheStrategy.WriteResult
import coil3.network.NetworkRequest
import coil3.network.NetworkResponse
import coil3.request.Options

/**
 * Garde les pochettes, mais pas les échecs. Coil range aussi les réponses d'erreur dans son cache : une pochette
 * absente un instant (serveur en panne, image pas encore prête) ne revenait alors plus jamais.
 */
@OptIn(ExperimentalCoilApi::class)
object CoverCache : CacheStrategy {
    /** Les échecs gardés par les versions précédentes de l'appli sont redemandés. */
    override suspend fun read(cacheResponse: NetworkResponse, networkRequest: NetworkRequest, options: Options) =
        if (isKept(cacheResponse.code)) CacheStrategy.DEFAULT.read(cacheResponse, networkRequest, options)
        else ReadResult(networkRequest)

    override suspend fun write(
        cacheResponse: NetworkResponse?, networkRequest: NetworkRequest, networkResponse: NetworkResponse, options: Options,
    ) = if (isKept(networkResponse.code)) CacheStrategy.DEFAULT.write(cacheResponse, networkRequest, networkResponse, options)
    else WriteResult.DISABLED

    /** 304 : l'image déjà gardée est toujours la bonne. */
    internal fun isKept(code: Int) = code in 200..299 || code == 304
}
