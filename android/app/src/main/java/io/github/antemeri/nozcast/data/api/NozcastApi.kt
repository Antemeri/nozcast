package io.github.antemeri.nozcast.data.api

import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.Headers
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query

/** Routes du serveur utilisées par l'appli. Retrofit écrit le code des requêtes tout seul. */
interface NozcastApi {
    /** Le compte du jeton. Un serveur plus ancien répond 404 : l'appli suppose alors un administrateur. */
    @GET("api/v1/me")
    suspend fun me(): Me

    @PATCH("api/v1/me/settings")
    suspend fun updateMeSettings(@Body settings: MeSettingsPatch): Me

    @GET("api/v1/status")
    suspend fun status(): ServerStatus

    @GET("api/v1/podcasts")
    suspend fun podcasts(): PodcastList

    @GET("api/v1/podcasts/{id}")
    suspend fun podcast(@Path("id") id: Long): Podcast

    /**
     * S'abonne au podcast de cette adresse : celle de son flux, de sa page Apple Podcasts ou de son site. S'il est
     * déjà suivi, le serveur le redonne sans rien changer. Il laisse une minute à un flux, et plus à une page.
     */
    @Headers("$PATIENCE: 90")
    @POST("api/v1/podcasts")
    suspend fun addPodcast(@Body podcast: NewPodcast): Podcast

    /** S'abonne à un podcast déjà connu du serveur. */
    @POST("api/v1/podcasts/{id}/subscribe")
    suspend fun subscribePodcast(@Path("id") id: Long): Podcast

    /** Plus de vérification du flux ni de téléchargement ; ce qui est téléchargé reste. */
    @POST("api/v1/podcasts/{id}/unsubscribe")
    suspend fun unsubscribePodcast(@Path("id") id: Long): Podcast

    @POST("api/v1/podcasts/{id}/refresh")
    suspend fun refreshPodcast(@Path("id") id: Long): Podcast

    @POST("api/v1/podcasts/{id}/favorite")
    suspend fun favoritePodcast(@Path("id") id: Long): Podcast

    @DELETE("api/v1/podcasts/{id}/favorite")
    suspend fun unfavoritePodcast(@Path("id") id: Long): Podcast

    @PATCH("api/v1/podcasts/{id}/settings")
    suspend fun updateSettings(@Path("id") id: Long, @Body settings: PodcastSettings): Podcast

    @PATCH("api/v1/podcasts/{id}/preferences")
    suspend fun updatePodcastPreferences(@Path("id") id: Long, @Body prefs: PodcastPreferencesPatch): Podcast

    @POST("api/v1/podcasts/{id}/mark-older-played")
    suspend fun markOlderPlayed(@Path("id") id: Long, @Body body: MarkOlderRequest): MarkedCount

    /** Met dans la file du serveur tous les épisodes pas encore téléchargés. */
    @POST("api/v1/podcasts/{id}/download-all")
    suspend fun downloadAll(@Path("id") id: Long): QueuedCount

    @GET("api/v1/podcasts/{id}/groups")
    suspend fun groups(@Path("id") id: Long): GroupList

    /** Annuaire de podcasts (Apple, fyyd, Podcast Index), interrogé par le serveur. */
    @GET("api/v1/directory")
    suspend fun directory(
        @Query("q") words: String,
        @Query("source") source: String? = null,
    ): DirectoryList

    @GET("api/v1/explore")
    suspend fun explore(
        @Query("country") country: String? = null,
        @Query("category") category: String? = null,
    ): ExploreResponse

    @GET("api/v1/explore/episodes")
    suspend fun exploreEpisodes(@Query("country") country: String? = null): ExploreEpisodesResponse

    /** Charge un podcast pour l'explorer et l'écouter sans s'y abonner. */
    @Headers("$PATIENCE: 90")
    @POST("api/v1/explore/preview")
    suspend fun previewPodcast(@Body podcast: NewPodcast): Podcast

    @GET("api/v1/stats")
    suspend fun stats(@Query("period") period: String = "30d"): ListeningStats

    /** Un paramètre null n'est pas envoyé. */
    @GET("api/v1/episodes")
    suspend fun episodes(
        @Query("podcast_id") podcastId: Long? = null,
        @Query("group_id") groupId: Long? = null,
        @Query("state") state: String? = null,
        @Query("listening") listening: String? = null,
        @Query("search") search: String? = null,
        @Query("order") order: String? = null,
        @Query("subscribed") subscribed: Boolean? = null,
        @Query("favorite") favorite: Boolean? = null,
        @Query("inbox") inbox: Boolean? = null,
        @Query("dismissed") dismissed: Boolean? = null,
        @Query("folder_id") folderId: Long? = null,
        @Query("since_days") sinceDays: Int? = null,
        @Query("limit") limit: Int,
        @Query("offset") offset: Int = 0,
    ): EpisodeList

    @POST("api/v1/episodes/batch")
    suspend fun batchEpisodes(@Body body: BatchEpisodesRequest): BatchUpdatedCount

    @POST("api/v1/episodes/inbox/dismiss-all")
    suspend fun dismissAllInbox(@Query("since_days") sinceDays: Int? = null): DismissedCount

    @POST("api/v1/episodes/{id}/dismiss")
    suspend fun dismissEpisode(@Path("id") id: Long): Episode

    @DELETE("api/v1/episodes/{id}/dismiss")
    suspend fun undismissEpisode(@Path("id") id: Long): Episode

    @GET("api/v1/episodes/{id}")
    suspend fun episode(@Path("id") id: Long): Episode

    @GET("api/v1/bookmarks")
    suspend fun allBookmarks(@Query("q") query: String? = null): BookmarkList

    @GET("api/v1/episodes/{id}/bookmarks")
    suspend fun episodeBookmarks(@Path("id") id: Long): BookmarkList

    @POST("api/v1/episodes/{id}/bookmarks")
    suspend fun addBookmark(@Path("id") id: Long, @Body bookmark: NewBookmark): Bookmark

    @DELETE("api/v1/bookmarks/{id}")
    suspend fun deleteBookmark(@Path("id") id: Long)

    @GET("api/v1/episodes/{id}/chapters")
    suspend fun chapters(@Path("id") id: Long): ChapterList

    @Headers("$PATIENCE: 90")
    @GET("api/v1/episodes/{id}/waveform")
    suspend fun waveform(@Path("id") id: Long): Waveform

    @GET("api/v1/episodes/{id}/transcript")
    suspend fun transcript(@Path("id") id: Long): TranscriptList

    /** Répond avec les positions retenues : les siennes si elles sont plus récentes. */
    @POST("api/v1/progress")
    suspend fun sendProgress(@Body progress: ProgressList): ProgressList

    /** Positions changées depuis cette révision, 0 pour toutes. */
    @GET("api/v1/progress")
    suspend fun progressSince(@Query("since") revision: Long): ProgressChanges

    @GET("api/v1/queue")
    suspend fun queue(): EpisodeList

    /** Ajoute un épisode à la file, ou l'y déplace. */
    @POST("api/v1/queue")
    suspend fun enqueue(@Body episode: QueuedEpisode)

    @DELETE("api/v1/queue/{id}")
    suspend fun dequeue(@Path("id") id: Long)

    /** Remplace toute la file. */
    @PUT("api/v1/queue")
    suspend fun replaceQueue(@Body order: QueueOrder)

    // --- Playlists ---

    @GET("api/v1/playlists")
    suspend fun playlists(): PlaylistList

    @POST("api/v1/playlists")
    suspend fun createPlaylist(@Body name: PlaylistName): Playlist

    @GET("api/v1/playlists/{id}")
    suspend fun playlist(@Path("id") id: Long): PlaylistDetail

    @PATCH("api/v1/playlists/{id}")
    suspend fun renamePlaylist(@Path("id") id: Long, @Body name: PlaylistName): Playlist

    @DELETE("api/v1/playlists/{id}")
    suspend fun deletePlaylist(@Path("id") id: Long)

    @POST("api/v1/playlists/{id}/episodes")
    suspend fun addToPlaylist(@Path("id") id: Long, @Body episode: PlaylistEpisode)

    @DELETE("api/v1/playlists/{id}/episodes/{episodeId}")
    suspend fun removeFromPlaylist(@Path("id") id: Long, @Path("episodeId") episodeId: Long)

    @PUT("api/v1/playlists/{id}/episodes")
    suspend fun replacePlaylist(@Path("id") id: Long, @Body order: QueueOrder)

    // --- Dossiers personnels ---

    @GET("api/v1/folders")
    suspend fun folders(): FolderList

    @POST("api/v1/folders")
    suspend fun createFolder(@Body name: FolderName): Folder

    @GET("api/v1/folders/{id}")
    suspend fun folder(@Path("id") id: Long): FolderDetail

    @PATCH("api/v1/folders/{id}")
    suspend fun renameFolder(@Path("id") id: Long, @Body name: FolderName): Folder

    @DELETE("api/v1/folders/{id}")
    suspend fun deleteFolder(@Path("id") id: Long)

    @PUT("api/v1/folders/{id}/podcasts")
    suspend fun replaceFolderPodcasts(@Path("id") id: Long, @Body body: FolderPodcastIds)

    @POST("api/v1/folders/{id}/podcasts")
    suspend fun addPodcastToFolder(@Path("id") id: Long, @Body body: FolderPodcast)

    @DELETE("api/v1/folders/{id}/podcasts/{podcastId}")
    suspend fun removePodcastFromFolder(@Path("id") id: Long, @Path("podcastId") podcastId: Long)
}
