package io.github.antemeri.nozcast.player

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.HttpDataSource
import androidx.media3.exoplayer.upstream.DefaultLoadErrorHandlingPolicy
import androidx.media3.exoplayer.upstream.LoadErrorHandlingPolicy.LoadErrorInfo

/**
 * D'origine, le lecteur abandonne après trois échecs. Ici il insiste tant que l'erreur peut passer
 * (réseau coupé, serveur qui redémarre) : la lecture repart seule quand la connexion revient.
 */
@OptIn(UnstableApi::class)
class PatientRetryPolicy : DefaultLoadErrorHandlingPolicy() {
    override fun getMinimumLoadableRetryCount(dataType: Int) = Int.MAX_VALUE

    override fun getRetryDelayMsFor(loadErrorInfo: LoadErrorInfo): Long {
        val status = (loadErrorInfo.exception as? HttpDataSource.InvalidResponseCodeException)?.responseCode
        return if (status != null && !canPass(status)) C.TIME_UNSET
        else super.getRetryDelayMsFor(loadErrorInfo) // de 0 à 5 s, ou abandon si le fichier est illisible
    }

    companion object {
        /** Faux pour un jeton refusé ou un fichier absent : insister n'y changerait rien. */
        fun canPass(status: Int) = status >= 500 || status == 408 || status == 429
    }
}
