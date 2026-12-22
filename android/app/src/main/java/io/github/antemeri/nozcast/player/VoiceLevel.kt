package io.github.antemeri.nozcast.player

import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.audio.TeeAudioProcessor
import java.nio.ByteBuffer
import kotlin.math.log10

/**
 * Niveau de la voix, pour le fond du lecteur. Le service lui montre le son, l'écran lit le résultat.
 *
 * Rien n'est mesuré tant que personne ne lit. Le niveau se compare au volume habituel de l'épisode :
 * un podcast enregistré bas fait bouger le fond autant qu'un autre.
 */
@OptIn(UnstableApi::class)
internal class VoiceLevel(
    private val now: () -> Long = { System.nanoTime() / 1_000_000 },
) : TeeAudioProcessor.AudioBufferSink {
    // Partagés : le fil de la lecture écrit le niveau, celui de l'écran dit qu'il regarde.
    @Volatile private var level = 0f
    @Volatile private var watchedUntil = Long.MIN_VALUE

    private var block = 0 // échantillons, tous canaux confondus, de BLOCK_MS de son
    private var received = 0
    private var energy = 0f // ce que le bloc en cours a reçu jusqu'ici
    private var usual = START // puissance de la voix d'ordinaire, 1 étant le plus fort possible

    /** 0 dans un blanc, 1 quand on parle fort. Le demander lance la mesure, qui s'arrête seule une seconde après. */
    fun read(): Float {
        watchedUntil = now() + 1_000
        return level
    }

    /** Début de la lecture, ou déplacement dans l'épisode : tout repart d'un niveau moyen. */
    override fun flush(sampleRateHz: Int, channelCount: Int, encoding: Int) {
        block = sampleRateHz * channelCount * BLOCK_MS / 1_000
        received = 0
        energy = 0f
        usual = START
    }

    /** Toujours du son sur 16 bits : VoiceBoost, placé avant, n'en accepte pas d'autre. */
    override fun handleBuffer(buffer: ByteBuffer) {
        if (now() > watchedUntil) {
            level = 0f
            return
        }
        while (buffer.hasRemaining()) {
            val sample = buffer.getShort() / FULL
            energy += sample * sample
            if (++received == block) measure()
        }
    }

    private fun measure() {
        val power = energy / block
        // Dans un blanc, le volume habituel attend : sinon le bruit de fond finirait par compter pour une voix.
        if (power > PAUSE) usual += (power - usual) * if (power > usual) RISE else FALL
        level = (1 + 10 * log10(power / usual) / RANGE_DB).coerceIn(0f, 1f)
        received = 0
        energy = 0f
    }

    private companion object {
        const val FULL = 32_768f
        const val BLOCK_MS = 50
        const val RANGE_DB = 18f // 18 dB sous le volume habituel, le fond est au repos
        const val RISE = BLOCK_MS / 400f // le volume habituel suit une voix plus forte en 0,4 s
        const val FALL = BLOCK_MS / 5_000f // et une plus basse en 5 s
        const val PAUSE = 1e-5f // -50 dB : en dessous, c'est un blanc
        const val START = 1.6e-3f // -28 dB
    }
}
