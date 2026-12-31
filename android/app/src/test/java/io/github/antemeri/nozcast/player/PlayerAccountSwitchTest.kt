package io.github.antemeri.nozcast.player

import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import io.github.antemeri.nozcast.data.api.ServerAccess
import io.github.antemeri.nozcast.data.api.ServerClient
import io.github.antemeri.nozcast.data.db.LocalProgress
import io.github.antemeri.nozcast.data.db.ProgressDao
import io.github.antemeri.nozcast.data.db.ProgressRevision
import io.github.antemeri.nozcast.data.repository.ProgressRepository
import io.github.antemeri.nozcast.settings.ConnectionState
import io.github.antemeri.nozcast.settings.ServerConnection
import io.github.antemeri.nozcast.settings.parseServerUrl
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.lang.reflect.Proxy

private class TestProgressDao : ProgressDao {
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
            val existing = rows[to to row.episodeId]
            if (existing == null || row.updatedAt > existing.updatedAt) {
                rows[to to row.episodeId] = row.copy(server = to)
            }
        }
    }
}

class PlayerAccountSwitchTest {
    // Sur JVM pur (sans android.os.Bundle), on porte la clé serveur dans station de MediaMetadata.
    private val serverOf: (MediaItem) -> String? = { it.mediaMetadata.station?.toString() }
    private val withServer: (MediaItem, String) -> MediaItem = { item, key ->
        item.buildUpon()
            .setMediaMetadata(item.mediaMetadata.buildUpon().setStation(key).build())
            .build()
    }

    private fun episodeItem(id: Long, serverKey: String, durationMs: Long = 120_000L): MediaItem =
        MediaItem.Builder()
            .setMediaId(id.toString())
            .setMediaMetadata(
                MediaMetadata.Builder()
                    .setStation(serverKey)
                    .setDurationMs(durationMs)
                    .build()
            )
            .build()

    @Test
    fun `un simple rattachement continue la lecture, met a jour KEY_SERVER et n'ecrit plus sous l'ancienne cle`() = runBlocking {
        val url = parseServerUrl("http://127.0.0.1:1")!!
        val unmigrated = ServerConnection(url, "noz_alice", account = null, accountKnown = false)
        val claimedAlice = ServerConnection(url, "noz_alice", account = "alice", accountKnown = true)
        val bob = ServerConnection(url, "noz_bob", account = "bob", accountKnown = true)

        val states = MutableStateFlow<ConnectionState>(ConnectionState.Ready(unmigrated))
        val dao = TestProgressDao()
        var clock = 1_000L
        val progress = ProgressRepository(
            ServerAccess(ServerClient()) { (states.value as? ConnectionState.Ready)?.connection },
            dao,
        ) { clock++ }

        val items = mutableListOf(
            episodeItem(7, unmigrated.key),
            episodeItem(8, unmigrated.key),
        )
        var playing = true
        var positionMs = 15_000L
        var stoppedCount = 0
        var clearedCount = 0
        val listeners = mutableListOf<Player.Listener>()

        val player = Proxy.newProxyInstance(Player::class.java.classLoader, arrayOf(Player::class.java)) { _, method, args ->
            when (method.name) {
                "getCurrentMediaItem" -> items.firstOrNull()
                "getMediaItemCount" -> items.size
                "getMediaItemAt" -> items[args[0] as Int]
                "replaceMediaItem" -> { items[args[0] as Int] = args[1] as MediaItem }
                "getCurrentPosition" -> positionMs
                "getDuration" -> 120_000L
                "isPlaying" -> playing
                "getPlayWhenReady" -> playing
                "addListener" -> listeners += args[0] as Player.Listener
                "removeListener" -> listeners -= args[0] as Player.Listener
                "stop" -> {
                    stoppedCount++
                    if (playing) {
                        playing = false
                        listeners.toList().forEach { it.onIsPlayingChanged(false) }
                    }
                    Unit
                }
                "clearMediaItems" -> {
                    clearedCount++
                    items.clear()
                }
                else -> error("Appel inattendu : ${method.name}")
            }.let { if (method.returnType == Void.TYPE) null else it }
        } as Player

        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        try {
            val recorder = ProgressRecorder(
                player = player,
                scope = scope,
                progress = progress,
                onUnsent = {},
                onFinished = { _, _ -> },
                onLeft = { _, _ -> },
                serverOf = serverOf,
                withServer = withServer,
            )
            player.addListener(recorder)
            // Démarre l'écoute sous l'ancienne clé
            recorder.onIsPlayingChanged(true)

            val following = scope.launch {
                followPlayerAccount(
                    states = states,
                    player = player,
                    recorder = recorder,
                    serverOf = serverOf,
                    withServer = withServer,
                    onRetagged = { from, to -> dao.migrate(from, to) },
                )
            }

            // Saut pendant que la clé est encore non rattachée
            positionMs = 25_000L
            val info = Player.PositionInfo(null, 0, items[0], null, 0, positionMs, positionMs, -1, -1)
            recorder.onPositionDiscontinuity(info, info, Player.DISCONTINUITY_REASON_SEEK)
            assertEquals(25_000L, dao.find(unmigrated.key, 7)?.positionMs)

            // Rattachement vers Alice : la lecture continue, les épisodes chargés prennent la nouvelle clé
            dao.migrate(unmigrated.key, claimedAlice.key)
            states.value = ConnectionState.Ready(claimedAlice)

            assertTrue("La lecture ne doit pas s'arrêter au rattachement", playing)
            assertEquals(0, stoppedCount)
            assertEquals(0, clearedCount)
            assertEquals(2, items.size)
            assertEquals(claimedAlice.key, serverOf(items[0]))
            assertEquals(claimedAlice.key, serverOf(items[1]))

            // L'écoute continue puis met en pause : écrit uniquement sous url#alice, rien sous url
            positionMs = 42_000L
            playing = false
            recorder.onIsPlayingChanged(false)
            assertNull("Aucune position ne doit être écrite sous l'ancienne clé", dao.find(unmigrated.key, 7))
            assertEquals(42_000L, dao.find(claimedAlice.key, 7)?.positionMs)

            // Relance la lecture puis bascule vers un vrai autre compte (Bob) : arrêt et vidage du lecteur
            playing = true
            recorder.onIsPlayingChanged(true)
            positionMs = 55_000L
            states.value = ConnectionState.Ready(bob)

            assertFalse(playing)
            assertEquals(1, stoppedCount)
            assertEquals(1, clearedCount)
            assertTrue(items.isEmpty())
            // La dernière position d'Alice est restée chez Alice, pas chez Bob ni sous l'ancienne clé
            assertEquals(55_000L, dao.find(claimedAlice.key, 7)?.positionMs)
            assertNull(dao.find(bob.key, 7))
            assertNull(dao.find(unmigrated.key, 7))

            recorder.stop()
            following.cancel()
        } finally {
            scope.cancel()
        }
    }

    @Test
    fun `un disque plein pendant le rattachement n'arrete pas le suivi du compte`() = runBlocking {
        val url = parseServerUrl("http://127.0.0.1:1")!!
        val unmigrated = ServerConnection(url, "noz_alice", account = null, accountKnown = false)
        val states = MutableStateFlow<ConnectionState>(ConnectionState.Ready(unmigrated))
        var stopped = 0
        val player = Proxy.newProxyInstance(Player::class.java.classLoader, arrayOf(Player::class.java)) { _, method, _ ->
            when (method.name) {
                "getMediaItemCount" -> 0
                "stop" -> { stopped++; null }
                "clearMediaItems" -> null
                else -> error("Appel inattendu : ${method.name}")
            }
        } as Player
        var crash: Throwable? = null
        val scope = CoroutineScope(
            SupervisorJob() + Dispatchers.Unconfined + CoroutineExceptionHandler { _, e -> crash = e },
        )
        try {
            scope.launch {
                followPlayerAccount(states, player, onRetagged = { _, _ -> throw IOException("disque plein") })
            }
            states.value = ConnectionState.Ready(ServerConnection(url, "noz_alice", account = "alice"))
            assertNull(crash)
            states.value = ConnectionState.Ready(ServerConnection(url, "noz_bob", account = "bob"))
            assertEquals("Un vrai changement de compte arrête toujours la lecture", 1, stopped)
        } finally {
            scope.cancel()
        }
    }
}
