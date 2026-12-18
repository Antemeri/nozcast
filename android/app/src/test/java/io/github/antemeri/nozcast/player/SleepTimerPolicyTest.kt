package io.github.antemeri.nozcast.player

import io.github.antemeri.nozcast.player.SleepTimerState.Countdown
import io.github.antemeri.nozcast.player.SleepTimerState.EndOfEpisode
import io.github.antemeri.nozcast.player.SleepTimerState.Fading
import io.github.antemeri.nozcast.player.SleepTimerState.Off
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private const val MINUTE = 60_000L

class SleepTimerPolicyTest {
    private var now = 1_000_000L
    private var clock = 23 * 60
    private val settings = TimerSettings()
    private val policy = SleepTimerPolicy({ now }, { clock })

    private fun startsAt(hour: Int, minute: Int, settings: TimerSettings = this.settings): Boolean {
        clock = hour * 60 + minute
        return SleepTimerPolicy({ now }, { clock }).apply { onPlaybackStarted(settings) }.state != Off
    }

    private fun fade() {
        policy.start(20)
        now += 20 * MINUTE
        assertFalse(policy.tick(running = true))
        assertTrue(policy.state is Fading)
    }

    @Test
    fun `la plage traverse minuit, debut compris et fin exclue`() {
        assertFalse(startsAt(21, 59))
        assertTrue(startsAt(22, 0))
        assertTrue(startsAt(23, 59))
        assertTrue(startsAt(0, 0))
        assertTrue(startsAt(5, 59))
        assertFalse(startsAt(6, 0))
        assertFalse(startsAt(12, 0))
    }

    @Test
    fun `une plage dans la meme journee, ou de 24 heures`() {
        val nap = settings.copy(fromMinute = 13 * 60, toMinute = 15 * 60)
        assertTrue(startsAt(13, 0, nap))
        assertFalse(startsAt(15, 0, nap))
        assertFalse(startsAt(23, 0, nap))
        assertTrue(startsAt(12, 0, settings.copy(toMinute = settings.fromMinute)))
    }

    @Test
    fun `pas de depart automatique s'il est desactive`() {
        assertFalse(startsAt(23, 0, settings.copy(auto = false)))
    }

    @Test
    fun `un minuteur actif n'est pas relance`() {
        policy.onPlaybackStarted(settings)
        assertEquals(Countdown(now + 20 * MINUTE, auto = true), policy.state)
        val before = policy.state
        now += 5 * MINUTE
        policy.onPlaybackStarted(settings)
        assertEquals(before, policy.state)
    }

    @Test
    fun `sans fondu, pause a l'echeance pile et volume intact`() {
        policy.fade = false
        policy.start(20)
        now += 20 * MINUTE - 1
        assertFalse(policy.tick(running = true))
        assertEquals(1f, policy.volume(), 0f)
        now += 1
        assertTrue(policy.tick(running = true))
        assertEquals(Off, policy.state)
        assertEquals(1f, policy.volume(), 0f)
    }

    @Test
    fun `avec fondu, l'echeance lance le fondu sans pause`() {
        policy.fade = true
        fade()
        assertEquals(Fading::class, policy.state::class)
    }

    @Test
    fun `fondu de 30 s puis pause`() {
        fade()
        assertEquals(1f, policy.volume(), 0.001f)
        now += 15_000
        assertFalse(policy.tick(running = true))
        assertEquals(0.25f, policy.volume(), 0.001f)
        now += 15_000
        assertTrue(policy.tick(running = true))
        assertEquals(Off, policy.state)
        assertEquals(1f, policy.volume(), 0f)
    }

    @Test
    fun `secouer ne compte que dans la derniere minute et le fondu`() {
        policy.start(20)
        now += 19 * MINUTE - 1
        assertFalse(policy.listensToShake(settings))
        now += 1
        assertTrue(policy.listensToShake(settings))
        assertFalse(policy.listensToShake(settings.copy(shake = false)))
        policy.extend(SleepTimerPolicy.SHAKE_MINUTES)
        assertEquals(Countdown(now + 11 * MINUTE, auto = false), policy.state)
        assertFalse(policy.listensToShake(settings))
    }

    @Test
    fun `prolonger pendant le fondu retablit le son`() {
        fade()
        now += 20_000
        assertTrue(policy.listensToShake(settings))
        policy.extend(SleepTimerPolicy.SHAKE_MINUTES)
        assertEquals(Countdown(now + 10 * MINUTE, auto = false), policy.state)
        assertEquals(1f, policy.volume(), 0f)
    }

    @Test
    fun `une pause pendant le fondu termine le minuteur`() {
        fade()
        policy.onPlaybackSuspended()
        assertEquals(Off, policy.state)
    }

    @Test
    fun `echeance passee pendant une pause, la lecture suivante en lance un neuf`() {
        policy.onPlaybackStarted(settings)
        policy.onPlaybackSuspended()
        now += 60 * MINUTE
        policy.onPlaybackStarted(settings)
        assertEquals(Countdown(now + 20 * MINUTE, auto = true), policy.state)
    }

    @Test
    fun `arrete a la main, il ne revient qu'au prochain appui sur lecture`() {
        policy.onPlaybackStarted(settings)
        policy.stop()
        policy.onPlaybackStarted(settings, byUser = false)
        assertEquals(Off, policy.state)
        policy.onPlaybackStarted(settings, byUser = true)
        assertTrue(policy.state is Countdown)
    }

    @Test
    fun `fin de l'episode s'arrete avec lui, sans fondu`() {
        policy.start(null)
        now += 180 * MINUTE
        assertFalse(policy.tick(running = true))
        policy.extend(5)
        assertEquals(EndOfEpisode(auto = false), policy.state)
        assertFalse(policy.listensToShake(settings))
        policy.onEpisodeEnded()
        assertEquals(Off, policy.state)
    }
}
