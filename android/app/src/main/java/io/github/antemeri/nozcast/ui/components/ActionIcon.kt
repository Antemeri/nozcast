package io.github.antemeri.nozcast.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LocalContentColor
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Icône seule et cliquable, sans fond, avec une zone tactile de 48 dp. */
@Composable
fun ActionIcon(
    @DrawableRes icon: Int,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    iconSize: Dp = 22.dp,
    tint: Color = LocalContentColor.current,
) {
    IconButton(onClick, modifier.size(48.dp)) {
        Icon(painterResource(icon), contentDescription, Modifier.size(iconSize), tint)
    }
}
