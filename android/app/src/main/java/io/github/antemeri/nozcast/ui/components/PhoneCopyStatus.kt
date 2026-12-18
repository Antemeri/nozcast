package io.github.antemeri.nozcast.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.model.CopyState
import io.github.antemeri.nozcast.ui.model.PhoneCopy
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.tabularNumbers

/** « 42 % », « En attente… », « Sur le téléphone ». */
@Composable
fun PhoneCopy.text(): String = when (state) {
    CopyState.Done -> stringResource(R.string.phone_title)
    CopyState.Failed -> stringResource(R.string.phone_failed)
    CopyState.NoSpace -> stringResource(R.string.phone_no_space)
    CopyState.Waiting -> progress?.let { stringResource(R.string.phone_percent, (it * 100).toInt()) }
        ?: stringResource(R.string.phone_waiting)
}

/** Ce que fait un appui : demander la copie, l'annuler, réessayer ou la retirer. */
@Composable
fun PhoneCopy?.actionText(): String = stringResource(
    when (this?.state) {
        null, CopyState.Failed, CopyState.NoSpace -> R.string.action_phone_download_long
        CopyState.Waiting -> R.string.action_phone_cancel
        CopyState.Done -> R.string.action_phone_remove
    }
)

/** Petites marques sous les détails d'un épisode : sur le téléphone, dans la file. */
@Composable
fun EpisodeMarks(queued: Boolean, copy: PhoneCopy?, modifier: Modifier = Modifier) {
    if (!queued && copy == null) return
    Row(
        modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        if (copy != null) Mark(R.drawable.ic_phone, copy.text())
        if (queued) Mark(R.drawable.ic_queue, stringResource(R.string.queue_queued))
    }
}

@Composable
private fun Mark(@DrawableRes icon: Int, text: String) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        Icon(painterResource(icon), contentDescription = null, Modifier.size(13.dp), NozcastColors.OnSageContainer)
        Text(
            text,
            style = MaterialTheme.typography.bodySmall.tabularNumbers(),
            fontWeight = FontWeight.Medium,
            color = NozcastColors.OnSageContainer,
        )
    }
}

/** Bouton secondaire, vert sauge quand ce qu'il propose est déjà fait. */
@Composable
fun SideButton(
    @DrawableRes icon: Int,
    text: String,
    active: Boolean,
    actionLabel: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        onClick,
        modifier.semantics { onClick(label = actionLabel, action = null) },
        shape = MaterialTheme.shapes.small,
        color = if (active) NozcastColors.SageContainer else NozcastColors.Text.copy(alpha = 0.1f),
        contentColor = if (active) NozcastColors.OnSageContainer else NozcastColors.Text,
    ) {
        Row(
            Modifier.heightIn(min = 48.dp).padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            Icon(painterResource(icon), contentDescription = null, Modifier.size(18.dp))
            Text(text, style = MaterialTheme.typography.labelLarge.tabularNumbers(), maxLines = 1)
        }
    }
}
