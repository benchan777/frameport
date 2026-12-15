@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import android.graphics.ImageDecoder
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.*
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.graphics.*
import androidx.compose.ui.semantics.*
import androidx.compose.ui.unit.dp
import java.nio.ByteBuffer
import kotlinx.coroutines.*
import org.json.*

data class Tile(
    val name: String,
    val photo: Boolean,
    val bitmap: ImageBitmap?,
    val bytes: Long = 0,
)

class GalleryReply(packet: GalleryPacket) : org.json.JSONObject(packet.header) {
    val image = packet.image
}

suspend fun decode(data: ByteBuffer?, limit: Int = 512): ImageBitmap? =
    withContext(Dispatchers.Default) {
        if (data == null || !data.hasRemaining()) return@withContext null
        try {
            val source = ImageDecoder.createSource(data.duplicate())
            ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
                    val longest = maxOf(info.size.width,info.size.height)
                    if (longest > limit) decoder.setTargetSize(
                        (info.size.width.toLong()*limit/longest).toInt().coerceAtLeast(1),
                        (info.size.height.toLong()*limit/longest).toInt().coerceAtLeast(1))
                }
                .asImageBitmap()
        } catch (_: Exception) {
            null
        }
    }

class Album(val ui: Ui) {
    // Observe only the visible page slot. Preloading and eviction of
    // other pages never invalidate the visible grid.
    private val cached = mutableMapOf<Int, Tile>()
    val tiles: Map<Int, Tile> get() = cached
    private val slots = Array(PAGE_SIZE) { mutableStateOf<Tile?>(null) }

    fun visibleTile(index: Int): Tile? =
        if (index / PAGE_SIZE == page) slots[index % PAGE_SIZE].value else null

    fun store(index: Int, tile: Tile) {
        cached[index] = tile
        if (index / PAGE_SIZE == page) slots[index % PAGE_SIZE].value = tile
    }

    fun resetTiles() {
        cached.clear()
        slots.forEach { it.value = null }
    }
    private val budget = minOf(32L * 1024 * 1024, Runtime.getRuntime().maxMemory() / 8)

    fun trim(limit: Long = if (ui.allowPreload) budget else 0L) {
        val start = page * PAGE_SIZE
        val costs =
            tiles.mapValues { (_, tile) ->
                tile.bitmap?.asAndroidBitmap()?.allocationByteCount?.toLong() ?: 0L
            }
        cacheVictims(costs, start, start + PAGE_SIZE, limit).forEach { cached.remove(it) }
    }

    val dates = mutableStateMapOf<String, Int>()
    private var pageIndex by mutableIntStateOf(0)
    var page: Int
        get() = pageIndex
        set(value) {
            if (pageIndex == value) return
            pageIndex = value
            slots.forEachIndexed { offset, state -> state.value = cached[value * PAGE_SIZE + offset] }
        }
    var anchor: Int? = null
    var base = setOf<Int>()
    var selected by mutableStateOf(setOf<Int>())
    var format by mutableStateOf("All")
    var rows by mutableStateOf<List<JSONObject>?>(null)
    val marked = mutableStateMapOf<Int, Boolean>()
    var viewing by mutableStateOf<Int?>(null)
    var plan by mutableStateOf<ImportPlan?>(null)
    var checkJob: Job? = null
    var checkMessage by mutableStateOf("")
    var checking by mutableStateOf(false)
    var offline by mutableStateOf(false)
    var refresh by mutableStateOf("")
    var scanning by mutableStateOf(true)
    var batch by mutableStateOf<Batch?>(null)
    val enabled
        get() = !checking && !ui.transfer && !ui.closing && !offline

    fun clear() {
        ui.feedback("bulk")
        selected = emptySet()
        anchor = null
        base = emptySet()
    }

    fun tap(i: Int) {
        if (!enabled || tiles[i]?.photo != true) return
        ui.feedback("tick")
        base = selected
        if (i in selected) {
            selected -= i
            anchor = null
        } else {
            selected += i
            anchor = i
        }
    }

    fun range(indices: IntRange, replace: Boolean) {
        if (!enabled) return
        checking = true
        ui.feedback("bulk")
        ui.launchUi {
            try {
                val valid = mutableSetOf<Int>()
                for (i in indices) {
                    if (ui.closing || ui.gallery == null) return@launchUi
                    if (tiles[i]?.photo ?: (ui.api("photoType", "Index" to source(i)) == true)) valid += i
                }
                selected = (if (replace) base else selected) + valid
                if (!replace) anchor = null
            } finally {
                checking = false
            }
        }
    }

    fun hold(i: Int) {
        val from = anchor
        if (from == null) tap(i) else range(rangeFrom(from, i), true)
    }
}

@Composable
fun Ui.Gallery(gridModifier: Modifier) {
    val g = gallery ?: return
    val a = remember(g.i("version")) { Album(this) }
    DisposableEffect(a) {
        album = a
        onDispose { a.checkJob?.cancel(); if (album === a) album = null }
    }
    val total = a.rows?.size ?: g.i("count")
    val start = a.page * PAGE_SIZE
    val end = minOf(total, start + PAGE_SIZE)
    var sheet by remember { mutableStateOf("") }
    var menu by remember { mutableStateOf(false) }
    val grid = rememberLazyGridState()
    val enabled = a.enabled
    val count = a.selected.size
    val active = a.viewing == null && !a.checking && panel == "" && !closing && !transfer && !a.offline
    LaunchedEffect(a.page) { grid.scrollToItem(0) }
    LaunchedEffect(a.refresh, closing, a.offline) {
        if (closing || a.offline) return@LaunchedEffect
        var round = 0
        var stable = 0
        val next = a.refresh
        a.scanning = true
        try {
            while (true) {
                val v = gallery ?: break
                if (next == "") {
                    if (
                        v.b("stalled") ||
                            !(v.b("opening") ||
                                v.b("direct") ||
                                round < 36 &&
                                    (v.b("waiting") ||
                                        v.i("count") == 0 ||
                                        v.i("expected") > v.i("count") ||
                                        stable < 5))
                    )
                        break
                    delay(
                        when {
                            v.b("opening") -> 10L
                            v.b("direct") -> 120L
                            v.b("waiting") -> 1000L
                            round < 8 -> 650L
                            else -> 1400L
                        }
                    )
                }
                while (transfer) delay(500)
                val x = obj(next.ifEmpty { "scanGallery" })
                if (!x.b("opening")) round++
                stable = if (x.i("count") == v.i("count")) stable + 1 else 0
                gallery = x
                if (next != "") {
                    a.refresh = ""
                    return@LaunchedEffect
                }
            }
        } catch (e: Exception) {
            if (e is CameraError && e.offline) a.offline = true
            fail(e)
        } finally {
            a.scanning = false
            if (a.refresh == next) a.refresh = ""
        }
    }
    LaunchedEffect(closing, a.offline) {
        if (!closing && !a.offline)
            while (true) {
                delay(12000)
                if (!transfer && !a.scanning)
                    try {
                        api("keepAlive")
                    } catch (e: Exception) {
                        fail(e)
                        break
                    }
            }
    }
    LaunchedEffect(a.format, start, total, active, a.refresh, allowPreload) {
        if (!active || a.refresh != "") return@LaunchedEffect
        whileVisible {
            a.trim()
            val stop = if (allowPreload) minOf(total, end + PAGE_SIZE) else end
            for (i in start until stop) {
                if (i == end) delay(800)
                if (i >= end && !allowPreload) break
                if (i in a.tiles) continue
                try {
                    val v = obj("preview", "Index" to a.source(i), "Option" to if (i >= end) "preload" else "")
                    if (v.b("saved")) a.marked[a.source(i)] = true
                    val day = v.s("day")
                    if (day != "") a.dates[day] = minOf(i, a.dates[day] ?: i)
                    val image = decode((v as GalleryReply).image)
                    if (i >= end && !allowPreload) break
                    a.store(i, Tile(v.s("name"), v.b("photo"), image, v.optLong("size")))
                    a.trim()
                    if (i !in a.tiles) break
                } catch (e: Exception) {
                    if (e is CancellationException) throw e
                    if (i >= end) break
                    if (e is CameraError && e.offline) {
                        a.offline = true
                        fail(e)
                        break
                    }
                    a.store(i, Tile("Unavailable", false, null))
                }
            }
        }
    }
    if (panel != "") return
    fun leave() {
        if (count > 0) sheet = "leave" else connection.stop()
    }
    BackHandler {
        if (!transfer) {
            if (count > 0) a.clear() else leave()
        }
    }
    a.viewing?.let { a.Viewer(it,total) }
    Header(
        if (count > 0) "$count selected" else "Frameport",
        if (count > 0) ({ a.clear() }) else null,
        selection = count > 0,
    ) {
        if (count > 0)
            TextButton({ a.range(itemRange(a.page, total), false) }, enabled = enabled) {
                Text("Select all")
            }
        else
            IconButton(
                {
                    a.resetView(); a.marked.clear()
                    a.refresh = "refreshGallery"
                },
                enabled = enabled && a.refresh == "",
            ) {
                Icon(Icons.Default.Refresh, "Refresh")
            }
        Box {
            IconButton({ menu = true }, enabled = !transfer && !closing) {
                Icon(Icons.Default.MoreVert, "More options")
            }
            DropdownMenu(menu, { menu = false }) {
                fun close() {
                    menu = false
                }
                if (count == 0)
                    DropdownMenuItem(
                        { Text("Select all on this page") },
                        {
                            close()
                            a.range(itemRange(a.page, total), false)
                        },
                        enabled = enabled && total > 0,
                    )
                else
                    DropdownMenuItem(
                        { Text("Clear selection") },
                        {
                            close()
                            a.clear()
                        },
                    )
                DropdownMenuItem(
                    { Text("Save location") },
                    {
                        close()
                        sheet = "folder"
                    },
                )
                DropdownMenuItem(
                    { Text("Settings") },
                    {
                        close()
                        go("Settings")
                    },
                )
                if (logs)
                    DropdownMenuItem(
                        { Text("Gallery diagnostics") },
                        {
                            close()
                            go("Diagnostics")
                        },
                    )
            }
        }
    }
    Surface(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        val canDisconnect = !transfer && !closing
        @Composable
        fun Details(modifier: Modifier) {
            FlowRow(
                modifier
                    .clickable(enabled = canDisconnect, onClickLabel = "Connection details") {
                        sheet = "status"
                    }
                    .heightIn(min = 48.dp)
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp, Alignment.CenterVertically),
                itemVerticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    when {
                        closing -> "Disconnecting…"
                        a.offline -> "Connection lost"
                        else -> "X-E5 · $total items"
                    },
                    style = MaterialTheme.typography.labelLarge,
                )
                Signals()
            }
        }
        @Composable
        fun Disconnect(modifier: Modifier) {
            TextButton(::leave, modifier.heightIn(min = 48.dp), enabled = canDisconnect) {
                Text("Disconnect")
            }
        }
        BoxWithConstraints {
            if (
                maxWidth < 276.dp ||
                    androidx.compose.ui.platform.LocalDensity.current.fontScale > 1.4f
            ) {
                Column {
                    Details(Modifier.fillMaxWidth())
                    Disconnect(Modifier.fillMaxWidth())
                }
            } else {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Details(Modifier.weight(1f))
                    Disconnect(Modifier.padding(end = 4.dp))
                }
            }
        }
    }
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        AssistChip(
            onClick = { sheet = "dates" },
            enabled = enabled && (a.dates.isNotEmpty() || (a.rows == null && g.o("dates").length() > 0)),
            label = { Text("Shooting date") },
            trailingIcon = { Icon(Icons.Default.KeyboardArrowDown, null) },
        )
        Spacer(Modifier.weight(1f))
        if (a.scanning || a.checking) LoadingIndicator(Modifier.size(28.dp))
        if (total == 0 && a.rows == null && !a.scanning)
            TextButton({ a.refresh = "clearFilter" }) { Text("Clear filter") }
    }
    a.LibraryActions()
    if (total == 0 && a.rows != null) {
        Text("No matching photos", Modifier.padding(16.dp))
    } else if (total == 0) {
        var cover by remember { mutableStateOf<ImageBitmap?>(null) }
        val source = (g as? GalleryReply)?.image
        LaunchedEffect(source) { whileVisible { cover = decode(source) } }
        Column(Modifier.padding(20.dp)) {
            Title(
                if (a.scanning) g.s("stage").ifEmpty { "Reading photo list…" }
                else "No photos received"
            )
            Hint(g.o("raw").s("Status"))
            cover?.let { Image(it, null, Modifier.fillMaxWidth().heightIn(max = 160.dp)) }
        }
    }
    LazyVerticalGrid(
        GridCells.Adaptive(104.dp),
        gridModifier.padding(horizontal = 16.dp),
        state = grid,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items((end - start).coerceAtLeast(0), key = { it + start }) { offset ->
            val i = offset + start
            val tile = a.visibleTile(i)
            val chosen by remember(a, i) { derivedStateOf { i in a.selected } }
            val shape = RoundedCornerShape(14.dp)
            Surface(
                Modifier.fillMaxWidth()
                    .semantics { selected = chosen }
                    .combinedClickable(
                        enabled = enabled && tile?.photo == true,
                        onLongClick = { a.hold(i) },
                        onClick = { a.tap(i) },
                    ),
                color =
                    if (chosen) MaterialTheme.colorScheme.primaryContainer
                    else MaterialTheme.colorScheme.surfaceContainer,
                shape = shape,
                border = if (chosen) BorderStroke(2.dp, MaterialTheme.colorScheme.primary) else null,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Box(
                        Modifier.fillMaxWidth().aspectRatio(1f),
                        contentAlignment = Alignment.Center,
                    ) {
                        tile?.bitmap?.let { Image(it, tile.name, Modifier.fillMaxSize()) }
                        if (tile?.photo == true) {
                            FilledTonalIconButton({ a.viewing = i },Modifier.align(Alignment.BottomEnd).padding(3.dp).size(36.dp), enabled=enabled) {
                                Icon(Icons.Default.Search,"Full-screen preview")
                            }
                            val pair = a.files(i)
                            val saved = pair.count { a.marked[it] == true }
                            if (saved > 0 || pair.size > 1) {
                                Surface(Modifier.align(Alignment.TopStart).padding(4.dp),shape=MaterialTheme.shapes.small,color=MaterialTheme.colorScheme.surface) {
                                    Text((if(saved==pair.size) "✓ " else "") + if(pair.size>1) "RAW + JPEG" else "Imported",Modifier.padding(3.dp),style=MaterialTheme.typography.labelSmall)
                                }
                            }
                        }
                        if (chosen)
                            Surface(
                                Modifier.align(Alignment.TopEnd).padding(5.dp),
                                shape = androidx.compose.foundation.shape.CircleShape,
                                color = MaterialTheme.colorScheme.primary,
                            ) {
                                Icon(Icons.Default.Check, "Selected")
                            }
                    }
                    Text(
                        tile?.name ?: "…",
                        Modifier.padding(4.dp),
                        style = MaterialTheme.typography.labelSmall,
                        maxLines = 2,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
    val shortWindow = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp < 500
    @Composable
    fun ImportButton(modifier: Modifier) {
        Button(
            { a.inspect() },
            modifier.heightIn(min = 48.dp),
            enabled = enabled,
        ) {
            Text(importLabel(count))
        }
    }
    Row(
        Modifier.padding(horizontal = 16.dp).fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement =
            if (count > 0 && !shortWindow) Arrangement.Center else Arrangement.Start,
    ) {
        IconButton(
            {
                feedback("tick")
                a.page--
            },
            enabled = enabled && a.page > 0,
        ) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, "Previous page")
        }
        Text("${a.page+1} / ${maxOf(1,(total+23)/24)}")
        IconButton(
            {
                feedback("tick")
                a.page++
            },
            enabled = enabled && end < total,
        ) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, "Next page")
        }
        if (count == 0) {
            Box(Modifier.weight(1f), contentAlignment = Alignment.CenterEnd) {
                TextButton({ sheet = "folder" }) {
                    Text(
                        folder.substringAfterLast('/'),
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                }
            }
        } else if (shortWindow) ImportButton(Modifier.weight(1f))
    }
    if (count > 0 && !shortWindow)
        ImportButton(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 8.dp))
    if (sheet != "")
        ModalBottomSheet({ sheet = "" }) {
            Column(
                Modifier.padding(18.dp).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                when (sheet) {
                    "folder" -> Folder()
                    "dates" -> {
                        Title("Jump to shooting date")
                        val dates = a.dates.toMutableMap()
                        val all = if (a.rows == null) g.o("dates") else JSONObject()
                        all.keys().forEach { dates[it] = all.i(it) }
                        for (day in dates.keys.sortedDescending()) TextButton(
                            {
                                a.page = dates.getValue(day) / PAGE_SIZE
                                sheet = ""
                            },
                            Modifier.fillMaxWidth(),
                        ) {
                            Text(day)
                        }
                    }
                    "status" -> {
                        Title("X-E5 · Connection details")
                        Signals()
                        Hint(ble.detail)
                        Hint(wifi.detail)
                        Hint(g.o("raw").s("Status"))
                    }
                    "leave" -> {
                        Title("Disconnect and clear selection?")
                        Button({
                            sheet = ""
                            connection.stop()
                        }) {
                            Text("Disconnect")
                        }
                        TextButton({ sheet = "" }) { Text("Cancel") }
                    }
                }
            }
        }
    a.batch?.let { it.Progress() }
}
