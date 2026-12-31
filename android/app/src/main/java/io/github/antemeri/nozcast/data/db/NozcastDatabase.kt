package io.github.antemeri.nozcast.data.db

import android.content.Context
import androidx.room3.AutoMigration
import androidx.room3.ColumnInfo
import androidx.room3.Dao
import androidx.room3.Database
import androidx.room3.DeleteColumn
import androidx.room3.Embedded
import androidx.room3.Entity
import androidx.room3.Insert
import androidx.room3.PrimaryKey
import androidx.room3.Query
import androidx.room3.Room
import androidx.room3.RoomDatabase
import androidx.room3.Transaction
import androidx.room3.Upsert
import androidx.room3.migration.AutoMigrationSpec
import androidx.sqlite.driver.AndroidSQLiteDriver
import kotlinx.coroutines.flow.Flow
import kotlinx.serialization.Serializable

// Room : une base SQLite sur le téléphone. Chaque classe « @Entity » est une table, et Room
// écrit le code des requêtes à la compilation, en vérifiant le SQL au passage.

/**
 * Position d'écoute connue du téléphone. Elle est rangée par serveur : une position du serveur
 * de dev ne doit jamais partir vers un autre, où le même numéro désigne un autre épisode.
 */
@Entity(tableName = "progress", primaryKeys = ["server", "episodeId"])
data class LocalProgress(
    val server: String,
    val episodeId: Long,
    val positionMs: Long,
    val durationMs: Long,
    val played: Boolean,
    /** Millisecondes depuis 1970. La date la plus récente gagne. */
    val updatedAt: Long,
    /** Vrai tant que le serveur ne l'a pas reçue. */
    val pending: Boolean,
    /** « Marquer comme écouté » (ou non), et non une écoute : le serveur ne la compte pas dans les statistiques. */
    @ColumnInfo(defaultValue = "0") val marked: Boolean = false,
)

/** Dernier épisode lancé, pour le reprendre après un redémarrage, même sans réseau. */
@Entity(tableName = "last_episode")
data class LastEpisode(
    @PrimaryKey val server: String,
    val episodeId: Long,
    val podcastId: Long,
    val title: String,
    val podcastTitle: String,
    val smallImage: String?,
    val largeImage: String?,
    val durationMs: Long,
)

/** Vitesse choisie pour un podcast. Sans ligne, la lecture est à vitesse normale. */
@Entity(tableName = "podcast_speed", primaryKeys = ["server", "podcastId"])
data class PodcastSpeed(val server: String, val podcastId: Long, val speed: Float)

/**
 * Dernière réponse reçue du serveur pour une page de l'appli, gardée telle quelle en JSON. Elle
 * s'affiche tout de suite au prochain passage, et reste lisible sans réseau.
 */
@Entity(tableName = "saved_page", primaryKeys = ["server", "name"])
data class SavedPage(
    val server: String,
    val name: String,
    val json: String,
    /** Millisecondes depuis 1970. */
    val savedAt: Long,
)

/** Jusqu'où le téléphone a lu les positions du serveur. */
@Entity(tableName = "progress_revision")
data class ProgressRevision(@PrimaryKey val server: String, val revision: Long)

/** De quoi afficher et lancer un épisode sans demander au serveur. */
@Serializable
data class EpisodeCard(
    val episodeId: Long,
    val podcastId: Long,
    val title: String,
    val podcastTitle: String,
    val smallImage: String?,
    val largeImage: String?,
    val durationMs: Long,
)

/** Une ligne de la file d'attente. « @Embedded » range les champs de la carte dans la même table. */
@Entity(tableName = "queue_item", primaryKeys = ["server", "episodeId"])
data class QueueItem(
    val server: String,
    val position: Int,
    /** Faux si le serveur ne peut pas donner l'audio. */
    val playable: Boolean,
    @Embedded val episode: EpisodeCard,
)

/** Changement de la file fait sur le téléphone, à rejouer sur le serveur. */
@Entity(tableName = "queue_change")
data class QueueChange(
    @PrimaryKey(autoGenerate = true) val id: Long = 0,
    val server: String,
    val kind: String,
    /** Numéros d'épisodes séparés par des virgules. */
    val episodes: String,
)

/** Épisode gardé sur le téléphone, ou en train d'arriver. */
@Entity(tableName = "download", primaryKeys = ["server", "episodeId"])
data class Download(
    val server: String,
    @Embedded val episode: EpisodeCard,
    val state: String,
    val bytes: Long = 0,
    /** Taille du fichier, 0 tant qu'elle est inconnue. */
    val total: Long = 0,
    /** Empreinte du fichier donnée par le serveur : on ne complète jamais un fichier qui a changé. */
    val etag: String? = null,
    val addedAt: Long,
) {
    companion object {
        const val WAITING = "waiting"
        const val DONE = "done"
        const val FAILED = "failed"
        const val NO_SPACE = "no_space"
    }
}

@Dao
interface QueueDao {
    @Query("SELECT * FROM queue_item WHERE server = :server ORDER BY position")
    fun watch(server: String): Flow<List<QueueItem>>

    @Query("SELECT * FROM queue_item WHERE server = :server ORDER BY position")
    suspend fun items(server: String): List<QueueItem>

    @Query("DELETE FROM queue_item WHERE server = :server")
    suspend fun clear(server: String)

    @Insert
    suspend fun insert(items: List<QueueItem>)

    @Insert
    suspend fun insert(change: QueueChange)

    @Query("SELECT * FROM queue_change WHERE server = :server ORDER BY id")
    suspend fun changes(server: String): List<QueueChange>

    @Query("DELETE FROM queue_change WHERE id = :id")
    suspend fun forget(id: Long)

    // @Transaction : tout est écrit, ou rien. Une coupure ne laisse jamais une file à moitié faite.

    @Transaction
    suspend fun apply(change: QueueChange, items: List<QueueItem>) {
        insert(change)
        clear(change.server)
        insert(items)
    }

    /** Prend la file du serveur, sauf si un changement fait entre-temps attend encore de partir. */
    @Transaction
    suspend fun replace(server: String, items: List<QueueItem>) {
        if (changes(server).isNotEmpty()) return
        clear(server)
        insert(items)
    }
}

@Dao
interface DownloadDao {
    @Query("SELECT * FROM download WHERE server = :server ORDER BY addedAt DESC")
    fun watch(server: String): Flow<List<Download>>

    @Query("SELECT * FROM download WHERE server = :server AND episodeId = :episodeId")
    suspend fun find(server: String, episodeId: Long): Download?

    @Query("SELECT * FROM download WHERE server = :server AND state = 'waiting' ORDER BY addedAt")
    suspend fun waiting(server: String): List<Download>

    @Upsert
    suspend fun put(download: Download)

    /** Renvoie 0 si l'épisode a été retiré entre-temps. */
    @Query(
        "UPDATE download SET state = :state, bytes = :bytes, total = :total, etag = :etag " +
            "WHERE server = :server AND episodeId = :episodeId"
    )
    suspend fun update(
        server: String, episodeId: Long, state: String, bytes: Long, total: Long, etag: String?,
    ): Int

    @Query("DELETE FROM download WHERE server = :server AND episodeId = :episodeId")
    suspend fun delete(server: String, episodeId: Long)

    /** Nombre de comptes sur ce serveur qui gardent encore une copie locale de cet épisode. */
    @Query(
        "SELECT COUNT(*) FROM download WHERE " +
            "(server = :serverKey OR substr(server, 1, length(:serverPrefix)) = :serverPrefix) " +
            "AND episodeId = :episodeId"
    )
    suspend fun countForServer(serverKey: String, serverPrefix: String, episodeId: Long): Int
}

@Dao
interface ProgressDao {
    /** Les plus récentes d'abord. Un Flow réémet la liste à chaque changement de la table. */
    @Query("SELECT * FROM progress WHERE server = :server ORDER BY updatedAt DESC LIMIT :limit")
    fun watch(server: String, limit: Int): Flow<List<LocalProgress>>

    @Query("SELECT * FROM progress WHERE server = :server AND episodeId = :episodeId")
    suspend fun find(server: String, episodeId: Long): LocalProgress?

    @Query("SELECT * FROM progress WHERE server = :server AND pending = 1 ORDER BY updatedAt LIMIT :limit")
    suspend fun pending(server: String, limit: Int): List<LocalProgress>

    /** Ajoute la ligne, ou remplace celle du même épisode. */
    @Upsert
    suspend fun put(progress: LocalProgress)

    @Query("SELECT revision FROM progress_revision WHERE server = :server")
    suspend fun revision(server: String): Long?

    @Upsert
    suspend fun put(revision: ProgressRevision)
}

@Dao
interface LastEpisodeDao {
    @Query("SELECT * FROM last_episode WHERE server = :server")
    suspend fun find(server: String): LastEpisode?

    @Upsert
    suspend fun put(episode: LastEpisode)
}

@Dao
interface PodcastSpeedDao {
    @Query("SELECT * FROM podcast_speed WHERE server = :server")
    fun watch(server: String): Flow<List<PodcastSpeed>>

    @Query("SELECT speed FROM podcast_speed WHERE server = :server AND podcastId = :podcastId")
    suspend fun find(server: String, podcastId: Long): Float?

    @Upsert
    suspend fun put(speed: PodcastSpeed)
}

@Dao
interface SavedPageDao {
    @Query("SELECT json FROM saved_page WHERE server = :server AND name = :name")
    suspend fun find(server: String, name: String): String?

    @Upsert
    suspend fun put(page: SavedPage)

    /** Ne garde que les pages les plus récentes : la base ne grossit pas sans fin. */
    @Query(
        "DELETE FROM saved_page WHERE server = :server AND name NOT IN " +
            "(SELECT name FROM saved_page WHERE server = :server ORDER BY savedAt DESC LIMIT :keep)"
    )
    suspend fun trim(server: String, keep: Int)
}

/**
 * SQL de rattachement des données d'une ancienne clé serveur (`from`) à la clé du compte (`to`). En constantes
 * pour que les tests exécutent exactement ces requêtes sur une vraie base SQLite.
 * En cas de conflit, la ligne la plus récente (ou la plus avancée) gagne, avec son état « en attente » :
 * une écoute n'est jamais perdue.
 */
object MigrationSql {
    const val PROGRESS_COPY =
        "INSERT OR REPLACE INTO progress (server, episodeId, positionMs, durationMs, played, updatedAt, pending, marked) " +
            "SELECT :to, o.episodeId, o.positionMs, o.durationMs, o.played, o.updatedAt, o.pending, o.marked " +
            "FROM progress o WHERE o.server = :from AND NOT EXISTS (" +
            "SELECT 1 FROM progress n WHERE n.server = :to AND n.episodeId = o.episodeId AND (" +
            "n.updatedAt > o.updatedAt OR (n.updatedAt = o.updatedAt AND (n.pending = 1 OR o.pending = 0))))"

    const val DOWNLOAD_COPY =
        "INSERT OR REPLACE INTO download (server, episodeId, podcastId, title, podcastTitle, smallImage, largeImage, " +
            "durationMs, state, bytes, total, etag, addedAt) " +
            "SELECT :to, o.episodeId, o.podcastId, o.title, o.podcastTitle, o.smallImage, o.largeImage, " +
            "o.durationMs, o.state, o.bytes, o.total, o.etag, o.addedAt " +
            "FROM download o WHERE o.server = :from AND NOT EXISTS (" +
            "SELECT 1 FROM download n WHERE n.server = :to AND n.episodeId = o.episodeId AND NOT (" +
            "o.state = 'done' AND n.state <> 'done'))"

    const val PROGRESS_DELETE = "DELETE FROM progress WHERE server = :from"
    const val DOWNLOAD_DELETE = "DELETE FROM download WHERE server = :from"
}

@Dao
interface AccountMigrationDao {
    @Query(MigrationSql.PROGRESS_COPY)
    suspend fun copyProgress(from: String, to: String)

    @Query(MigrationSql.PROGRESS_DELETE)
    suspend fun clearProgress(from: String)

    @Query("UPDATE OR IGNORE last_episode SET server = :to WHERE server = :from")
    suspend fun moveLastEpisode(from: String, to: String)

    @Query("DELETE FROM last_episode WHERE server = :from")
    suspend fun clearLastEpisode(from: String)

    @Query("UPDATE OR IGNORE podcast_speed SET server = :to WHERE server = :from")
    suspend fun movePodcastSpeed(from: String, to: String)

    @Query("DELETE FROM podcast_speed WHERE server = :from")
    suspend fun clearPodcastSpeed(from: String)

    @Query("UPDATE OR IGNORE saved_page SET server = :to WHERE server = :from")
    suspend fun moveSavedPage(from: String, to: String)

    @Query("DELETE FROM saved_page WHERE server = :from")
    suspend fun clearSavedPage(from: String)

    @Query("UPDATE OR IGNORE progress_revision SET server = :to WHERE server = :from")
    suspend fun moveProgressRevision(from: String, to: String)

    @Query("DELETE FROM progress_revision WHERE server = :from")
    suspend fun clearProgressRevision(from: String)

    @Query("UPDATE OR IGNORE queue_item SET server = :to WHERE server = :from")
    suspend fun moveQueueItem(from: String, to: String)

    @Query("DELETE FROM queue_item WHERE server = :from")
    suspend fun clearQueueItem(from: String)

    @Query("UPDATE queue_change SET server = :to WHERE server = :from")
    suspend fun moveQueueChange(from: String, to: String)

    @Query(MigrationSql.DOWNLOAD_COPY)
    suspend fun copyDownload(from: String, to: String)

    @Query(MigrationSql.DOWNLOAD_DELETE)
    suspend fun clearDownload(from: String)

    /** Rattache les données rangées par adresse seule (`from`) au compte identifié (`to`). */
    @Transaction
    suspend fun migrateServer(from: String, to: String) {
        if (from == to) return
        copyProgress(from, to); clearProgress(from)
        moveLastEpisode(from, to); clearLastEpisode(from)
        movePodcastSpeed(from, to); clearPodcastSpeed(from)
        moveSavedPage(from, to); clearSavedPage(from)
        moveProgressRevision(from, to); clearProgressRevision(from)
        moveQueueItem(from, to); clearQueueItem(from)
        moveQueueChange(from, to)
        copyDownload(from, to); clearDownload(from)
    }
}

/**
 * Passage de la version 1 à la 2 : Room ajoute les nouvelles tables et retire l'ancienne vitesse
 * unique, sans toucher aux positions d'écoute.
 */
@DeleteColumn(tableName = "last_episode", columnName = "speed")
class DropSingleSpeed : AutoMigrationSpec

@Database(
    entities = [
        LocalProgress::class, LastEpisode::class, PodcastSpeed::class, SavedPage::class,
        QueueItem::class, QueueChange::class, Download::class, ProgressRevision::class,
    ],
    version = 4,
    autoMigrations = [
        AutoMigration(from = 1, to = 2, spec = DropSingleSpeed::class),
        AutoMigration(from = 2, to = 3), // quatre tables de plus
        AutoMigration(from = 3, to = 4), // progress.marked
    ],
)
abstract class NozcastDatabase : RoomDatabase() {
    abstract fun progress(): ProgressDao
    abstract fun lastEpisode(): LastEpisodeDao
    abstract fun podcastSpeed(): PodcastSpeedDao
    abstract fun savedPages(): SavedPageDao
    abstract fun queue(): QueueDao
    abstract fun downloads(): DownloadDao
    abstract fun migration(): AccountMigrationDao

    companion object {
        fun open(context: Context): NozcastDatabase =
            Room.databaseBuilder<NozcastDatabase>(context, "nozcast.db")
                .setDriver(AndroidSQLiteDriver()) // le SQLite fourni par Android
                .build()
    }
}
