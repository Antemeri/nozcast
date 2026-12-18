package io.github.antemeri.nozcast.player

import android.content.Context
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import kotlin.math.abs
import kotlin.math.sqrt

/**
 * Reconnaît une secousse volontaire : plusieurs à-coups francs en peu de temps. Se retourner dans
 * le lit ou poser le téléphone n'en donne qu'un ou deux.
 */
class ShakeDetector {
    private val jolts = ArrayDeque<Long>()
    private var pushing = false

    /** Mesure de l'accéléromètre, en m/s². Renvoie vrai quand la secousse est reconnue. */
    fun onSample(x: Float, y: Float, z: Float, timeMs: Long): Boolean {
        // Immobile, le capteur mesure la pesanteur : on ne garde que l'écart.
        val force = abs(sqrt(x * x + y * y + z * z) - GRAVITY)
        // Un à-coup compte une fois : il faut que la force retombe avant le suivant.
        val wasPushing = pushing
        pushing = force >= JOLT_FORCE
        if (!pushing || wasPushing) return false
        jolts.addLast(timeMs)
        while (timeMs - jolts.first() > WINDOW_MS) jolts.removeFirst()
        if (jolts.size < JOLTS) return false
        jolts.clear()
        return true
    }

    fun reset() {
        jolts.clear()
        pushing = false
    }

    private companion object {
        const val GRAVITY = 9.81f
        const val JOLT_FORCE = 6f
        const val WINDOW_MS = 1_200
        const val JOLTS = 4
    }
}

/**
 * Branche le détecteur sur l'accéléromètre, seulement quand c'est utile. Écran éteint, les mesures
 * continuent d'arriver grâce au service de lecture au premier plan.
 */
class ShakeSensor(context: Context, private val onShake: () -> Unit) : SensorEventListener {
    private val manager = context.getSystemService(Context.SENSOR_SERVICE) as SensorManager
    private val detector = ShakeDetector()

    var listening = false
        set(value) {
            if (field == value) return
            field = value
            if (value) {
                detector.reset()
                manager.getDefaultSensor(Sensor.TYPE_ACCELEROMETER)
                    ?.let { manager.registerListener(this, it, SensorManager.SENSOR_DELAY_GAME) }
            } else {
                manager.unregisterListener(this)
            }
        }

    override fun onSensorChanged(event: SensorEvent) {
        val (x, y, z) = event.values
        if (detector.onSample(x, y, z, event.timestamp / 1_000_000)) onShake()
    }

    override fun onAccuracyChanged(sensor: Sensor, accuracy: Int) = Unit
}
