package io.github.antemeri.nozcast

import android.app.SearchManager
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.ui.NozcastApp
import io.github.antemeri.nozcast.ui.components.AskLocalNetworkOnce
import io.github.antemeri.nozcast.ui.components.LocalCoverTints
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

class MainActivity : ComponentActivity() {
    /** Ce que demande un raccourci, un partage, une commande vocale ou la notification, tant que l'écran n'a pas suivi. */
    private var request by mutableStateOf<Launch?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) handle(intent)
        // L'appli dessine sous les barres d'état et de navigation. Le style « dark » garde
        // leurs icônes claires, même si le téléphone est en thème clair.
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(Color.TRANSPARENT),
        )
        setContent {
            val settings by (application as NozcastApplication).container.appSettings
                .state.collectAsStateWithLifecycle()
            // Tant que les réglages ne sont pas lus (quelques ms), on ne dessine rien : la fenêtre
            // a déjà la couleur de fond, et on évite un flash dans le mauvais thème.
            settings?.let { current ->
                val scope = rememberCoroutineScope()
                AskLocalNetworkOnce(current.localNetworkAsked) {
                    scope.launch { (application as NozcastApplication).container.appSettings.update { it.copy(localNetworkAsked = true) } }
                }
                NozcastTheme(current.theme) {
                    CompositionLocalProvider(LocalCoverTints provides current.coverTints) {
                        NozcastApp(request, onRequestDone = { request = null })
                    }
                }
            }
        }
    }

    /** L'appli était déjà ouverte : Android lui transmet la demande au lieu de la relancer. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    /** Au retour des réglages d'Android ou de sa question, les notifications ont pu être permises ou coupées. */
    override fun onResume() {
        super.onResume()
        (application as NozcastApplication).container.refreshAlerts()
    }

    private fun handle(intent: Intent?) {
        // Rouverte depuis les applis récentes, l'activité reçoit encore sa première demande : elle a déjà été suivie.
        if (intent == null || intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return
        launchOf(
            intent.action,
            sharedText = intent.text(Intent.EXTRA_TEXT),
            spokenWords = intent.text(SearchManager.QUERY),
        )?.let { request = it }
    }

    /** N'importe quelle appli remplit ces champs : un contenu illisible ne doit pas arrêter celle-ci. */
    private fun Intent.text(name: String): String? =
        runCatching { getCharSequenceExtra(name)?.toString() }.getOrNull()

    companion object {
        const val ACTION_OPEN_PLAYER = "io.github.antemeri.nozcast.OPEN_PLAYER"
        const val ACTION_NEWS = "io.github.antemeri.nozcast.NEWS"
    }
}
