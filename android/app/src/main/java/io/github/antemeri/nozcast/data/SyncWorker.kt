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
import io.github.antemeri.nozcast.NozcastApplication
import java.util.concurrent.TimeUnit

/**
 * Envoie les positions et les changements de file restés sur le téléphone. WorkManager confie ce travail à Android, qui le
 * lance dès que le réseau revient, même si l'appli est fermée ou si le téléphone a redémarré.
 */
class SyncWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val container = (applicationContext as NozcastApplication).container
        var error: LoadError? = null
        loading(onError = { error = it }) {
            container.progress.sync()
            container.queue.sync()
        }
        return when (error) {
            null -> Result.success()
            // Réessayer n'y changerait rien. Tout reste en attente sur le téléphone.
            LoadError.NotConfigured, LoadError.Unauthorized -> Result.failure()
            else -> Result.retry()
        }
    }

    companion object {
        fun schedule(context: Context) {
            val work = OneTimeWorkRequestBuilder<SyncWorker>()
                .setConstraints(Constraints(requiredNetworkType = NetworkType.CONNECTED))
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
                .build()
            // REPLACE : repart tout de suite au lieu d'attendre la fin d'un long délai.
            WorkManager.getInstance(context)
                .enqueueUniqueWork("sync-progress", ExistingWorkPolicy.REPLACE, work)
        }
    }
}
