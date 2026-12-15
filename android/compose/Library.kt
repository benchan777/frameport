@file:OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)
package app.frameport

import androidx.compose.foundation.*
import androidx.compose.foundation.gestures.*
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.*
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.*
import kotlinx.coroutines.*
import org.json.*

data class ImportPlan(val all: List<Int>, val fresh: List<Int>, val newOnly: Boolean)

fun Album.source(i: Int) = rows?.getOrNull(i)?.i("Index") ?: i
fun Album.files(i: Int) = listOfNotNull(source(i), rows?.getOrNull(i)?.optJSONObject("Pair")?.i("Index"))
fun Album.resetView(name: String = "All", records: List<JSONObject>? = null) {
    format = name
    rows = records
    page = 0
    resetTiles()
    dates.clear()
    records?.forEachIndexed { i, row ->
        val day = row.s("Day")
        if (day.isNotEmpty() && day !in dates) dates[day] = i
    }
    selected = emptySet()
}
fun Album.beginImport(ids: List<Int>) {
    if (ids.isEmpty() || ui.closing || ui.album !== this || ui.transfer) return
    batch = Batch(this, ids).also { it.start() }
}
private fun JSONObject.records(): List<JSONObject> {
    val array = getJSONArray("rows")
    return List(array.length()) { array.getJSONObject(it) }
}
fun Album.inspect(filter: String? = null, newOnly: Boolean = false) {
    if (!enabled) return
    if (filter == "All") return resetView()
    checking = true
    checkMessage = "Checking photos…"
    checkJob = ui.launchUi {
        try {
            val records = mutableListOf<JSONObject>()
            if (filter != null || newOnly) {
                var cursor = 0
                while (true) {
                    if (ui.closing || ui.album !== this) return@launchUi
                    checkMessage = "Checking $cursor of ${ui.gallery?.i("count")}"
                    val result = ui.obj("catalogue", "Index" to cursor, "Option" to (filter ?: format))
                    if (result.has("rows")) {
                        records.addAll(result.records())
                        break
                    }
                    cursor = result.i("next")
                }
            } else {
                val ids = selected.sorted().flatMap { files(it) }
                for (part in ids.chunked(12)) {
                    if (ui.closing || ui.album !== this) return@launchUi
                    checkMessage = "Checking ${records.size} of ${ids.size}"
                    records.addAll(ui.obj("catalogue", "Indices" to JSONArray(part)).records())
                }
            }
            if (ui.closing || ui.album !== this) return@launchUi
            val flat = records.flatMap { listOfNotNull(it, it.optJSONObject("Pair")) }
            val ids = flat.map { it.i("Index") }
            val fresh = flat.filterNot { it.b("Saved") }.map { it.i("Index") }
            flat.filter { it.b("Saved") }.forEach { marked[it.i("Index")] = true }
            when {
                filter != null -> resetView(filter, records)
                ids.isEmpty() || (newOnly && fresh.isEmpty()) -> ui.toast("No matching photos to import")
                !newOnly && fresh.size == ids.size -> beginImport(ids)
                else -> plan = ImportPlan(ids, fresh, newOnly)
            }
        } finally {
            checking = false
            checkMessage = ""
        }
    }
}

@Composable
fun Album.LibraryActions() {
    var menu by remember { mutableStateOf(false) }
    val canCheck = enabled && !scanning && selected.isEmpty() && refresh.isEmpty()
    if (checking && checkMessage.isNotEmpty()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp),verticalAlignment = Alignment.CenterVertically) {
            Text(checkMessage, Modifier.weight(1f))
            TextButton({ checkJob?.cancel() }) { Text("Stop") }
        }
    } else if (selected.isEmpty()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp),verticalAlignment = Alignment.CenterVertically) {
            Box {
                OutlinedButton({ menu = true }, enabled = canCheck) { Text("Format · $format") }
                DropdownMenu(menu, { menu = false }) {
                    listOf("All","RAW","JPEG","Prefer RAW","Pairs").forEach { label ->
                        DropdownMenuItem(
                            { Text(when(label) {
                                "Pairs" -> "Pairs · import both"
                                "Prefer RAW" -> "Prefer RAW · hide paired JPEGs"
                                else -> label
                            }) },
                            { menu = false; inspect(label) },
                        )
                    }
                }
            }
            Spacer(Modifier.weight(1f))
            FilledTonalButton({ inspect(newOnly = true) },enabled = canCheck && rows?.isEmpty() != true) { Text("Import new") }
        }
    } else if (!ui.transfer) {
        selectionGap(selected)?.let { span ->
            FilledTonalButton(
                onClick = { range(span) },
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
                enabled = enabled,
            ) { Text("Select photos in between") }
        }
    }
    plan?.let { pending ->
        AlertDialog(
            onDismissRequest = { plan = null },
            title = { Text("Review import") },
            text = { Text("${pending.all.size - pending.fresh.size} of ${pending.all.size} files were previously imported on this device. History starts with this release and includes all destinations.") },
            confirmButton = {
                Column {
                    if (pending.fresh.isNotEmpty()) TextButton({ plan = null; beginImport(pending.fresh) }) { Text("Import ${pending.fresh.size} new") }
                    if (!pending.newOnly) TextButton({ plan = null; beginImport(pending.all) }) { Text("Import all ${pending.all.size} including copies") }
                }
            },
            dismissButton = { TextButton({ plan = null }) { Text("Cancel") } },
        )
    }
}

@Composable
fun Album.Viewer(i: Int, total: Int) {
    fun move(delta: Int) {
        if (i + delta in 0 until total) {
            viewing = i + delta
            page = (i + delta) / PAGE_SIZE
        }
    }
    Dialog({ viewing = null }, DialogProperties(usePlatformDefaultWidth = false)) {
        val tile = visibleTile(i)
        var image by remember(i) { mutableStateOf<ImageBitmap?>(null) }
        var status by remember(i) { mutableStateOf("Loading preview…") }
        var zoom by remember(i) { mutableFloatStateOf(1f) }
        var pan by remember(i) { mutableStateOf(Offset.Zero) }
        LaunchedEffect(i) {
            ui.whileVisible {
                if (image != null) return@whileVisible
                try {
                    val index = source(i)
                    if (tiles[i] == null) {
                        val v = ui.obj("preview","Index" to index) as GalleryReply
                        store(i, Tile(v.s("name"),v.b("photo"),decode(v.image),v.optLong("size")))
                        if (v.b("saved")) marked[index] = true
                        trim()
                    }
                    delay(220)
                    if (tiles[i]?.photo == true) {
                        val v = ui.obj("largePreview","Index" to index) as GalleryReply
                        image = decode(v.image,3072)
                    }
                    status = if (image == null) "Thumbnail only" else "Preview"
                } catch (e: CancellationException) { throw e }
                catch (e: Exception) { status = if (tiles[i]?.bitmap == null) "Preview unavailable" else "Thumbnail only" }
            }
        }
        Surface(Modifier.fillMaxSize(), color = Color.Black, contentColor = Color.White) {
            Column(Modifier.safeDrawingPadding()) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton({ viewing = null }) { Text("Close",color=Color.White) }
                    Text(tile?.name ?: "Photo ${i+1}",Modifier.weight(1f),maxLines=1)
                    TextButton({ toggleSelection(i) }, enabled = tile?.photo == true) { Text(if(i in selected) "Deselect" else "Select",color=Color.White) }
                }
                Box(Modifier.weight(1f).fillMaxWidth().clipToBounds()
                    .pointerInput(i) {
                        awaitEachGesture {
                            awaitFirstDown()
                            var swipe = Offset.Zero
                            var navigating = zoom == 1f
                            do {
                                val event = awaitPointerEvent()
                                if (event.changes.size > 1) navigating = false
                                val delta = event.calculatePan()
                                if (navigating) {
                                    swipe += delta
                                } else {
                                    zoom = (zoom * event.calculateZoom()).coerceIn(1f, 8f)
                                    val x = size.width * (zoom-1)/2
                                    val y = size.height * (zoom-1)/2
                                    pan = Offset((pan.x+delta.x).coerceIn(-x,x),(pan.y+delta.y).coerceIn(-y,y))
                                }
                                event.changes.forEach { it.consume() }
                            } while (event.changes.any { it.pressed })
                            if (navigating && kotlin.math.abs(swipe.x) > maxOf(60.dp.toPx(), kotlin.math.abs(swipe.y))) {
                                move(if (swipe.x < 0) 1 else -1)
                            }
                        }
                    }, contentAlignment = Alignment.Center) {
                    (image ?: tile?.bitmap)?.let {
                        Image(it, tile?.name, Modifier.fillMaxSize().graphicsLayer {
                            scaleX = zoom; scaleY = zoom; translationX = pan.x; translationY = pan.y
                        })
                    }
                }
                Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.SpaceEvenly,verticalAlignment=Alignment.CenterVertically) {
                    TextButton({move(-1)},enabled=i>0) { Text("Previous", color=if(i>0) Color.White else Color.Gray) }
                    Text("${i+1} / $total")
                    TextButton({zoom=1f;pan=Offset.Zero}) { Text("Fit",color=Color.White) }
                    TextButton({move(1)},enabled=i+1<total) { Text("Next",color=if(i+1<total) Color.White else Color.Gray) }
                }
                Text(status,Modifier.align(Alignment.CenterHorizontally).padding(bottom=8.dp),style=MaterialTheme.typography.labelSmall)
            }
        }
    }
}
