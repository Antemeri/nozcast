package io.github.antemeri.nozcast.ui.screens.settings

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.Immutable
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.antemeri.nozcast.BuildConfig
import io.github.antemeri.nozcast.data.LoadError
import io.github.antemeri.nozcast.data.LoadFailure
import io.github.antemeri.nozcast.data.api.ServerStatus
import io.github.antemeri.nozcast.data.loadingDetailed
import io.github.antemeri.nozcast.data.loading
import io.github.antemeri.nozcast.data.repository.AccountRepository
import io.github.antemeri.nozcast.data.repository.PodcastRepository
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.AppSettingsStore
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ConnectionStore
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.TokenEncryptionException
import io.github.antemeri.nozcast.settings.UpdateChecker
import io.github.antemeri.nozcast.settings.UpdateStatus
import io.github.antemeri.nozcast.settings.display
import io.github.antemeri.nozcast.settings.parseConnectionQr
import io.github.antemeri.nozcast.settings.parseServerUrl
import io.github.antemeri.nozcast.ui.container
import okhttp3.HttpUrl

/** Ce que le serveur dit de lui-même : de quoi voir d'un coup d'œil si tout va bien. */
@Immutable
data class ServerDetails(
    val version: String,
    val podcasts: Int,
    val paused: Int,
    val episodes: Int,
    val downloaded: Int,
    val bytes: Long,
    /** À télécharger ou en cours. */
    val pending: Int,
    /** Abandonnés après plusieurs essais. */
    val failed: Int,
    val feedErrors: Int,
    /** Espace libre sur le disque des téléchargements, null si inconnu. */
    val freeBytes: Long?,
    /** Raison pour laquelle le dossier des téléchargements est inutilisable, null si tout va bien. */
    val problem: String?,
)

internal fun ServerStatus.toDetails() = ServerDetails(
    version, podcastCount, unsubscribedCount ?: pausedCount, episodeCount, downloadedCount, downloadedBytes,
    pendingCount, failedCount, feedErrorCount, freeBytes.takeIf { it >= 0 }, downloadsError?.takeIf { it.isNotBlank() },
)

sealed interface TestResult {
    data class Success(val podcasts: Int, val downloaded: Int, val details: ServerDetails? = null) : TestResult
    data class Failure(val error: LoadError, val detail: String? = null) : TestResult
    data object BadAddress : TestResult
    data object MissingToken : TestResult
    data object BadQr : TestResult
}

/** Vérification discrète de la connexion enregistrée, faite à l'ouverture de l'écran. */
sealed interface ServerCheck {
    data object Checking : ServerCheck
    data class Ok(val podcasts: Int, val downloaded: Int, val details: ServerDetails? = null) : ServerCheck
    data class Failed(val error: LoadError, val detail: String? = null) : ServerCheck
}

@Immutable
data class SettingsUiState(
    /** Faux tant que les réglages ne sont pas lus : on n'affiche pas le formulaire pour rien. */
    val loaded: Boolean = false,
    /** Nom d'hôte du serveur enregistré, ou null s'il n'y en a pas. */
    val host: String? = null,
    val check: ServerCheck = ServerCheck.Checking,
    /** Formulaire ouvert par « Modifier ». Sans serveur enregistré, il l'est toujours. */
    val editing: Boolean = false,
    val address: String = "",
    val tokenSaved: Boolean = false,
    val testing: Boolean = false,
    val result: TestResult? = null,
    val update: UpdateStatus = UpdateStatus.Idle,
) {
    val showForm get() = host == null || editing

    /** Ce que le serveur dit de lui-même, sauf derrière le formulaire. */
    val details: ServerDetails? get() = (check as? ServerCheck.Ok)?.details?.takeUnless { showForm }

    /**
     * Le serveur attend quelque chose de la personne : sa section passe devant les autres réglages.
     * Jamais pendant « Modifier » : le formulaire partirait sous ses doigts.
     */
    val serverFirst: Boolean
        get() = loaded && !editing && (host == null || check is ServerCheck.Failed || details?.problem != null)
}

class SettingsViewModel(
    private val connections: ConnectionStore,
    private val repository: PodcastRepository,
    private val appSettings: AppSettingsStore,
    private val account: AccountRepository,
) : ViewModel() {
    /** Jeton en cours de saisie, gardé seulement en mémoire. Celui enregistré n'est jamais réaffiché. */
    val token = TextFieldState()

    val autoCompletePercent: StateFlow<Int> = account.autoCompletePercent

    private val _state = MutableStateFlow(SettingsUiState())
    val state = _state.asStateFlow()

    /** Réglages de lecture, de téléchargement et d'apparence (valeurs par défaut le temps de la lecture). */
    val app: StateFlow<AppSettings> = appSettings.state
        .map { it ?: AppSettings() }
        .stateIn(viewModelScope, SharingStarted.Eagerly, AppSettings())

    // Un ViewModel vit le temps de l'ouverture de l'écran : la vérification n'est faite qu'une fois.
    private var checked = false

    init {
        viewModelScope.launch {
            connections.state.collect { known ->
                when (known) {
                    ConnectionState.Loading -> Unit
                    ConnectionState.Missing -> _state.update {
                        it.copy(loaded = true, host = null, tokenSaved = false)
                    }
                    is ConnectionState.Ready -> {
                        val saved = known.connection
                        _state.update {
                            it.copy(
                                loaded = true,
                                host = saved.url.hostLabel(),
                                tokenSaved = true,
                                address = if (it.editing) it.address else saved.url.display(),
                            )
                        }
                        if (!checked) {
                            checked = true
                            check(saved)
                        }
                    }
                }
            }
        }
    }

    fun setAddress(text: String) = _state.update { it.copy(address = text, result = null) }

    /** Remplit l'adresse et le jeton depuis un QR code Nozcast, puis teste la connexion. */
    fun applyQr(raw: String) {
        val parsed = parseConnectionQr(raw)
        if (parsed == null) {
            _state.update { it.copy(result = TestResult.BadQr) }
            return
        }
        token.setTextAndPlaceCursorAtEnd(parsed.token)
        _state.update { it.copy(address = parsed.url.display(), result = null) }
        connect()
    }

    fun checkForUpdate() {
        if (_state.value.update == UpdateStatus.Checking) return
        _state.update { it.copy(update = UpdateStatus.Checking) }
        viewModelScope.launch {
            val status = UpdateChecker.check(BuildConfig.VERSION_NAME)
            _state.update { it.copy(update = status) }
        }
    }

    fun edit() = _state.update { it.copy(editing = true, result = null) }

    /** Ferme le formulaire : l'adresse enregistrée revient, le jeton saisi est effacé. */
    fun cancel() {
        token.clearText()
        viewModelScope.launch {
            val saved = connections.current()
            _state.update {
                it.copy(
                    editing = false,
                    result = null,
                    address = saved?.url?.display() ?: it.address,
                )
            }
        }
    }

    fun retryCheck() {
        viewModelScope.launch { connections.current()?.let { check(it) } }
    }

    private fun check(connection: ServerConnection) {
        _state.update { it.copy(check = ServerCheck.Checking) }
        viewModelScope.launch {
            var failure = LoadFailure(LoadError.Server)
            val status = loadingDetailed(onError = { failure = it }) { repository.test(connection) }
            _state.update {
                it.copy(
                    check = if (status != null) {
                        ServerCheck.Ok(status.podcastCount, status.downloadedCount, status.toDetails())
                    } else {
                        ServerCheck.Failed(failure.error, failure.detail)
                    },
                )
            }
        }
    }

    /** Essaie la connexion, et ne l'enregistre que si le serveur répond correctement. */
    fun connect() {
        val form = _state.value
        if (form.testing) return
        _state.update { it.copy(testing = true, result = null) }
        viewModelScope.launch {
            val result = tryConnection(form)
            if (result is TestResult.Success) token.clearText()
            _state.update {
                if (result is TestResult.Success) {
                    // Le formulaire se referme : la carte « connecté » prend le relais.
                    it.copy(
                        testing = false,
                        result = null,
                        editing = false,
                        tokenSaved = true,
                        check = ServerCheck.Ok(result.podcasts, result.downloaded, result.details),
                    )
                } else {
                    it.copy(testing = false, result = result)
                }
            }
        }
    }

    private suspend fun tryConnection(form: SettingsUiState): TestResult {
        val url = parseServerUrl(form.address) ?: return TestResult.BadAddress
        val typed = token.text.trim().toString()
        // Un en-tête HTTP n'accepte que de l'ASCII visible : un mauvais copier-coller s'arrête ici.
        if (typed.any { it !in '!'..'~' }) return TestResult.Failure(LoadError.Unauthorized)
        val sent = typed.ifEmpty { connections.current().tokenFor(url) } ?: return TestResult.MissingToken

        val probe = ServerConnection(url, sent)
        var failure = LoadFailure(LoadError.Server)
        val status = loadingDetailed(onError = { failure = it }) { repository.test(probe) }
            ?: return TestResult.Failure(failure.error, failure.detail)
        var meFailed = false
        val me = loadingDetailed(onError = { failure = it; meFailed = true }) { repository.me(probe) }
        val accountName = me?.name?.trim()?.takeIf { it.isNotEmpty() }
        
        // Avant d'enregistrer la nouvelle connexion, on tente le rattachement de l'ancienne.
        // Si ça échoue (hors ligne, /me KO), on garde les données sous l'ancienne clé et on ne les rattachera
        // plus tard que si le propriétaire est identifié avec certitude (jeton et url identiques).
        val oldConn = connections.current()
        if (oldConn != null && !oldConn.accountKnown) {
            try {
                if (oldConn.url == url && oldConn.token == sent) {
                    if (accountName != null) {
                        connections.claimAccount(oldConn.url, oldConn.token, accountName)
                    } else {
                        // Vieux serveur sans accountName ou requete en erreur: on essaie quand meme
                        connections.claimAccount(oldConn.url, oldConn.token, "")
                    }
                }
            } catch (_: Exception) {
                // Ignore failure to claim, we will try again later
            }
        }
        
        if (meFailed) return TestResult.Failure(failure.error, failure.detail)
        
        val connection = ServerConnection(
            url = url,
            token = sent,
            account = accountName,
            accountKnown = true,
        )
        try {
            connections.save(connection)
        } catch (e: TokenEncryptionException) {
            return TestResult.Failure(LoadError.Keystore, e.cause?.message ?: e.message)
        }
        _state.update { it.copy(address = url.display()) }
        return TestResult.Success(status.podcastCount, status.downloadedCount, status.toDetails())
    }

    /** Applique un changement aux réglages de l'appli ; DataStore écrit en arrière-plan. */
    fun change(transform: (AppSettings) -> AppSettings) {
        viewModelScope.launch { appSettings.update(transform) }
    }

    fun setAutoCompletePercent(percent: Int) {
        viewModelScope.launch { account.setAutoCompletePercent(percent) }
    }

    companion object {
        val Factory = viewModelFactory {
            initializer { container().run { SettingsViewModel(connections, podcasts, appSettings, account) } }
        }
    }
}

/** Le jeton enregistré, seulement pour le serveur qui l'a donné : une autre adresse demande le sien. */
internal fun ServerConnection?.tokenFor(url: HttpUrl): String? =
    this?.takeIf { it.url.host == url.host && (url.isHttps || !it.url.isHttps) }?.token

/** « nozcast.example.com », avec le port seulement s'il n'est pas celui du protocole. */
private fun HttpUrl.hostLabel(): String {
    val standard = if (scheme == "https") 443 else 80
    return if (port == standard) host else "$host:$port"
}
