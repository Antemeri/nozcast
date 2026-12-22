package io.github.antemeri.nozcast.alerts

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.await
import io.github.antemeri.nozcast.AppContainer
import io.github.antemeri.nozcast.NozcastApplication
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.settings.isQuiet
import io.github.antemeri.nozcast.settings.nextPass
import io.github.antemeri.nozcast.settings.wanted
import java.util.Calendar
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Cherche les nouveaux épisodes, même si l'appli est fermée. Un travail périodique : si un passage échoue ou plante,
 * ou si le téléphone redémarre, le suivant reste prévu. Chacun fixe l'heure du suivant, ce qui évite les heures calmes.
 */
class AlertWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val container = (applicationContext as NozcastApplication).container
        if (!container.expectsNews()) {
            container.refreshAlerts() // arrête tout
            return Result.success()
        }
        val alerts = container.appSettings.current().alerts
        // Android a pu retarder ce passage jusqu'à la nuit : il attend le matin. Le tout premier, lui, est muet.
        if (!alerts.isQuiet(Calendar.getInstance()) || container.news.current() == null) {
            var error: LoadError? = null
            loading(onError = { error = it }) { container.news.check(alerts) }
            if (worthRetrying(error, runAttemptCount)) return Result.retry()
        }
        // Relu : le réglage a pu changer pendant ce passage.
        val next = container.appSettings.current().alerts.nextPass(Calendar.getInstance())
        enqueue(applicationContext, next, ExistingPeriodicWorkPolicy.UPDATE)
        return Result.success()
    }

    companion object {
        private const val NAME = "new-episodes"
        private val turn = Mutex()

        /**
         * Programme les passages, ou les arrête si plus personne n'attend rien. [changed] : un réglage vient de
         * changer. Sinon, un passage déjà prévu garde son heure : ouvrir l'appli souvent ne le repousse pas.
         */
        suspend fun refresh(container: AppContainer, changed: Boolean) = turn.withLock {
            val context = container.application
            val expected = container.expectsNews()
            val known = expected && container.news.current() != null
            if (!expected || changed && !known) {
                WorkManager.getInstance(context).cancelUniqueWork(NAME)
                container.news.forget()
            }
            if (expected) {
                val alerts = container.appSettings.current().alerts
                // Le premier passage part tout de suite, même la nuit, puisqu'il n'annonce rien.
                val at = if (known) alerts.nextPass(Calendar.getInstance()) else System.currentTimeMillis()
                enqueue(context, at, if (changed) ExistingPeriodicWorkPolicy.UPDATE else ExistingPeriodicWorkPolicy.KEEP)
            }
        }

        private suspend fun AppContainer.expectsNews() =
            appSettings.current().alerts.wanted && connections.current() != null && !application.alertsBlocked()

        private suspend fun enqueue(context: Context, at: Long, policy: ExistingPeriodicWorkPolicy) {
            val work = PeriodicWorkRequestBuilder<AlertWorker>(3, TimeUnit.HOURS)
                .setNextScheduleTimeOverride(at)
                .setConstraints(Constraints(requiredNetworkType = NetworkType.CONNECTED))
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 10, TimeUnit.MINUTES)
                .build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(NAME, policy, work).await()
        }
    }
}

/** Trois nouveaux essais, après 10, 20 et 40 minutes, puis le passage suivant. Un jeton refusé le sera encore. */
internal fun worthRetrying(error: LoadError?, attempt: Int): Boolean =
    error != null && error != LoadError.NotConfigured && error != LoadError.Unauthorized && attempt < 3
