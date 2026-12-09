package com.homeschoolvzla.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex

@Composable
fun RailButton(
    image: ImageVector,
    label: String,
    pressed: Boolean = false,
    enabled: Boolean = true,
    tint: Color = Color.Unspecified,
    fill: Color = Color.Unspecified,
    ink: Color = Color.Unspecified,
    onClick: () -> Unit,
) {
    val mark: @Composable () -> Unit = {
        if (tint == Color.Unspecified) {
            Icon(image, contentDescription = label, modifier = Modifier.size(Dimens.icon))
        } else {
            Icon(image, contentDescription = label, modifier = Modifier.size(Dimens.icon), tint = tint)
        }
    }
    if (fill != Color.Unspecified) {
        FilledIconButton(
            onClick = onClick,
            enabled = enabled,
            modifier = Modifier.size(Dimens.button),
            colors = IconButtonDefaults.filledIconButtonColors(
                containerColor = fill,
                contentColor = if (ink == Color.Unspecified) Color.Black else ink,
            ),
            content = mark,
        )
    } else {
        IconButton(onClick = onClick, enabled = enabled, modifier = Modifier.size(Dimens.button)) {
            val color = when {
                tint != Color.Unspecified -> tint
                pressed -> MaterialTheme.colorScheme.primary
                else -> Color.Unspecified
            }
            if (color == Color.Unspecified) {
                Icon(image, contentDescription = label, modifier = Modifier.size(Dimens.icon))
            } else {
                Icon(image, contentDescription = label, modifier = Modifier.size(Dimens.icon), tint = color)
            }
        }
    }
}

@Composable
fun RailMark(
    label: String,
    pressed: Boolean,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    IconButton(onClick = onClick, enabled = enabled, modifier = Modifier.size(Dimens.button)) {
        Text(
            text = label,
            fontSize = Dimens.textSm,
            color = if (pressed) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onBackground,
        )
    }
}

@Composable
fun IconRail(
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(
        modifier = modifier
            .width(Dimens.rail)
            .fillMaxHeight()
            .zIndex(2f)
            .background(MaterialTheme.colorScheme.background)
            .border(1.dp, MaterialTheme.colorScheme.outline)
            .padding(Dimens.gap)
            .verticalScroll(rememberScrollState()),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(Dimens.gap),
        content = content,
    )
}
