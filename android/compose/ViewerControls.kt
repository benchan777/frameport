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
    loading: Boolean,
    chosen: Boolean,
    selectable: Boolean,
    close: () -> Unit,
    toggle: () -> Unit,
) {
    Box(
        Modifier.fillMaxWidth().background(Color.Black.copy(alpha = .76f)).padding(horizontal = 8.dp, vertical = 4.dp),
        contentAlignment = Alignment.Center,
    ) {
        IconButton(onClick = close, modifier = Modifier.align(Alignment.CenterStart).size(48.dp)) {
            Icon(Icons.Default.Close, "Close preview", Modifier.size(20.dp), tint = Color.White)
        }
        Column(Modifier.padding(horizontal = 60.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (status != null) {
                Text(status, style = MaterialTheme.typography.labelSmall, color = Color.LightGray,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (loading) LinearProgressIndicator(
            Modifier.align(Alignment.BottomCenter).width(96.dp).height(2.dp)
                .semantics { contentDescription = "Loading preview" },
            color = Color.LightGray, trackColor = Color.DarkGray,
        )
        val scheme = MaterialTheme.colorScheme
        IconButton(
            onClick = toggle,
            enabled = selectable,
            modifier = Modifier.align(Alignment.CenterEnd).size(48.dp).semantics {
                contentDescription = if (chosen) "Deselect photo" else "Select photo for import"
                selected = chosen
                onClick(label = if (chosen) "Deselect photo" else "Select photo for import", action = null)
            },
            colors = IconButtonDefaults.iconButtonColors(contentColor = Color.White, disabledContentColor = Color.Gray),
        ) {
            Box(
                Modifier.size(24.dp).then(
                    if (chosen) Modifier.background(scheme.primary, CircleShape)
                    else Modifier.border(2.dp, LocalContentColor.current, CircleShape)
                ),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Default.Check, null, Modifier.size(16.dp),
                    tint = if (chosen) scheme.onPrimary else LocalContentColor.current.copy(alpha = .55f))
            }
        }
    }
}

@Composable
internal fun ViewerNavigation(index: Int, total: Int, zoomed: Boolean, fit: () -> Unit, move: (Int) -> Unit) {
    Row(
        Modifier.fillMaxWidth().background(Color.Black.copy(alpha = .76f)).padding(vertical = 4.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val colors = IconButtonDefaults.iconButtonColors(
            contentColor = Color.White, disabledContentColor = Color.White.copy(alpha = 0.32f),
        )
        IconButton({ move(-1) }, Modifier.size(48.dp), enabled = index > 0, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, "Previous photo", Modifier.size(28.dp))
        }
        Box(Modifier.widthIn(min = 76.dp).weight(1f, fill = false), contentAlignment = Alignment.Center) {
            Text("${index + 1} / $total", style = MaterialTheme.typography.titleSmall, maxLines = 1)
        }
        IconButton({ move(1) }, Modifier.size(48.dp), enabled = index + 1 < total, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, "Next photo", Modifier.size(28.dp))
        }
        if (zoomed) {
            TextButton(onClick = fit, modifier = Modifier.heightIn(min = 48.dp),
                colors = ButtonDefaults.textButtonColors(contentColor = Color.White)) {
                Text("Fit to screen", maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}
