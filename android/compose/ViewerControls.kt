package app.frameport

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

// Keep chrome legible on the black photo canvas in either app theme.
private val chrome = Color(0xFF252629)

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
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        FilledIconButton(
            onClick = close,
            colors = IconButtonDefaults.filledIconButtonColors(containerColor = chrome, contentColor = Color.White),
            modifier = Modifier.size(48.dp),
        ) {
            Icon(Icons.Default.Close, "Close preview")
        }
        Column(Modifier.weight(1f)) {
            Text(name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (status != null) {
                Text(status, style = MaterialTheme.typography.labelSmall, color = Color.LightGray,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        val scheme = MaterialTheme.colorScheme
        Button(
            onClick = toggle,
            enabled = selectable,
            modifier = Modifier.heightIn(min = 48.dp).semantics {
                selected = chosen
                onClick(label = if (chosen) "Deselect photo" else "Select photo for import", action = null)
            },
            colors = ButtonDefaults.buttonColors(
                containerColor = if (chosen) scheme.primaryContainer else chrome,
                contentColor = if (chosen) scheme.onPrimaryContainer else Color.White,
                disabledContainerColor = chrome,
                disabledContentColor = Color.Gray,
            ),
            contentPadding = PaddingValues(horizontal = 16.dp),
        ) {
            if (chosen) {
                Icon(Icons.Default.Check, null, Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
            }
            Text(if (chosen) "Selected" else "Select", maxLines = 1)
        }
    }
}

@Composable
internal fun ViewerNavigation(index: Int, total: Int, move: (Int) -> Unit) {
    Box(Modifier.fillMaxWidth().padding(vertical = 6.dp), contentAlignment = Alignment.Center) {
        Surface(shape = CircleShape, color = chrome, contentColor = Color.White) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                val colors = IconButtonDefaults.iconButtonColors(
                    contentColor = Color.White, disabledContentColor = Color.White.copy(alpha = 0.32f),
                )
                IconButton({ move(-1) }, Modifier.size(52.dp), enabled = index > 0, colors = colors) {
                    Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, "Previous photo", Modifier.size(28.dp))
                }
                Box(Modifier.widthIn(min = 92.dp).weight(1f, fill = false), contentAlignment = Alignment.Center) {
                    Text("${index + 1} / $total", style = MaterialTheme.typography.titleSmall, maxLines = 1)
                }
                IconButton({ move(1) }, Modifier.size(52.dp), enabled = index + 1 < total, colors = colors) {
                    Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, "Next photo", Modifier.size(28.dp))
                }
            }
        }
    }
}
