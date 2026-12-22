package io.github.antemeri.nozcast.ui

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import io.github.antemeri.nozcast.MainActivity
import io.github.antemeri.nozcast.R

/** Ouvre la feuille de partage d'Android. Nozcast accepte aussi les liens : sans l'exclure, il se proposerait lui-même. */
internal fun shareText(context: Context, text: String, subject: String? = null) {
    val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text)
    if (subject != null) send.putExtra(Intent.EXTRA_SUBJECT, subject)
    context.startActivity(
        Intent.createChooser(send, context.getString(R.string.action_share))
            .putExtra(Intent.EXTRA_EXCLUDE_COMPONENTS, arrayOf(ComponentName(context, MainActivity::class.java))),
    )
}
