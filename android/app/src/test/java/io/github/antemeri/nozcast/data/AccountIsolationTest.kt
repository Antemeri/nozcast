package io.github.antemeri.nozcast.data

import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.Download
import io.github.antemeri.nozcast.data.db.DownloadDao
import io.github.antemeri.nozcast.data.db.EpisodeCard
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.db.ProgressDao
import io.github.antemeri.nozcast.data.db.ProgressRevision
import io.github.antemeri.nozcast.data.repository.AccountMigration
import io.github.antemeri.nozcast.data.repository.AccountSyncCoordinator
import io.github.antemeri.nozcast.data.repository.AudioFiles
import io.github.antemeri.nozcast.data.repository.DownloadRepository
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.data.repository.epochMs
import io.github.antemeri.nozcast.settings.AlertSettings
import io.github.antemeri.nozcast.settings.AppSettings
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.PodcastAlert
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.Sound
import io.github.antemeri.nozcast.settings.migrateServer
import io.github.antemeri.nozcast.settings.of
import io.github.antemeri.nozcast.settings.parseServerUrl
import io.github.antemeri.nozcast.settings.soundOf
import io.github.antemeri.nozcast.settings.with
import io.github.antemeri.nozcast.settings.withSound
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private class MultiAccountProgressDao : ProgressDao {
    val rows = mutableMapOf<Pair<String, Long>, LocalProgress>()
    val revisions = mutableMapOf<String, Long>()

    override fun watch(server: String, limit: Int): Flow<List<LocalProgress>> = emptyFlow()
    override suspend fun find(server: String, episodeId: Long) = rows[server to episodeId]
    override suspend fun pending(server: String, limit: Int) =
        rows.values.filter { it.server == server && it.pending }.sortedBy { it.updatedAt }.take(limit)

    override suspend fun put(progress: LocalProgress) {
        rows[progress.server to progress.episodeId] = progress
    }

    override suspend fun revision(server: String) = revisions[server]
    override suspend fun put(revision: ProgressRevision) {
        revisions[revision.server] = revision.revision
    }

    fun migrate(from: String, to: String) {
        rows.values.filter { it.server == from }.toList().forEach { row ->
            rows.remove(from to row.episodeId)
            rows.putIfAbsent(to to row.episodeId, row.copy(server = to))
        }
        revisions.remove(from)?.let { revisions.putIfAbsent(to, it) }
    }
}

private class MultiAccountDownloadDao : DownloadDao {
    val rows = linkedMapOf<Pair<String, Long>, Download>()

    override fun watch(server: String): Flow<List<Download>> = emptyFlow()
    override suspend fun find(server: String, episodeId: Long) = rows[server to episodeId]
    override suspend fun waiting(server: String) =
        rows.values.filter { it.server == server && it.state == Download.WAITING }

    override suspend fun put(download: Download) {
        rows[download.server to download.episode.episodeId] = download
    }

    override suspend fun delete(server: String, episodeId: Long) {
        rows.remove(server to episodeId)
    }

    override suspend fun update(
        server: String, episodeId: Long, state: String, bytes: Long, total: Long, etag: String?,
    ): Int {
        val row = rows[server to episodeId] ?: return 0
        rows[server to episodeId] = row.copy(state = state, bytes = bytes, total = total, etag = etag)
        return 1
    }

    override suspend fun countForServer(serverKey: String, serverPrefix: String, episodeId: Long): Int =
        rows.keys.count { (srv, ep) -> ep == episodeId && (srv == serverKey || srv.startsWith(serverPrefix)) }
}

class AccountIsolationTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val web = MockWebServer()
    private var now = checkNotNull(epochMs("2026-12-17T22:00:00.500Z"))

    @Before
    fun start() {
        web.start()
    }

    @After
    fun stop() = web.close()

    @Test
    fun `deux comptes sur le meme serveur ont des cles distinctes, meme compte nouveau jeton garde sa cle`() {
        val url = parseServerUrl("nozcast.example.com")!!
        val alice1 = ServerConnection(url, "noz_alice_1", account = "alice")
        val alice2 = ServerConnection(url, "noz_alice_2", account = "alice")
        val bob = ServerConnection(url, "noz_bob", account = "bob")
        val legacy = ServerConnection(url, "noz_legacy", account = null)

        assertNotEquals(alice1.key, bob.key)
        assertEquals(alice1.key, alice2.key)
        assertEquals("https://nozcast.example.com/", legacy.key)
        assertEquals("https://nozcast.example.com/", alice1.serverKey)
        assertFalse("noz_alice_1" in alice1.key)
    }

    @Test
    fun `A puis B puis A sur le meme serveur avec ecoute de A en attente hors ligne`() = runBlocking {
        val dao = MultiAccountProgressDao()
        val alice = ServerConnection(web.url("/"), "noz_alice", account = "alice")
        val bob = ServerConnection(web.url("/"), "noz_bob", account = "bob")
        var current = alice
        val progress = ProgressRepository(ServerAccess(ServerClient()) { current }, dao) { now }

        // A écoute hors ligne
        progress.save(alice.key, 7, positionMs = 45_000, durationMs = 100_000, played = false)
        assertTrue(dao.find(alice.key, 7)!!.pending)

        // Bascule vers B, qui synchronise : l'écoute de A ne part PAS sur le compte de B
        current = bob
        web.enqueue(MockResponse(code = 200, body = """{"revision":5,"progress":[{"episode_id":7,"position_seconds":10,"duration_seconds":100,"played":false,"updated_at":"2026-12-17T22:01:00Z"}]}"""))
        progress.sync()
        assertEquals(1, web.requestCount)
        val bobReq = web.takeRequest()
        assertEquals("Bearer noz_bob", bobReq.headers["Authorization"])
        assertEquals(10_000L, dao.find(bob.key, 7)?.positionMs)
        assertEquals(5L, dao.revision(bob.key))
        // A n'a pas été touché
        assertEquals(45_000L, dao.find(alice.key, 7)?.positionMs)
        assertTrue(dao.find(alice.key, 7)!!.pending)
        assertNull(dao.revision(alice.key))

        // Retour sur A (avec un nouveau jeton) : son écoute en attente part sur le compte A
        val aliceNewToken = ServerConnection(web.url("/"), "noz_alice_new", account = "alice")
        assertEquals(alice.key, aliceNewToken.key)
        current = aliceNewToken
        web.enqueue(MockResponse(code = 200, body = """{"progress":[{"episode_id":7,"position_seconds":45,"duration_seconds":100,"played":false,"updated_at":"2026-12-17T22:00:00Z"}]}"""))
        web.enqueue(MockResponse(code = 200, body = """{"revision":9,"progress":[]}"""))
        progress.sync()
        val alicePush = web.takeRequest()
        assertEquals("Bearer noz_alice_new", alicePush.headers["Authorization"])
        assertTrue(alicePush.body?.utf8()?.contains("45.0") == true)
        assertFalse(dao.find(alice.key, 7)!!.pending)
        assertEquals(9L, dao.revision(alice.key))
    }

    @Test
    fun `rien n'est envoye ni recu tant que le compte existant n'est pas rattache`() = runBlocking {
        val dao = MultiAccountProgressDao()
        val unmigrated = ServerConnection(web.url("/"), "noz_old", account = null, accountKnown = false)
        val progress = ProgressRepository(ServerAccess(ServerClient()) { unmigrated }, dao) { now }
        progress.save(unmigrated.key, 7, positionMs = 30_000, durationMs = 100_000, played = false)

        progress.sync()
        assertEquals(0, web.requestCount)
        assertTrue(dao.find(unmigrated.key, 7)!!.pending)
    }

    @Test
    fun `migration des donnees existantes vers le premier compte identifie, pas vers un autre compte`() = runBlocking {
        val dao = MultiAccountProgressDao()
        val client = ServerClient()
        val oldConn = ServerConnection(web.url("/"), "noz_alice", account = null, accountKnown = false)
        var current = oldConn
        var settings = AppSettings()
            .withSound(oldConn.serverKey, 4, Sound(trimSilence = true))
            .copy(alerts = AlertSettings().with(oldConn.serverKey, 4, PodcastAlert.Always))

        dao.put(LocalProgress(oldConn.serverKey, 7, 30_000, 100_000, false, now, pending = true))

        // Cas 1 : bascule vers Bob avant rattachement -> Bob ne récupère PAS les données d'Alice
        val bob = ServerConnection(web.url("/"), "noz_bob", account = "bob", accountKnown = true)
        var claimed: String? = null
        val migration = AccountMigration(
            client = client,
            leftovers = MemoryLeftovers(),
            currentConnection = { current },
            legacyAccountName = { null },
            migrateData = { from, to ->
                dao.migrate(from, to)
                settings = settings.migrateServer(from, to)
            },
            claimAccount = { expectedUrl, expectedToken, account ->
                if (current.url == expectedUrl && current.token == expectedToken && !current.accountKnown) {
                    claimed = account
                    current = current.copy(account = account.ifBlank { null }, accountKnown = true)
                    true
                } else {
                    false
                }
            },
        )
        // L'utilisateur bascule vers Bob avant la réponse de /me
        current = bob
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration.runFor(oldConn)
        assertNull(claimed)
        assertNull(dao.find(bob.key, 7))
        assertNotNull(dao.find(oldConn.serverKey, 7))

        // Cas 2 : Alice n'a jamais changé de compte (retour sur Alice après Bob : voir AccountSwitchTest)
        current = oldConn
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration.runFor(oldConn)
        assertEquals("alice", claimed)
        assertTrue(current.accountKnown)
        assertEquals("${oldConn.serverKey}#alice", current.key)
        assertEquals(30_000L, dao.find(current.key, 7)?.positionMs)
        assertNull(dao.find(oldConn.serverKey, 7))
        assertTrue(settings.soundOf(current.key, 4).trimSilence)
        assertEquals(PodcastAlert.Always, settings.alerts.of(current.key, 4))
    }

    @Test
    fun `fichier telecharge par deux comptes reste disponible pour le second quand le premier le retire`() = runBlocking {
        val dao = MultiAccountDownloadDao()
        val files = AudioFiles(folder.root)
        val alice = ServerConnection(web.url("/"), "noz_alice", account = "alice")
        val bob = ServerConnection(web.url("/"), "noz_bob", account = "bob")
        var current = alice
        val downloads = DownloadRepository(
            ServerAccess(ServerClient()) { current }, dao, files, OkHttpClient(), onAdded = {}, now = { 0 },
        )
        val audio = ByteArray(1024) { it.toByte() }
        val card = EpisodeCard(7, 1, "E", "P", null, null, 60_000)

        // Alice télécharge l'épisode 7
        web.enqueue(
            MockResponse.Builder()
                .code(200)
                .setHeader("ETag", "\"v1\"")
                .setHeader("Content-Type", "audio/mpeg")
                .body(Buffer().write(audio))
                .build()
        )
        downloads.add(alice.key, card)
        assertTrue(downloads.run())
        val audioUrl = web.url(AudioFiles.path(7)).toString()
        assertNotNull(files.find(audioUrl))

        // Bob télécharge le même épisode 7 (déjà présent sur disque)
        current = bob
        downloads.add(bob.key, card)
        assertTrue(downloads.run())
        assertEquals(Download.DONE, dao.find(bob.key, 7)?.state)
        assertEquals(1, web.requestCount) // pas besoin de retélécharger le fichier déjà complet

        // Alice retire son téléchargement -> le fichier reste pour Bob
        downloads.remove(alice.key, 7)
        assertNull(dao.find(alice.key, 7))
        assertNotNull(dao.find(bob.key, 7))
        assertNotNull(files.find(audioUrl))

        // Bob retire son téléchargement -> le fichier est supprimé
        downloads.remove(bob.key, 7)
        assertNull(dao.find(bob.key, 7))
        assertNull(files.find(audioUrl))
    }

    @Test
    fun `migration hors ligne via le nom deja memorise et maintien du comportement sur vieux serveur sans me`() = runBlocking {
        val dao = MultiAccountProgressDao()
        val client = ServerClient()
        val oldConn = ServerConnection(web.url("/"), "noz_alice", account = null, accountKnown = false)
        var current = oldConn
        dao.put(LocalProgress(oldConn.serverKey, 9, 15_000, 100_000, false, now, pending = true))

        // Cas 1 : nom déjà connu dans AccountRepository -> migration sans aucune requête réseau
        val offlineMigration = AccountMigration(
            client = client,
            leftovers = MemoryLeftovers(),
            currentConnection = { current },
            legacyAccountName = { "alice" },
            migrateData = { from, to -> dao.migrate(from, to) },
            claimAccount = { url, token, account ->
                if (current.url == url && current.token == token && !current.accountKnown) {
                    current = current.copy(account = account.ifBlank { null }, accountKnown = true)
                    true
                } else false
            },
        )
        offlineMigration.runFor(oldConn)
        assertEquals(0, web.requestCount)
        assertTrue(current.accountKnown)
        assertEquals("${oldConn.serverKey}#alice", current.key)
        assertEquals(15_000L, dao.find(current.key, 9)?.positionMs)

        // Cas 2 : vieux serveur qui renvoie 404 sur /me -> garde serverKey et débloque la synchro
        val legacyConn = ServerConnection(web.url("/"), "noz_vieux", account = null, accountKnown = false)
        current = legacyConn
        dao.put(LocalProgress(legacyConn.serverKey, 12, 20_000, 100_000, false, now, pending = true))
        val legacyMigration = AccountMigration(
            client = client,
            leftovers = MemoryLeftovers(),
            currentConnection = { current },
            legacyAccountName = { null },
            migrateData = { from, to -> dao.migrate(from, to) },
            claimAccount = { url, token, account ->
                if (current.url == url && current.token == token && !current.accountKnown) {
                    current = current.copy(account = account.ifBlank { null }, accountKnown = true)
                    true
                } else false
            },
        )
        web.enqueue(MockResponse(code = 404, body = ""))
        legacyMigration.runFor(legacyConn)
        assertTrue(current.accountKnown)
        assertNull(current.account)
        assertEquals(legacyConn.serverKey, current.key)
        assertEquals(20_000L, dao.find(legacyConn.serverKey, 12)?.positionMs)
    }

    @Test
    fun `idempotence de la migration des donnees apres un crash partiel`() = runBlocking {
        val dao = MultiAccountProgressDao()
        val client = ServerClient()
        val oldConn = ServerConnection(web.url("/"), "noz_alice", account = null, accountKnown = false)
        var current = oldConn
        dao.put(LocalProgress(oldConn.serverKey, 9, 15_000, 100_000, false, now, pending = true))

        var simulateCrashInMigrateData = true
        var migrateDataCalled = 0
        var claimAccountCalled = 0

        val migration = AccountMigration(
            client = client,
            leftovers = MemoryLeftovers(),
            currentConnection = { current },
            legacyAccountName = { null },
            migrateData = { from, to ->
                migrateDataCalled++
                if (simulateCrashInMigrateData) throw IllegalStateException("Crash in migrateData")
                dao.migrate(from, to)
            },
            claimAccount = { url, token, account ->
                claimAccountCalled++
                if (current.url == url && current.token == token && !current.accountKnown) {
                    current = current.copy(account = account.ifBlank { null }, accountKnown = true)
                    true
                } else false
            },
        )

        // Essai 1 : Crash dans migrateData
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration.runFor(oldConn)
        assertEquals(1, migrateDataCalled)
        // Stoppé avant claimAccount si le try/catch l'attrape, mais `runFor` termine silencieusement
        assertEquals(0, claimAccountCalled)
        assertFalse(current.accountKnown)
        assertNotNull(dao.find(oldConn.serverKey, 9))

        // Essai 2 : Succès, et idempotence
        simulateCrashInMigrateData = false
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration.runFor(oldConn)
        assertEquals(2, migrateDataCalled)
        assertEquals(1, claimAccountCalled)
        assertTrue(current.accountKnown)
        assertEquals("${oldConn.serverKey}#alice", current.key)
        assertEquals(15_000L, dao.find(current.key, 9)?.positionMs)
        
        // Essai 3 : Crash dans claimAccount (simulé, avec current reset)
        current = oldConn // On simule qu'on n'a pas pu sauvegarder `current.accountKnown = true`
        dao.migrate("${oldConn.serverKey}#alice", oldConn.serverKey) // Restauration data
        dao.put(LocalProgress(oldConn.serverKey, 9, 15_000, 100_000, false, now, pending = true))
        migrateDataCalled = 0
        claimAccountCalled = 0
        var simulateCrashInClaimAccount = true

        val migration2 = AccountMigration(
            client = client,
            leftovers = MemoryLeftovers(),
            currentConnection = { current },
            legacyAccountName = { null },
            migrateData = { from, to ->
                migrateDataCalled++
                dao.migrate(from, to)
            },
            claimAccount = { url, token, account ->
                claimAccountCalled++
                if (simulateCrashInClaimAccount) throw IllegalStateException("Crash in claimAccount")
                if (current.url == url && current.token == token && !current.accountKnown) {
                    current = current.copy(account = account.ifBlank { null }, accountKnown = true)
                    true
                } else false
            },
        )
        
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration2.runFor(oldConn)
        assertEquals(1, migrateDataCalled)
        assertEquals(1, claimAccountCalled)
        assertFalse(current.accountKnown)
        
        // La DB a bien migré, mais pas l'Account. Idempotence: au prochain coup on relance `migrateData` sans dégât
        simulateCrashInClaimAccount = false
        web.enqueue(MockResponse(code = 200, body = """{"name":"alice","is_admin":true}"""))
        migration2.runFor(oldConn)
        assertEquals(2, migrateDataCalled) // Appelé une deuxième fois
        assertEquals(2, claimAccountCalled) // Succès
        assertTrue(current.accountKnown)
        assertEquals("${oldConn.serverKey}#alice", current.key)
        assertEquals(15_000L, dao.find(current.key, 9)?.positionMs)
    }

    @Test
    fun `relance les telechargements et la synchro au demarrage, au rattachement et au retour sur un compte`() = runBlocking {
        val dao = MultiAccountDownloadDao()
        val files = AudioFiles(folder.root)
        val unmigrated = ServerConnection(web.url("/"), "noz_alice", account = null, accountKnown = false)
        val alice = ServerConnection(web.url("/"), "noz_alice", account = "alice", accountKnown = true)
        val bob = ServerConnection(web.url("/"), "noz_bob", account = "bob", accountKnown = true)
        val states = MutableStateFlow<ConnectionState>(ConnectionState.Loading)

        val downloads = DownloadRepository(
            ServerAccess(ServerClient()) { (states.value as? ConnectionState.Ready)?.connection },
            dao, files, OkHttpClient(), onAdded = {}, now = { 0 },
        )
        val card = EpisodeCard(7, 1, "E", "P", null, null, 60_000)
        dao.put(Download(unmigrated.serverKey, card, Download.WAITING, addedAt = 0))

        var downloadSchedules = 0
        var syncSchedules = 0
        val coordinator = AccountSyncCoordinator(
            hasWaitingDownloads = downloads::hasWaiting,
            scheduleDownloads = { downloadSchedules++ },
            scheduleSync = { syncSchedules++ },
        )
        val watching = launch(Dispatchers.Unconfined) { coordinator.observe(states) }

        // Démarrage avec connexion non encore rattachée : rien ne part trop tôt
        states.value = ConnectionState.Ready(unmigrated)
        assertFalse(downloads.hasWaiting())
        assertEquals(0, downloadSchedules)
        assertEquals(0, syncSchedules)

        // Rattachement vers Alice : synchro et téléchargement en attente repartent aussitôt
        dao.delete(unmigrated.serverKey, 7)
        dao.put(Download(alice.key, card, Download.WAITING, addedAt = 0))
        states.value = ConnectionState.Ready(alice)
        assertEquals(1, syncSchedules)
        assertEquals(1, downloadSchedules)

        // Bascule vers Bob (sans téléchargement en attente) : seule la synchro de Bob part
        states.value = ConnectionState.Ready(bob)
        assertEquals(2, syncSchedules)
        assertEquals(1, downloadSchedules)

        // Retour sur Alice (toujours un téléchargement en attente) : les deux repartent
        states.value = ConnectionState.Ready(alice)
        assertEquals(3, syncSchedules)
        assertEquals(2, downloadSchedules)
        watching.cancel()

        // Démarrage à froid directement sur un compte connu avec un téléchargement en attente
        val coldStates = MutableStateFlow<ConnectionState>(ConnectionState.Ready(alice))
        var coldDownloads = 0
        var coldSyncs = 0
        val coldWatching = launch(Dispatchers.Unconfined) {
            AccountSyncCoordinator(
                hasWaitingDownloads = downloads::hasWaiting,
                scheduleDownloads = { coldDownloads++ },
                scheduleSync = { coldSyncs++ },
            ).observe(coldStates)
        }
        assertEquals(1, coldSyncs)
        assertEquals(1, coldDownloads)
        coldWatching.cancel()
    }
}
