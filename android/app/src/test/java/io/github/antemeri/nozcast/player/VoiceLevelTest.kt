package io.github.antemeri.nozcast.player

import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessingPipeline
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.StreamMetadata
import androidx.media3.exoplayer.audio.TeeAudioProcessor
import com.google.common.collect.ImmutableList
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.PI
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt
import kotlin.random.Random

class VoiceLevelTest {
    private var clock = 5_000L
    private val level = watched()

    /** Un niveau que l'écran regarde déjà. */
    private fun watched(channels: Int = 1) = VoiceLevel { clock }.apply {
        flush(RATE, channels, C.ENCODING_PCM_16BIT)
        read()
    }

    private fun buffer(sound: ShortArray) =
        ByteBuffer.allocateDirect(sound.size * 2).order(ByteOrder.nativeOrder()).apply { asShortBuffer().put(sound) }

    /** Fait passer [sound] par paquets de [samples] échantillons, puis rend le niveau. */
    private fun VoiceLevel.hear(sound: ShortArray, samples: Int = 1024): Float {
        for (start in sound.indices step samples) {
            handleBuffer(buffer(sound.copyOfRange(start, minOf(start + samples, sound.size))))
        }
        return read()
    }

    /** Une « voix » : un son tenu à 200 Hz, d'un volume moyen de [db] (0 dB = le plus fort possible). */
    private fun voice(db: Double, seconds: Double = 1.0) = ShortArray((seconds * RATE).toInt()) {
        (sqrt(2.0) * FULL * 10.0.pow(db / 20) * sin(2 * PI * 200 * it / RATE)).toInt().toShort()
    }

    private fun noise(db: Double, seconds: Double = 1.0): ShortArray {
        val random = Random(1)
        val peak = sqrt(3.0) * FULL * 10.0.pow(db / 20)
        return ShortArray((seconds * RATE).toInt()) { random.nextDouble(-peak, peak).toInt().toShort() }
    }

    private fun silence(seconds: Double) = ShortArray((seconds * RATE).toInt())

    @Test
    fun aVoiceRaisesTheLevelAndASilenceDropsIt() {
        assertEquals(1f, level.hear(voice(-20.0)), 0.05f)
        assertEquals(0f, level.hear(silence(0.1)), 0f)
    }

    @Test
    fun theBreathOfARoomIsNotAVoice() {
        assertEquals("avant le premier mot", 0f, level.hear(noise(-50.0)), 0f)
        level.hear(voice(-20.0))
        assertEquals("entre deux phrases", 0f, level.hear(noise(-45.0)), 0f)
    }

    /** Une phrase, avec des syllabes fortes et d'autres moins : le niveau des deux, une fois l'oreille faite. */
    private fun sentence(db: Double): Pair<Float, Float> {
        val high = voice(db, seconds = 0.15)
        val low = voice(db - 9, seconds = 0.1)
        val level = watched()
        repeat(60) { level.hear(high + low) }
        return level.hear(high) to level.hear(low)
    }

    @Test
    fun aQuietRecordingMovesAsMuchAsALoudOne() {
        val (high, low) = sentence(-14.0)
        assertTrue("syllabe forte $high, faible $low", high > 0.85f && low in 0.3f..0.7f)
        for (db in listOf(-24.0, -34.0)) {
            assertEquals("$db dB", high, sentence(db).first, 0.1f)
            assertEquals("$db dB", low, sentence(db).second, 0.1f)
        }
    }

    @Test
    fun monoOrStereoDoesNotMatter() {
        val mono = voice(-30.0, seconds = 0.52) + voice(-20.0, seconds = 0.3) + voice(-28.0, seconds = 0.2)
        val stereo = ShortArray(mono.size * 2) { mono[it / 2] }
        assertEquals(level.hear(mono), watched(channels = 2).hear(stereo), 1e-4f)
    }

    @Test
    fun theSizeOfTheBuffersDoesNotMatter() {
        val sound = voice(-34.0, seconds = 0.5) + silence(0.2) + noise(-6.0, seconds = 0.5) + voice(-16.0, seconds = 0.5)
        val steps = sound.indices.step(3_000).map { sound.copyOfRange(it, minOf(it + 3_000, sound.size)) }
        val whole = steps.map { level.hear(it, samples = it.size) }
        assertTrue("le niveau varie bien", whole.toSet().size > 5)
        for (samples in listOf(1, 7, 333)) {
            val cut = watched()
            assertEquals("$samples", whole, steps.map { cut.hear(it, samples) })
        }
    }

    @Test
    fun nothingIsMeasuredWhenNobodyWatches() {
        val alone = VoiceLevel { clock }
        alone.flush(RATE, 1, C.ENCODING_PCM_16BIT)
        val sound = buffer(voice(-20.0))
        alone.handleBuffer(sound)
        assertEquals("le son n'est même pas lu", 0, sound.position())

        assertEquals(0f, alone.read(), 0f)
        alone.handleBuffer(sound)
        assertEquals("quelqu'un regarde : tout est lu", 0, sound.remaining())
        assertTrue(alone.read() > 0.9f)

        clock += 1_500
        val later = buffer(voice(-20.0))
        alone.handleBuffer(later)
        assertEquals("l'écran s'est fermé", 0, later.position())
        assertEquals("rien ne reste de la fois d'avant", 0f, alone.read(), 0f)
    }

    @Test
    fun aSeekStartsAfresh() {
        level.hear(voice(-8.0, seconds = 1.01))
        level.flush(RATE, 1, C.ENCODING_PCM_16BIT)
        val quiet = voice(-34.0)
        assertEquals(watched().hear(quiet), level.hear(quiet), 0f)
    }

    /** Joue [sound] dans la vraie chaîne de Media3 et rend ce qui sortirait du téléphone, octet par octet. */
    private fun played(sound: ShortArray, vararg steps: AudioProcessor): ByteArray {
        val chain = AudioProcessingPipeline(ImmutableList.copyOf(steps))
        chain.configure(AudioFormat(RATE, 2, C.ENCODING_PCM_16BIT))
        chain.flush(StreamMetadata.DEFAULT)
        val input = buffer(sound)
        val out = ByteArrayOutputStream()
        repeat(10_000) {
            val output = chain.output
            while (output.hasRemaining()) out.write(output.get().toInt())
            when {
                chain.isEnded -> return out.toByteArray()
                input.hasRemaining() -> {
                    val end = input.limit()
                    input.limit(minOf(end, input.position() + 4_608)) // un morceau de MP3
                    chain.queueInput(input)
                    input.limit(end)
                }
                else -> chain.queueEndOfStream()
            }
        }
        throw AssertionError("la chaîne n'avance plus")
    }

    @Test
    fun theSoundItselfIsUntouched() {
        val sound = voice(-30.0) + silence(0.3) + noise(-3.0)
        for (boosted in listOf(false, true)) {
            val before = played(sound, VoiceBoost().apply { enabled = boosted })
            assertEquals(sound.size * 2, before.size)
            for (watching in listOf(false, true)) {
                val level = VoiceLevel { clock }
                if (watching) level.read()
                val after = played(sound, VoiceBoost().apply { enabled = boosted }, TeeAudioProcessor(level))
                assertArrayEquals("renfort : $boosted, regardé : $watching", before, after)
                assertEquals(watching, level.read() > 0f)
            }
        }
    }

    private companion object {
        const val RATE = 44_100
        const val FULL = 32_768.0
    }
}
