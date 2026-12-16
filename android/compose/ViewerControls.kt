package app.frameport

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

@Composable
internal fun ViewerHeader(
    name: String,
    status: String?,
    chosen: Boolean,
    selectable: Boolean,
    close: () -> Unit,
    toggle: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        IconButton(onClick = close, modifier = Modifier.size(48.dp)) {
            Icon(Icons.Default.Close, "Close preview", Modifier.size(20.dp), tint = Color.White)
        }
        Column(Modifier.weight(1f)) {
            Text(name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (status != null) {
                Text(status, style = MaterialTheme.typography.labelSmall, color = Color.LightGray,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        val scheme = MaterialTheme.colorScheme
        TextButton(
            onClick = toggle,
            enabled = selectable,
            modifier = Modifier.heightIn(min = 48.dp).semantics {
                selected = chosen
                onClick(label = if (chosen) "Deselect photo" else "Select photo for import", action = null)
            },
            colors = ButtonDefaults.textButtonColors(contentColor = Color.White, disabledContentColor = Color.Gray),
            contentPadding = PaddingValues(horizontal = 10.dp),
        ) {
            Box(
                Modifier.size(18.dp).then(
                    if (chosen) Modifier.background(scheme.primary, CircleShape)
                    else Modifier.border(1.5.dp, LocalContentColor.current, CircleShape)
                ),
                contentAlignment = Alignment.Center,
            ) {
                if (chosen) Icon(Icons.Default.Check, null, Modifier.size(14.dp), tint = scheme.onPrimary)
            }
            Spacer(Modifier.width(8.dp))
            Text(if (chosen) "Selected" else "Select", maxLines = 1)
        }
    }
}

@Composable
internal fun ViewerNavigation(index: Int, total: Int, zoomed: Boolean, fit: () -> Unit, move: (Int) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = 4.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val colors = IconButtonDefaults.iconButtonColors(
            contentColor = Color.White, disabledContentColor = Color.White.copy(alpha = 0.32f),
        )
        IconButton({ move(-1) }, Modifier.size(48.dp), enabled = index > 0, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, "Previous photo", Modifier.size(22.dp))
        }
        Box(Modifier.widthIn(min = 76.dp).weight(1f, fill = false), contentAlignment = Alignment.Center) {
            Text("${index + 1} / $total", style = MaterialTheme.typography.titleSmall, maxLines = 1)
        }
        IconButton({ move(1) }, Modifier.size(48.dp), enabled = index + 1 < total, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, "Next photo", Modifier.size(22.dp))
        }
        if (zoomed) {
            TextButton(onClick = fit, modifier = Modifier.heightIn(min = 48.dp),
                colors = ButtonDefaults.textButtonColors(contentColor = Color.White)) {
                Text("Fit to screen", maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}
