package io.github.antemeri.nozcast.data

import androidx.sqlite.SQLiteConnection
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import io.github.antemeri.nozcast.data.db.MigrationSql
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test

/** Les vraies requ\u00eates de rattachement, sur une vraie base SQLite (et non sur un faux DAO). */
class MigrationSqlTest {
    private lateinit var db: SQLiteConnection
    private val from = "https://nozcast.example.com/"
    private val to = "https://nozcast.example.com/#alice"

    @Before
    fun open() {
        db = BundledSQLiteDriver().open(":memory:")
        db.execSQL(
            "CREATE TABLE progress (server TEXT NOT NULL, episodeId INTEGER NOT NULL, positionMs INTEGER NOT NULL, " +
                "durationMs INTEGER NOT NULL, played INTEGER NOT NULL, updatedAt INTEGER NOT NULL, " +
                "pending INTEGER NOT NULL, marked INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (server, episodeId))"
        )
        db.execSQL(
            "CREATE TABLE download (server TEXT NOT NULL, episodeId INTEGER NOT NULL, podcastId INTEGER NOT NULL, " +
                "title TEXT NOT NULL, podcastTitle TEXT NOT NULL, smallImage TEXT, largeImage TEXT, " +
                "durationMs INTEGER NOT NULL, state TEXT NOT NULL, bytes INTEGER NOT NULL, total INTEGER NOT NULL, " +
                "etag TEXT, addedAt INTEGER NOT NULL, PRIMARY KEY (server, episodeId))"
        )
    }

    @After
    fun close() = db.close()

    /** Lie `:from` et `:to` comme Room : le num\u00e9ro suit la premi\u00e8re apparition du nom. */
    private fun run(sql: String) {
        val names = Regex(":(\\w+)").findAll(sql).map { it.groupValues[1] }.distinct().toList()
        db.prepare(sql).use { statement ->
            names.forEachIndexed { i, name -> statement.bindText(i + 1, if (name == "from") from else to) }
            statement.step()
        }
    }

    private fun progress(server: String, id: Long, position: Long, at: Long, pending: Boolean) = db.execSQL(
        "INSERT INTO progress VALUES ('$server', $id, $position, 100000, 0, $at, ${if (pending) 1 else 0}, 0)"
    )

    private fun rows(): List<String> = db.prepare("SELECT server, episodeId, positionMs, updatedAt, pending FROM progress ORDER BY server, episodeId").use {
        buildList {
            while (it.step()) add("${it.getText(0)}|${it.getLong(1)}|${it.getLong(2)}|${it.getLong(3)}|${it.getLong(4)}")
        }
    }

    private fun migrate() {
        run(MigrationSql.PROGRESS_COPY)
        run(MigrationSql.PROGRESS_DELETE)
    }

    @Test
    fun `une ecoute plus recente et en attente sous l'ancienne cle n'est pas perdue`() {
        progress(from, 7, position = 90_000, at = 2_000, pending = true)
        progress(to, 7, position = 10_000, at = 1_000, pending = false)
        migrate()
        assertEquals(listOf("$to|7|90000|2000|1"), rows())
    }

    @Test
    fun `une ligne plus recente sous la nouvelle cle est gardee`() {
        progress(from, 7, position = 10_000, at = 1_000, pending = true)
        progress(to, 7, position = 90_000, at = 2_000, pending = false)
        migrate()
        assertEquals(listOf("$to|7|90000|2000|0"), rows())
    }

    @Test
    fun `les lignes sans conflit passent, et relancer la migration donne le meme resultat`() {
        progress(from, 1, position = 5_000, at = 500, pending = true)
        progress(from, 2, position = 6_000, at = 600, pending = false)
        progress(to, 3, position = 7_000, at = 700, pending = false)
        migrate()
        val once = rows()
        assertEquals(listOf("$to|1|5000|500|1", "$to|2|6000|600|0", "$to|3|7000|700|0"), once)
        migrate()
        assertEquals(once, rows())
    }

    @Test
    fun `une copie terminee sous l'ancienne cle gagne sur une copie en attente`() {
        db.execSQL("INSERT INTO download VALUES ('$from', 7, 1, 'E', 'P', NULL, NULL, 60000, 'done', 10, 10, 'a', 1)")
        db.execSQL("INSERT INTO download VALUES ('$to', 7, 1, 'E', 'P', NULL, NULL, 60000, 'waiting', 0, 0, NULL, 2)")
        run(MigrationSql.DOWNLOAD_COPY)
        run(MigrationSql.DOWNLOAD_DELETE)
        val states = db.prepare("SELECT server, state FROM download").use {
            buildList { while (it.step()) add("${it.getText(0)}|${it.getText(1)}") }
        }
        assertEquals(listOf("$to|done"), states)
    }
}
