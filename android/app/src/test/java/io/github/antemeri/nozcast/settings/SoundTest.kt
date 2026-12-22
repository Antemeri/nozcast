package io.github.antemeri.nozcast.settings

import org.junit.Assert.assertEquals
import org.junit.Test

class SoundTest {
    private val home = "https://nozcast.example.org/"
    private val trimmed = Sound(trimSilence = true)
    private val boosted = Sound(boostVoice = true)

    @Test
    fun onlyTheChosenPodcastChanges() {
        val untouched = AppSettings()
        assertEquals("rien sans l'avoir demandé", Sound(), untouched.soundOf(home, 7))

        val chosen = untouched.withSound(home, 7, boosted)
        assertEquals(boosted, chosen.soundOf(home, 7))
        assertEquals(Sound(), chosen.soundOf(home, 8))
        assertEquals("tout couper ne laisse rien derrière", untouched, chosen.withSound(home, 7, Sound()))
    }

    @Test
    fun theSameNumberOnAnotherServerIsAnotherPodcast() {
        val settings = AppSettings().withSound(home, 7, trimmed)
        assertEquals(Sound(), settings.soundOf("https://autre.example.org/", 7))
        assertEquals(Sound(), settings.soundOf(home, 77))
        assertEquals(Sound(), settings.soundOf(null, 7))
    }

    @Test
    fun theChoicesSurviveTheirFile() {
        val chosen = AppSettings().withSound(home, 7, trimmed).withSound(home, 12, Sound(trimSilence = true, boostVoice = true)).podcastSounds
        assertEquals(chosen, readSounds(writeSounds(chosen)))
        assertEquals(emptyMap<String, Sound>(), readSounds(null))
        assertEquals("illisible : le son d'origine", emptyMap<String, Sound>(), readSounds("{oups"))
    }

    @Test
    fun aLaterVersionMayKnowMore() {
        assertEquals(mapOf("7@$home" to trimmed), readSounds("""{"7@$home":{"trimSilence":true,"echo":3}}"""))
    }
}
