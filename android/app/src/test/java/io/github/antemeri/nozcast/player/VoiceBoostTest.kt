package io.github.antemeri.nozcast.player

import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessingPipeline
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.AudioProcessor.AudioFormat
import androidx.media3.common.audio.AudioProcessor.StreamMetadata
import androidx.media3.common.audio.AudioProcessor.UnhandledAudioFormatException
import com.google.common.collect.ImmutableList
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.log10
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt
import kotlin.random.Random

class VoiceBoostTest {
    private val boost = started()

    private fun started(on: Boolean = true, channels: Int = 1) = VoiceBoost().apply {
        enabled = on
        configure(AudioFormat(RATE, channels, C.ENCODING_PCM_16BIT))
        flush(StreamMetadata.DEFAULT)
    }

    /** Fait passer [sound] par paquets de [frames] images, comme le lecteur. */
    private fun VoiceBoost.play(sound: ShortArray, frames: Int = 1024, channels: Int = 1): ShortArray {
        val played = ArrayList<Short>(sound.size)
        for (start in sound.indices step frames * channels) {
            val part = sound.copyOfRange(start, minOf(start + frames * channels, sound.size))
            val input = ByteBuffer.allocateDirect(part.size * 2).order(ByteOrder.nativeOrder())
            input.asShortBuffer().put(part)
            queueInput(input)
            assertEquals("tout est lu", 0, input.remaining())
            val output = output.asShortBuffer()
            while (output.hasRemaining()) played += output.get()
        }
        return played.toShortArray()
    }

    /** La vraie chaîne de Media3, prête à jouer. */
    private fun chain(vararg steps: AudioProcessor) = AudioProcessingPipeline(ImmutableList.copyOf(steps)).apply {
        configure(AudioFormat(RATE, 1, C.ENCODING_PCM_16BIT))
        flush(StreamMetadata.DEFAULT)
    }

    /** Joue [sound] jusqu'au bout comme le lecteur, qui réclame du son avant d'en donner. Rend le nombre d'images sorties. */
    private fun AudioProcessingPipeline.playToTheEnd(sound: ShortArray): Int {
        val input = ByteBuffer.allocateDirect(sound.size * 2).order(ByteOrder.nativeOrder())
        input.asShortBuffer().put(sound)
        var played = 0
        repeat(10_000) {
            val output = output
            played += output.remaining() / 2
            output.position(output.limit())
            when {
                isEnded -> return played
                input.hasRemaining() -> queueInput(input)
                else -> queueEndOfStream()
            }
        }
        throw AssertionError("la chaîne n'avance plus")
    }

    /** Une « voix » : un son tenu à 200 Hz, d'un volume moyen de [db] (0 dB = le plus fort possible). */
    private fun voice(db: Double, seconds: Double = 2.0) = ShortArray((seconds * RATE).toInt()) {
        (sqrt(2.0) * FULL * 10.0.pow(db / 20) * sin(2 * PI * 200 * it / RATE)).toInt().toShort()
    }

    private fun noise(db: Double, seconds: Double = 2.0): ShortArray {
        val random = Random(1)
        val peak = sqrt(3.0) * FULL * 10.0.pow(db / 20)
        return ShortArray((seconds * RATE).toInt()) { random.nextDouble(-peak, peak).toInt().toShort() }
    }

    private fun silence(seconds: Double) = ShortArray((seconds * RATE).toInt())

    /** Volume moyen de la dernière demi-seconde, une fois le gain installé. */
    private fun ShortArray.endLevel() = takeLast(RATE / 2).let { end ->
        10 * log10(end.sumOf { it.toDouble() * it } / end.size) - 20 * log10(FULL)
    }

    private fun ShortArray.peak() = maxOf { abs(it.toInt()) }

    /** Le plus grand saut entre deux échantillons : un claquement en fait un énorme. */
    private fun ShortArray.biggestJump() = (1 until size).maxOf { abs(this[it] - this[it - 1]) }

    @Test
    fun offTheSoundIsUntouched() {
        val sound = noise(-5.0)
        assertArrayEquals(sound, started(on = false).play(sound))
    }

    @Test
    fun aQuietVoiceGetsMuchLouder() {
        assertEquals(-23.0, boost.play(voice(-34.0)).endLevel(), 2.0)
    }

    @Test
    fun aLoudVoiceBarelyChanges() {
        assertEquals(-12.0, boost.play(voice(-12.0)).endLevel(), 2.0)
    }

    @Test
    fun theGapBetweenTwoVoicesIsHalved() {
        val loud = boost.play(voice(-14.0)).endLevel()
        val quiet = boost.play(voice(-30.0, seconds = 3.0)).endLevel()
        assertTrue("16 dB d'écart devenus ${loud - quiet}", loud - quiet in 0.0..8.0)
    }

    @Test
    fun nothingGoesAboveTheCeiling() {
        for (before in listOf(silence(1.0), voice(-40.0), voice(-14.0))) {
            val played = started().play(before + voice(-3.0) + noise(-5.0))
            assertTrue("crête à ${played.peak()}", played.peak() <= 0.89 * FULL + 0.5)
        }
    }

    @Test
    fun digitalSilenceStaysSilent() {
        assertEquals(0, boost.play(silence(3.0)).peak())
    }

    @Test
    fun theBackgroundNoiseIsNotRaisedInThePauses() {
        val gain = boost.play(voice(-14.0)).endLevel() + 14
        assertEquals(-45 + gain, boost.play(noise(-45.0, seconds = 3.0)).endLevel(), 1.0)
    }

    @Test
    fun aSentenceKeepsItsUpsAndDowns() {
        val high = voice(-20.0, seconds = 0.15)
        val low = voice(-32.0, seconds = 0.1)
        repeat(8) { boost.play(high + low) }
        val gap = boost.play(high).endLevel() - boost.play(low).endLevel()
        assertTrue("12 dB d'écart devenus $gap", gap in 10.0..12.0)
    }

    @Test
    fun turningItOnOrOffDoesNotClick() {
        val sound = voice(-30.0, seconds = 1.0)
        val top = RATE / 2 + 55 // en haut de l'onde : le pire endroit pour changer d'un coup
        val boost = started(on = false)
        val off = boost.play(sound.copyOfRange(0, top))
        boost.enabled = true
        val on = boost.play(sound.copyOfRange(top, sound.size) + sound + sound.copyOfRange(0, top))
        boost.enabled = false
        val offAgain = boost.play(sound.copyOfRange(top, sound.size))
        val steady = on.copyOfRange(on.size - RATE / 2, on.size).biggestJump()
        assertTrue("le son monte bien", steady > 2 * off.biggestJump())
        assertEquals(steady.toDouble(), (off + on + offAgain).biggestJump().toDouble(), steady * 0.05)
    }

    /** Un échantillon qui déborde change de signe : c'est un craquement en pleine oreille. */
    @Test
    fun theLoudestSoundDoesNotOverflowDuringAFade() {
        val boost = started(on = false)
        val loudest = ShortArray(RATE) { if (it / 50 % 2 == 0) Short.MAX_VALUE else Short.MIN_VALUE }
        boost.enabled = true
        val played = boost.play(loudest)
        for (i in played.indices) assertTrue("échantillon $i : ${played[i]}", played[i] * loudest[i] > 0)
    }

    @Test
    fun onceOffTheSoundIsUntouchedAgain() {
        val sound = voice(-30.0)
        boost.play(sound)
        boost.enabled = false
        val fading = RATE / 4
        val played = boost.play(sound)
        assertArrayEquals(sound.copyOfRange(fading, sound.size), played.copyOfRange(fading, sound.size))
    }

    @Test
    fun theStereoImageIsKept() {
        val right = voice(-40.0) + noise(-45.0)
        val sound = ShortArray(right.size * 2) { (right[it / 2] * if (it % 2 == 0) 4 else 1).toShort() }
        val played = started(channels = 2).play(sound, channels = 2)
        assertTrue("le son monte bien", played.peak() > 1.2 * sound.peak())
        for (i in played.indices step 2) assertEquals("image $i", played[i].toDouble(), played[i + 1] * 4.0, 2.5)
    }

    @Test
    fun theSizeOfTheBuffersDoesNotMatter() {
        val sound = voice(-34.0, seconds = 0.5) + silence(0.2) + noise(-6.0, seconds = 0.5) + voice(-20.0, seconds = 0.5)
        val whole = boost.play(sound, frames = sound.size)
        for (frames in listOf(1, 7, 333)) assertArrayEquals("$frames", whole, started().play(sound, frames))
    }

    @Test
    fun aSeekStartsAfresh() {
        boost.play(voice(-10.0, seconds = 1.0001))
        boost.flush(StreamMetadata.DEFAULT)
        val quiet = voice(-34.0)
        assertArrayEquals(started().play(quiet), boost.play(quiet))
    }

    @Test
    fun nothingBreaksBeforeTheFirstSound() {
        VoiceBoost().flush(StreamMetadata.DEFAULT)
        for (on in listOf(false, true)) {
            assertFalse("allumé : $on", chain(VoiceBoost().apply { enabled = on }).output.hasRemaining())
        }
    }

    @Test
    fun theChainPlaysToTheEndOfTheEpisode() {
        val sound = voice(-20.0) + silence(1.0) + voice(-20.0)
        for (on in listOf(false, true)) {
            assertEquals("allumé : $on", sound.size, chain(VoiceBoost().apply { enabled = on }).playToTheEnd(sound))
            val cut = silenceCut().apply { setEnabled(true) }
            val played = chain(VoiceBoost().apply { enabled = on }, cut).playToTheEnd(sound)
            assertTrue("le blanc est raccourci", cut.skippedFrames > RATE / 2)
            assertEquals("allumé : $on", sound.size - cut.skippedFrames, played.toLong())
        }
    }

    /** Durée retirée à [gap], entre deux phrases, par la coupe des silences seule. */
    private fun cutFrom(gap: ShortArray): Double {
        val cut = silenceCut().apply { setEnabled(true) }
        chain(cut).playToTheEnd(voice(-16.0) + gap + voice(-16.0))
        return cut.skippedFrames / RATE.toDouble()
    }

    @Test
    fun aGapBetweenTwoSentencesIsShortened() {
        assertEquals(0.55, cutFrom(silence(1.0)), 0.05)
        assertEquals("le souffle d'une pièce calme", 0.55, cutFrom(noise(-50.0, seconds = 1.0)), 0.05)
    }

    @Test
    fun aBreathIsNotCut() = assertEquals(0.0, cutFrom(silence(0.25)), 0.0)

    /** Avec les réglages d'origine de Media3, celui qui parle loin du micro perdait des mots entiers. */
    @Test
    fun aQuietVoiceIsNotTakenForAGap() = assertEquals(0.0, cutFrom(voice(-36.0)), 0.0)

    @Test
    fun onlySixteenBitSoundIsAccepted() {
        assertThrows(UnhandledAudioFormatException::class.java) {
            VoiceBoost().configure(AudioFormat(RATE, 2, C.ENCODING_PCM_FLOAT))
        }
    }

    private companion object {
        const val RATE = 44_100
        const val FULL = 32_768.0
    }
}
