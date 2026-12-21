package io.github.antemeri.nozcast.ui.components

import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.antemeri.nozcast.R
import io.github.antemeri.nozcast.ui.theme.NozcastColors
import io.github.antemeri.nozcast.ui.theme.NozcastTheme

/** Onglets de la barre du bas. [route] est l'adresse de l'écran dans la navigation. */
enum class Tab(val route: String, @StringRes val label: Int, @DrawableRes val icon: Int, @DrawableRes val iconSelected: Int) {
    Home("home", R.string.tab_home, R.drawable.ic_home, R.drawable.ic_home_filled),
    Search("search", R.string.tab_search, R.drawable.ic_search, R.drawable.ic_search_filled),
    Library("library", R.string.tab_library, R.drawable.ic_library, R.drawable.ic_library_filled),
    Settings("settings", R.string.tab_settings, R.drawable.ic_settings, R.drawable.ic_settings_filled),
}

/** Barre du bas, sans fond : c'est [bottomFade] qui assombrit le contenu derrière elle. */
@Composable
fun BottomBar(selected: Tab, onSelect: (Tab) -> Unit, modifier: Modifier = Modifier) {
    Row(
        modifier
            .fillMaxWidth()
            .navigationBarsPadding()
            .padding(start = 10.dp, end = 10.dp, bottom = 4.dp)
            .selectableGroup(),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Tab.entries.forEach { tab ->
            TabItem(tab, tab == selected, { onSelect(tab) }, Modifier.weight(1f))
        }
    }
}

/** Fondu continu, de transparent en haut à légèrement translucide en bas : le contenu glisse subtilement derrière. */
fun Modifier.bottomFade(): Modifier = background(
    Brush.verticalGradient(
        0f to NozcastColors.Background.copy(alpha = 0f),
        0.30f to NozcastColors.Background.copy(alpha = 0.45f),
        0.65f to NozcastColors.Background.copy(alpha = 0.78f),
        1f to NozcastColors.Background.copy(alpha = 0.88f),
    )
)

@Composable
private fun TabItem(tab: Tab, selected: Boolean, onClick: () -> Unit, modifier: Modifier) {
    // Pas de tuile : l'onglet choisi est simplement « éclairé » (icône pleine, texte gras).
    val base by animateColorAsState(
        if (selected) NozcastColors.Text else NozcastColors.TextTertiary,
        tween(durationMillis = 200),
        label = "couleur de l'onglet",
    )
    // Effet d'appui sans ondulation rectangulaire : le contenu s'éclaircit pendant le toucher.
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val content = if (pressed) lerp(base, NozcastColors.Text, 0.5f) else base
    Column(
        modifier
            .selectable(
                selected = selected,
                interactionSource = interaction,
                indication = null,
                role = Role.Tab,
                onClick = onClick,
            )
            .heightIn(min = 56.dp)
            .padding(horizontal = 4.dp, vertical = 7.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(3.dp, Alignment.CenterVertically),
    ) {
        Icon(
            painterResource(if (selected) tab.iconSelected else tab.icon),
            contentDescription = null, // le texte dessous suffit
            Modifier.size(23.dp),
            tint = content,
        )
        Text(
            stringResource(tab.label),
            style = MaterialTheme.typography.labelSmall,
            fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
            color = content,
            maxLines = 1,
            // Avec une grande police système, le libellé rétrécit juste assez pour ne pas être coupé.
            autoSize = TextAutoSize.StepBased(
                minFontSize = 8.sp,
                maxFontSize = MaterialTheme.typography.labelSmall.fontSize,
            ),
        )
    }
}

@Preview
@Composable
private fun BottomBarPreview() {
    NozcastTheme { BottomBar(Tab.Home, {}) }
}
