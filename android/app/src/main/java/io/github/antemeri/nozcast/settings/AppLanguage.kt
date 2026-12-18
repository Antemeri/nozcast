package io.github.antemeri.nozcast.settings

import android.app.LocaleManager
import android.content.Context
import android.os.Build
import android.os.LocaleList
import androidx.annotation.RequiresApi

/**
 * Langue de l'appli. Android 13+ garde le choix lui-même (LocaleManager) et recrée
 * l'activité quand il change : rien à stocker de notre côté.
 */
enum class AppLanguage(val tag: String?) {
    System(null),
    French("fr"),
    English("en");

    companion object {
        /** Le choix par langue d'appli n'existe qu'à partir d'Android 13 (API 33). */
        val isSupported: Boolean get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

        /** Langue actuellement choisie ; [System] si rien n'est imposé ou si non supporté. */
        fun current(context: Context): AppLanguage {
            if (!isSupported) return System
            val tag = manager(context)?.applicationLocales?.takeIf { !it.isEmpty }?.get(0)?.language
            return entries.firstOrNull { it.tag != null && it.tag == tag } ?: System
        }

        /** Applique le choix : l'activité se recrée toute seule dans la nouvelle langue. */
        fun apply(context: Context, language: AppLanguage) {
            if (!isSupported) return
            manager(context)?.applicationLocales =
                if (language.tag == null) LocaleList.getEmptyLocaleList()
                else LocaleList.forLanguageTags(language.tag)
        }

        @RequiresApi(Build.VERSION_CODES.TIRAMISU)
        private fun manager(context: Context): LocaleManager? =
            context.getSystemService(LocaleManager::class.java)
    }
}
