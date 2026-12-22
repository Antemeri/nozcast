package io.github.antemeri.nozcast.settings

import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.util.Calendar
import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Pour qui et quand signaler : des règles seules, sans téléphone. */
class AlertsTest {
    private val home = "https://nozcast.example.org/"
    private val paris = ZoneId.of("Europe/Paris")
    private val hour = 3_600_000L

    private fun at(text: String): Calendar = Calendar.getInstance(TimeZone.getTimeZone(paris)).apply {
        timeInMillis = LocalDateTime.parse(text).atZone(paris).toInstant().toEpochMilli()
    }

    /** Ce que l'horloge du téléphone montrera au prochain passage. */
    private fun AlertSettings.after(text: String): String =
        LocalDateTime.ofInstant(Instant.ofEpochMilli(nextPass(at(text))), paris).toString()

    // --- Pour qui ---

    @Test
    fun theGeneralSettingChoosesThePodcasts() {
        fun waited(scope: AlertScope?) = listOf(true, false).map { AlertSettings(scope).waitsFor(home, 7, favorite = it) }
        assertEquals("favori, puis simple abonnement", listOf(true, false), waited(AlertScope.Favorites))
        assertEquals(listOf(true, true), waited(AlertScope.Subscriptions))
        assertEquals(listOf(false, false), waited(AlertScope.None))
        assertEquals("rien sans l'avoir demandé", listOf(false, false), waited(null))
    }

    @Test
    fun aPodcastsOwnChoiceComesFirst() {
        for (scope in AlertScope.entries + null) {
            val settings = AlertSettings(scope).with(home, 7, PodcastAlert.Always).with(home, 8, PodcastAlert.Never)
            assertTrue("$scope", settings.waitsFor(home, 7, favorite = false))
            assertFalse("$scope", settings.waitsFor(home, 8, favorite = true))
        }
    }

    @Test
    fun theSameNumberOnAnotherServerIsAnotherPodcast() {
        val settings = AlertSettings().with(home, 7, PodcastAlert.Always)
        assertEquals(PodcastAlert.Always, settings.of(home, 7))
        assertEquals(null, settings.of("https://autre.example.org/", 7))
        assertEquals(null, settings.of(home, 77))
        assertEquals(null, settings.of(null, 7))
    }

    @Test
    fun comingBackToTheGeneralSettingLeavesNothingBehind() {
        val untouched = AlertSettings(AlertScope.Favorites)
        assertEquals(untouched, untouched.with(home, 7, PodcastAlert.Never).with(home, 7, null))
    }

    @Test
    fun nothingRunsWhenNobodyWaits() {
        assertFalse(AlertSettings().wanted)
        assertFalse(AlertSettings(AlertScope.None).wanted)
        assertFalse(AlertSettings(AlertScope.None).with(home, 7, PodcastAlert.Never).wanted)
        assertTrue(AlertSettings(AlertScope.None).with(home, 7, PodcastAlert.Always).wanted)
        assertTrue(AlertSettings(AlertScope.Favorites).wanted)
        assertTrue(AlertSettings(AlertScope.Subscriptions).wanted)
    }

    @Test
    fun theQuestionStaysUntilAnAnswer() {
        assertTrue(AlertSettings().unanswered)
        AlertScope.entries.forEach { assertFalse("$it", AlertSettings(it).unanswered) }
        assertFalse(AlertSettings().with(home, 7, PodcastAlert.Always).unanswered)
    }

    // --- Quand ---

    @Test
    fun threeHoursLaterAndNeverAtNight() {
        val usual = AlertSettings()
        assertEquals("2026-12-22T12:00", usual.after("2026-12-22T09:00"))
        assertEquals("juste avant le soir", "2026-12-22T21:59", usual.after("2026-12-22T18:59"))
        assertEquals("22 h est déjà la nuit", "2026-12-23T08:00", usual.after("2026-12-22T19:00"))
        assertEquals("minuit franchi", "2026-12-23T08:00", usual.after("2026-12-22T23:30"))
        assertEquals("2026-12-22T08:00", usual.after("2026-12-22T03:00"))
        assertEquals("8 h n'est plus la nuit", "2026-12-22T08:00", usual.after("2026-12-22T05:00"))
        assertEquals("réveil un peu avant l'heure", "2026-12-22T08:00", usual.after("2026-12-22T07:30"))
        assertEquals("changement d'année", "2027-01-01T08:00", usual.after("2026-12-31T21:00"))
    }

    @Test
    fun quietHoursOffEmptyOrInTheDay() {
        assertEquals("2026-12-23T02:30", AlertSettings(quiet = false).after("2026-12-22T23:30"))
        val empty = AlertSettings(quietFromMinute = 600, quietToMinute = 600)
        assertEquals("de 10 h à 10 h : rien n'est coupé", "2026-12-22T10:00", empty.after("2026-12-22T07:00"))
        assertEquals("2026-12-23T02:30", empty.after("2026-12-22T23:30"))
        val nap = AlertSettings(quietFromMinute = 13 * 60, quietToMinute = 15 * 60)
        assertEquals("2026-12-22T15:00", nap.after("2026-12-22T10:30"))
        assertEquals("2026-12-22T15:30", nap.after("2026-12-22T12:30"))
        assertEquals("la nuit n'est plus calme", "2026-12-23T01:00", nap.after("2026-12-22T22:00"))
    }

    @Test
    fun onceADayAtTheChosenTime() {
        val morning = AlertSettings(daily = true)
        assertEquals("2026-12-22T08:00", morning.after("2026-12-22T07:59"))
        assertEquals("à l'heure pile, c'est le lendemain", "2026-12-23T08:00", morning.after("2026-12-22T08:00"))
        assertEquals("2026-12-23T08:00", morning.after("2026-12-22T14:20"))
        assertEquals("2027-01-01T08:00", morning.after("2026-12-31T23:59"))
        assertEquals("l'heure choisie l'emporte", "2026-12-22T23:15", morning.copy(dailyMinute = 23 * 60 + 15).after("2026-12-22T12:00"))
    }

    @Test
    fun aLateDailyPassDoesNotRingAtNight() {
        val morning = AlertSettings(daily = true)
        assertTrue("réseau revenu à 23 h 30", morning.isQuiet(at("2026-12-22T23:30")))
        assertFalse("réseau revenu à 14 h", morning.isQuiet(at("2026-12-22T14:00")))
        assertFalse("23 h a été choisi", morning.copy(dailyMinute = 23 * 60).isQuiet(at("2026-12-22T23:00")))
        assertFalse(morning.copy(quiet = false).isQuiet(at("2026-12-22T23:30")))
    }

    @Test
    fun theClockChangesTwiceAYear() {
        assertEquals("au printemps", "2026-03-29T08:00", AlertSettings().after("2026-03-28T23:30"))
        assertEquals("en automne", "2026-10-25T08:00", AlertSettings().after("2026-10-24T23:30"))
        assertEquals("trois vraies heures", "2026-03-29T04:30", AlertSettings(quiet = false).after("2026-03-29T00:30"))
        val night = AlertSettings(daily = true, dailyMinute = 150)
        assertEquals("2 h 30 n'existe pas ce jour-là", "2026-03-29T03:30", night.after("2026-03-28T12:00"))
        assertEquals("et revient le lendemain", "2026-03-30T02:30", night.after("2026-03-29T03:30"))
    }

    @Test
    fun aWholeYearOfPasses() {
        val rhythms = listOf(
            AlertSettings(), AlertSettings(quiet = false), AlertSettings(quietFromMinute = 780, quietToMinute = 900),
            AlertSettings(daily = true), AlertSettings(daily = true, dailyMinute = 150),
        )
        for (rhythm in rhythms) {
            val now = at("2026-01-01T09:10")
            val end = at("2027-01-01T00:00").timeInMillis
            while (now.timeInMillis < end) {
                val wait = rhythm.nextPass(now) - now.timeInMillis
                assertTrue("$rhythm ${now.time} : $wait", wait in (if (rhythm.daily) 23 else 3) * hour..25 * hour || now.timeInMillis == at("2026-01-01T09:10").timeInMillis)
                now.timeInMillis += wait
                assertFalse("$rhythm ${now.time}", rhythm.isQuiet(now))
            }
        }
    }

    // --- Le fichier de réglages ---

    @Test
    fun theChoicesSurviveTheirFile() {
        val chosen = AlertSettings(
            AlertScope.Subscriptions, daily = true, dailyMinute = 450, quiet = false, quietFromMinute = 1, quietToMinute = 2,
        ).with(home, 7, PodcastAlert.Always).with(home, 12, PodcastAlert.Never)
        assertEquals(chosen, readAlerts(writeAlerts(chosen)))
        assertEquals(AlertSettings(), readAlerts(null))
        assertEquals("illisible : la question revient", AlertSettings(), readAlerts("{oups"))
    }

    @Test
    fun aLaterVersionMayKnowMore() {
        assertEquals(AlertSettings(AlertScope.Favorites), readAlerts("""{"scope":"Favorites","sound":"gong"}"""))
        assertEquals("choix inconnu ici", AlertSettings(daily = true), readAlerts("""{"scope":"Friends","daily":true}"""))
    }
}
