package io.github.antemeri.nozcast.data

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.NozcastApplication
import java.util.concurrent.TimeUnit

/**
 * Télécharge les épisodes demandés, même si l'appli est fermée. Si Android l'arrête (réseau perdu,
 * dix minutes écoulées), il le relance plus tard et chaque fichier reprend où il en était.
 */
class DownloadWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val downloads = (applicationContext as NozcastApplication).container.downloads
        return try {
            if (downloads.run()) Result.success() else Result.retry()
        } catch (_: NotConfiguredException) {
            Result.failure()
        }
    }

    companion object {
        /** Le réglage « Wi-Fi seulement » est lu sans bloquer : la coroutine attend le fichier de réglages. */
        fun schedule(context: Context) {
            val container = (context.applicationContext as NozcastApplication).container
            container.mainScope.launch {
                val wifiOnly = container.appSettings.current().wifiOnly
                val network = if (wifiOnly) NetworkType.UNMETERED else NetworkType.CONNECTED
                val work = OneTimeWorkRequestBuilder<DownloadWorker>()
                    .setConstraints(Constraints(requiredNetworkType = network))
                    .setBackoffCriteria(BackoffPolicy.LINEAR, 30, TimeUnit.SECONDS)
                    .build()
                // REPLACE : part tout de suite. Un téléchargement en cours reprend là où il est coupé.
                WorkManager.getInstance(context).enqueueUniqueWork("downloads", ExistingWorkPolicy.REPLACE, work)
            }
        }
    }
}
