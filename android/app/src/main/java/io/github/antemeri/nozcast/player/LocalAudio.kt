package io.github.antemeri.nozcast.player

import androidx.annotation.OptIn
import androidx.core.net.toUri
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.ResolvingDataSource
import io.github.antemeri.nozcast.data.repository.AudioFiles

/**
 * Remplace l'adresse du serveur par le fichier du téléphone quand il existe. Le choix se refait à
 * chaque ouverture : supprimer la copie pendant l'écoute ne coupe donc pas la lecture.
 */
@OptIn(UnstableApi::class)
class LocalAudio(private val files: AudioFiles) : ResolvingDataSource.Resolver {
    override fun resolveDataSpec(dataSpec: DataSpec): DataSpec =
        files.find(dataSpec.uri.toString())?.let { dataSpec.withUri(it.toUri()) } ?: dataSpec
}
