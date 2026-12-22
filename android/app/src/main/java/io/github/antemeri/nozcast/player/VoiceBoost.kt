package io.github.antemeri.nozcast.player

import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.StreamMetadata
import androidx.media3.common.audio.AudioProcessor.UnhandledAudioFormatException
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.audio.SilenceSkippingAudioProcessor
import java.nio.ByteBuffer
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.log10
import kotlin.math.max
import kotlin.math.pow
import kotlin.math.roundToInt

/**
 * Renfort de la voix : monte les voix basses et laisse presque telles quelles celles qui sont déjà
 * fortes. Le gain bouge peu d'une syllabe à l'autre, et reste en place dans les blancs.
 *
 * Le calcul est fait ici plutôt que par le LoudnessEnhancer d'Android, qui dépend du téléphone et de
 * la sortie audio (Android Auto, Bluetooth). À placer avant la coupe des silences : une voix basse,
 * une fois montée, y passe bien moins souvent pour un blanc.
 */
@OptIn(UnstableApi::class)
internal class VoiceBoost : BaseAudioProcessor() {
    /** Changé depuis le fil principal, lu par celui de la lecture. Le passage se fait en fondu. */
    @Volatile var enabled = false

    // Une image, c'est un échantillon par canal. Tout se compte en images et rien en tampons : le
    // résultat ne dépend pas de la façon dont le son est découpé.
    private var image = FloatArray(0)

    // Vitesses, réglées sur la fréquence du son dans onFlush.
    private var attack = 0f
    private var release = 0f
    private var limitRelease = 0f
    private var fade = 0f

    private var energy = 0f // ce que le bloc en cours a reçu jusqu'ici
    private var received = 0
    private var level = START // puissance de la voix, 1 étant le plus fort possible
    private var gain = 1f // multiplie le son, et glisse de gainStep à chaque image
    private var gainStep = 0f
    private var limit = 1f // ce que le limiteur laisse du gain : 1 quand rien ne dépasse
    private var mix = 0f // 0 : son d'origine ; 1 : voix renforcée

    override fun onConfigure(inputAudioFormat: AudioFormat): AudioFormat {
        if (inputAudioFormat.encoding != C.ENCODING_PCM_16BIT) throw UnhandledAudioFormatException(inputAudioFormat)
        return inputAudioFormat
    }

    /** Début de la lecture, ou déplacement dans l'épisode : tout repart d'un niveau moyen. */
    override fun onFlush(streamMetadata: StreamMetadata) {
        if (!isActive) return // pas encore de son
        image = FloatArray(inputAudioFormat.channelCount)
        attack = speed(ATTACK_MS, BLOCK)
        release = speed(RELEASE_MS, BLOCK)
        limitRelease = speed(LIMIT_RELEASE_MS, 1)
        fade = 1000f / (inputAudioFormat.sampleRate * FADE_MS)
        energy = 0f
        received = 0
        level = START
        gain = gainFor(START)
        gainStep = 0f
        limit = 1f
        mix = if (enabled) 1f else 0f
    }

    /** Part du chemin à faire toutes les [images] images pour rattraper un changement en [ms] environ. */
    private fun speed(ms: Int, images: Int) = 1 - exp(-images * 1000f / (inputAudioFormat.sampleRate * ms))

    override fun queueInput(inputBuffer: ByteBuffer) {
        // La chaîne envoie un tampon vide pour réclamer du son. Avant le premier, la sortie est ce même
        // tampon vide, et le copier dans lui-même arrêterait la lecture.
        if (!inputBuffer.hasRemaining()) return
        val output = replaceOutputBuffer(inputBuffer.remaining())
        val on = enabled
        if (!on && mix == 0f) {
            output.put(inputBuffer)
        } else {
            while (inputBuffer.hasRemaining()) boost(inputBuffer, output, on)
        }
        output.flip()
    }

    /** Traite une image. Tous les canaux ont le même gain, pour que les voix restent à leur place. */
    private fun boost(input: ByteBuffer, output: ByteBuffer, on: Boolean) {
        var peak = 0f
        for (channel in image.indices) {
            val sample = input.getShort() / FULL
            image[channel] = sample
            energy += sample * sample
            peak = max(peak, abs(sample))
        }
        if (++received == BLOCK) follow()
        gain += gainStep

        // Le limiteur baisse dès l'image qui dépasserait, puis remonte sans se presser.
        limit += (1 - limit) * limitRelease
        if (peak * gain * limit > CEILING) limit = CEILING / (peak * gain)

        mix = (mix + if (on) fade else -fade).coerceIn(0f, 1f)
        val applied = 1 + (gain * limit - 1) * mix
        for (sample in image) output.putShort((sample * applied * FULL).roundToInt().toShort())
    }

    /** À la fin d'un bloc : suit le niveau de la voix, et choisit le gain à atteindre pendant le bloc suivant. */
    private fun follow() {
        val power = energy / (BLOCK * image.size)
        // Dans un blanc le niveau attend : sinon le gain monterait le bruit de fond, puis le mot suivant.
        if (power > PAUSE) level += (power - level) * if (power > level) attack else release
        gainStep = (gainFor(level) - gain) / BLOCK
        energy = 0f
        received = 0
    }

    /** [MAX_GAIN_DB] pour une voix basse, puis de moins en moins au-dessus de [QUIET_DB]. */
    private fun gainFor(level: Float): Float {
        val above = max(0f, 10 * log10(level) - QUIET_DB)
        return 10f.pow((MAX_GAIN_DB - SLOPE * above) / 20)
    }

    private companion object {
        const val FULL = 32_768f
        const val BLOCK = 32 // moins d'une milliseconde à 44 kHz

        // Réglés en mesurant des voix à plusieurs volumes. Un podcast à -16 LUFS, le volume habituel, en
        // sort vers -14, un autre à -24 vers -18 ; 11 dB d'écart entre deux voix n'en font plus que 5 ou 6.
        const val MAX_GAIN_DB = 12f
        const val QUIET_DB = -28f
        const val SLOPE = 0.6f
        const val ATTACK_MS = 5
        const val RELEASE_MS = 300

        const val PAUSE = 1e-4f // -40 dB : en dessous, c'est un blanc
        const val START = 1e-2f // -20 dB
        const val CEILING = 0.89f // -1 dB, de la marge pour le Bluetooth, qui recompresse le son
        const val LIMIT_RELEASE_MS = 80
        const val FADE_MS = 200
    }
}

/**
 * Coupe des silences de Media3, en plus douce. Ses réglages d'origine prennent les mots de celui qui parle
 * loin du micro pour des blancs. Mesuré sur deux dialogues au volume habituel : il en perdait un dixième,
 * et moins d'un centième avec ceux-ci. L'écoute reste plus courte de 8 à 10 %, au lieu de 14 à 17.
 */
@OptIn(UnstableApi::class)
internal fun silenceCut() = SilenceSkippingAudioProcessor(
    /* minimumSilenceDurationUs = */ 300_000, // moins, c'est une respiration
    SilenceSkippingAudioProcessor.DEFAULT_SILENCE_RETENTION_RATIO,
    SilenceSkippingAudioProcessor.DEFAULT_MAX_SILENCE_TO_KEEP_DURATION_US,
    SilenceSkippingAudioProcessor.DEFAULT_MIN_VOLUME_TO_KEEP_PERCENTAGE,
    /* silenceThresholdLevel = */ 512, // -36 dB, au lieu de -30
)
