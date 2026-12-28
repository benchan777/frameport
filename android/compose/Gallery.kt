@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
    ExperimentalLayoutApi::class,
)

package app.frameport

import android.graphics.ImageDecoder
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.res.painterResource
import androidx.compose.animation.core.*
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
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
    val key: String = "",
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
    val recheck = mutableSetOf<Int>()
    private val cached = mutableMapOf<Int, Tile>()
    val tiles: Map<Int, Tile> get() = cached
    private val slots = Array(PAGE_SIZE) { mutableStateOf<Tile?>(null) }

    fun visibleTile(index: Int): Tile? =
        if (index / PAGE_SIZE == page) slots[index % PAGE_SIZE].value else null

    fun store(index: Int, tile: Tile) {
        cached[index] = tile
        if (index / PAGE_SIZE == page) slots[index % PAGE_SIZE].value = tile
    }

    // Only called by the import loop after the previous original was saved.
    suspend fun loadBetweenFiles() {
        val total = rows?.size ?: ui.gallery?.i("count") ?: return
        val i = itemRange(page,total).firstOrNull { it !in tiles } ?: return
        try {
            val v = ui.obj("preview", "Index" to source(i))
            val image = decode((v as GalleryReply).image)
            if (ui.album !== this) return
            store(i, Tile(v.s("name"),v.b("photo"),image,v.optLong("size"),v.s("thumbnailKey")))
            val day = v.s("day")
            if (day.isNotEmpty()) dates[day] = minOf(i, dates[day] ?: i)
            trim()
        } catch (e: CameraError) {
            if (e.offline) throw e
            // Leave it pending for the normal loader.
        }
    }

    fun retryTile(index: Int) {
        cached.remove(index)
        if (index / PAGE_SIZE == page) slots[index % PAGE_SIZE].value = null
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
    var beforeDrag by mutableStateOf<Set<Int>?>(null)
    var selected by mutableStateOf(setOf<Int>())
    var format by mutableStateOf("All")
    var rows by mutableStateOf<List<JSONObject>?>(null)
    var destinationRevision by mutableIntStateOf(0)
    fun invalidateCopies() {
        destinationRevision++
        marked.clear()
        plan = null
    }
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
    }

    fun toggleSelection(i: Int) {
        if (!enabled || tiles[i]?.photo != true) return
        ui.feedback("tick")
        if (i in selected) {
            selected -= i
        } else {
            selected += i
        }
    }

    fun range(indices: IntRange) {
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
                selected += valid
            } finally {
                checking = false
            }
        }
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
    var columns by remember { mutableIntStateOf(host.prefs.getInt("galleryColumns", 3).coerceIn(2, 4)) }
    var sizing by remember { mutableStateOf(false) }
    val enabled = a.enabled
    val count = if (transfer) 0 else a.selected.size
    val shortWindow = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp < 500
    val active = a.viewing == null && !a.checking && panel == "" && !closing && !transfer && !a.offline
    val visibleIds = (start until end).flatMap { a.files(it) }
    val loaded = (start until end).count { a.visibleTile(it) != null }
    LaunchedEffect(visibleIds, active, a.refresh, a.destinationRevision, loaded == end - start) {
        if (!active || a.refresh.isNotEmpty() || visibleIds.isEmpty()) return@LaunchedEffect
        whileVisible {
            while (isActive) {
                val found = try { a.verified(visibleIds) }
                    catch (e: CancellationException) { throw e }
                    catch (_: Exception) { emptySet() }
                ensureActive()
                visibleIds.forEach { if (it in found) a.marked[it] = true else a.marked.remove(it) }
                delay(if (loaded < end - start) 1500L else 10000L)
            }
        }
    }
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
                    if (next == "refreshGallery") {
                        a.recheck.clear()
                        a.tiles.keys.mapTo(a.recheck) { a.source(it) }
                        if (a.rows != null) a.inspect(a.format, refreshing = true)
                        else {
                            // Keep the page and selection. Camera handles only append during a session.
                            a.tiles.filterValues { it.bitmap == null }.keys.forEach { a.retryTile(it) }
                        }
                    }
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
            // Re-evaluate visibility between requests without cancelling camera I/O on scroll.
            val pending = (start until stop).filterTo(linkedSetOf()) { it !in a.tiles || (it < end && a.source(it) in a.recheck) }
            var preloading = false
            while (pending.isNotEmpty()) {
                val i = grid.layoutInfo.visibleItemsInfo.firstNotNullOfOrNull {
                    (it.key as? Int)?.takeIf { index -> index in pending && index < end }
                } ?: pending.first()
                pending.remove(i)
                if (i >= end && !preloading) {
                    preloading = true
                    delay(800)
                }
                if (i >= end && !allowPreload) break
                val prior = a.tiles[i]
                if (prior != null && a.source(i) !in a.recheck) continue
                try {
                    val v = obj("preview", "Index" to a.source(i), "Option" to if (prior != null) "validate" else if (i >= end) "preload" else "",
                        "ID" to (prior?.key ?: ""))
                    ensureActive()
                    if (v.b("unchanged")) {
                        a.recheck.remove(a.source(i))
                        continue
                    }
                    val day = v.s("day")
                    if (day != "") a.dates[day] = minOf(i, a.dates[day] ?: i)
                    val image = decode((v as GalleryReply).image)
                    if (i >= end && !allowPreload) break
                    a.recheck.remove(a.source(i))
                    a.store(i, Tile(v.s("name"), v.b("photo"), image, v.optLong("size"), v.s("thumbnailKey")))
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
                    if (prior == null) a.store(i, Tile("Unavailable", false, null))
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
    val pageCount = (end - start).coerceAtLeast(0)
    val loading = loaded < pageCount && !a.offline && !closing
    val canDisconnect = !transfer && !closing
    val largeText = androidx.compose.ui.platform.LocalDensity.current.fontScale > 1.25f
    val narrow = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp < 360
    val wrapSelection = largeText || (count > 0 && narrow)
    @Composable
    fun SelectPage() {
        TextButton({ a.range(itemRange(a.page, total)) }, enabled = enabled && total > 0) {
            Text("Select page")
        }
    }
    Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically) {
        if (count > 0) IconButton({ a.clear() }) {
            Icon(Icons.Default.Close, "Clear selection")
        }
        Text(galleryHeading(total, count, transfer, a.scanning), Modifier.weight(1f),
            style = MaterialTheme.typography.titleMedium, fontWeight = androidx.compose.ui.text.font.FontWeight.Bold)
        if (!transfer && !wrapSelection) SelectPage()
        IconButton(::leave, enabled = canDisconnect) {
            Icon(painterResource(R.drawable.disconnect), "Disconnect camera")
        }
        Box {
            IconButton({ menu = true }, enabled = !transfer && !closing) {
                Icon(Icons.Default.MoreVert, "More options")
            }
            DropdownMenu(menu, { menu = false }) {
                fun close() {
                    menu = false
                }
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
    FlowRow(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        FlowRow(
            Modifier.clickable(enabled = canDisconnect, onClickLabel = "Connection details") {
                sheet = "status"
            }.padding(vertical = 4.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            itemVerticalAlignment = Alignment.CenterVertically,
        ) {
            Text(when {
                closing -> closeStage
                a.offline -> "Connection lost"
                loading && !transfer -> "Thumbnails · $loaded of $pageCount"
                else -> "X-E5 · Connected"
            }, style = MaterialTheme.typography.labelMedium)
            Signals()
        }
        if (!transfer && wrapSelection) SelectPage()
    }
    if (a.batch?.browsing != true) Row(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val gap = selectionGap(a.beforeDrag ?: a.selected)
        if (gap == null || !shortWindow) a.FormatFilter(Modifier.weight(1f))
        if (gap != null && shortWindow) {
            val span = gap
            AssistChip(
                modifier = Modifier.weight(1f).semantics { contentDescription = "Select photos in between" },
                onClick = { a.range(span) },
                enabled = enabled,
                label = { Text("Select between", maxLines = 2) },
            )
        }
        AssistChip(
            modifier = Modifier.weight(1f),
            onClick = { sheet = "dates" },
            enabled = enabled && (a.dates.isNotEmpty() || (a.rows == null && g.o("dates").length() > 0)),
            label = { Text("Shooting date", maxLines = 2) },
            trailingIcon = { Icon(Icons.Default.KeyboardArrowDown, null) },
        )
        Box(Modifier.size(48.dp), contentAlignment = Alignment.Center) {
            IconButton({ a.invalidateCopies(); a.refresh = "refreshGallery" }, enabled = enabled && !a.scanning && !loading && a.refresh.isEmpty()) {
                Icon(Icons.Default.Refresh, "Refresh")
            }
        }
    }
    if (total == 0 && a.rows == null && !a.scanning)
        TextButton({ a.refresh = "clearFilter" }) { Text("Clear filter") }
    a.LibraryActions()
    if (total == 0 && a.rows != null) {
        Text("No matching photos", Modifier.padding(16.dp))
    } else if (total == 0 && !a.scanning) {
        Title("No photos received")
    }
    val progressBar = Modifier.fillMaxWidth().height(2.dp)
    when {
        loading && !transfer -> LinearProgressIndicator({ loaded.toFloat() / pageCount }, progressBar)
        a.scanning || a.checking || a.refresh.isNotEmpty() -> LinearProgressIndicator(progressBar)
        else -> Spacer(progressBar)
    }
    // All visible placeholders share one animation, read only during drawing.
    a.batch?.CompactProgress()
    if (loading && transfer) Hint("Thumbnails load between files and resume after import.")
    val pulse = if (loading && !transfer) rememberInfiniteTransition(label = "Loading photos").animateFloat(
        initialValue = 0.48f, targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(900), RepeatMode.Reverse),
        label = "Thumbnail placeholder",
    ) else null
    // The confirmation overlays only the grid, leaving its constraints and the pager fixed.
    Box(gridModifier.fillMaxWidth()) {
        LazyVerticalGrid(
            GridCells.Fixed(columns),
            Modifier.fillMaxSize().padding(start = 16.dp, end = 16.dp, top = 4.dp).selectAcross(a, grid),
            state = grid,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (a.scanning && total == 0) {
                items(PAGE_SIZE) {
                    Box(Modifier.fillMaxWidth().aspectRatio(1f).background(MaterialTheme.colorScheme.surfaceContainerHigh,RoundedCornerShape(14.dp)))
                }
            }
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
                            onClickLabel = if (count == 0) "Open preview" else if (chosen) "Deselect photo" else "Select photo for import",
                            onLongClickLabel = if (chosen) "Deselect photo" else "Select photo for import",
                            onLongClick = { a.toggleSelection(i) },
                            onClick = { if (a.selected.isEmpty()) a.viewing = i else a.toggleSelection(i) },
                        ),
                    color =
                        if (chosen) MaterialTheme.colorScheme.primaryContainer
                        else MaterialTheme.colorScheme.surfaceContainer,
                    shape = shape,
                    border = if (chosen) BorderStroke(2.dp, MaterialTheme.colorScheme.primary) else null,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(
                            Modifier.fillMaxWidth().aspectRatio(1.18f),
                            contentAlignment = Alignment.Center,
                        ) {
                            val thumbnailAlpha by animateFloatAsState(
                                if (tile?.bitmap == null) 0f else 1f, tween(150), label = "Thumbnail"
                            )
                            if (tile == null) {
                                Box(Modifier.fillMaxSize().padding(6.dp)
                                    .graphicsLayer { alpha = pulse?.value ?: 1f }
                                    .background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(10.dp)))
                            }
                            tile?.bitmap?.let { Image(it, tile.name, Modifier.fillMaxSize().graphicsLayer { alpha = thumbnailAlpha }) }
                            if (tile?.photo == true) {
                                val pair = a.files(i)
                                val saved = pair.count { a.marked[it] == true }
                                if (saved > 0 || pair.size > 1) {
                                    Surface(Modifier.align(Alignment.TopStart).padding(4.dp),
                                        shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surface.copy(alpha = .91f)) {
                                        Row(verticalAlignment = Alignment.CenterVertically) {
                                            if (saved in 1 until pair.size) Text("◐", Modifier.padding(horizontal = 4.dp).semantics {
                                                contentDescription = "One of two files in this folder"
                                            })
                                            if (saved == pair.size) Icon(painterResource(R.drawable.download_done), "In this import folder",
                                                Modifier.size(22.dp).padding(2.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                            if (pair.size > 1) Text("RAW + JPEG", Modifier.padding(3.dp), style = MaterialTheme.typography.labelSmall)
                                        }
                                    }
                                }
                            }
                            a.batch?.let { batch ->
                                if (batch.active(i)) LinearProgressIndicator({ batch.progress },
                                    Modifier.align(Alignment.BottomCenter).fillMaxWidth().height(5.dp))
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
                            tile?.name ?: " ",
                            Modifier.padding(4.dp),
                            style = MaterialTheme.typography.labelLarge,
                            minLines = 1, maxLines = 2,
                            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
        a.batch?.CompletionSnackbar(Modifier.align(Alignment.BottomCenter))
    }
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
            if (count > 0 && shortWindow) Arrangement.Start else Arrangement.Center,
    ) {
        IconButton({ sheet = "folder" }, enabled = !transfer) {
            Icon(painterResource(R.drawable.folder), "Import folder")
        }
        Spacer(Modifier.weight(1f))
        if (total > 0) {
            val pages = (total + PAGE_SIZE - 1) / PAGE_SIZE
            @Composable
            fun Arrow(previous: Boolean) {
                val available = !closing && !a.checking && (if (previous) a.page > 0 else end < total)
                Box(
                    Modifier.size(48.dp).combinedClickable(
                        enabled = available,
                        role = androidx.compose.ui.semantics.Role.Button,
                        onLongClickLabel = if (previous) "First page" else "Last page",
                        onLongClick = { a.page = if (previous) 0 else pages - 1 },
                        onClick = {
                            feedback("tick")
                            a.page += if (previous) -1 else 1
                        },
                    ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        if (previous) Icons.AutoMirrored.Filled.KeyboardArrowLeft else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                        if (previous) "Previous page" else "Next page",
                        tint = if (available) LocalContentColor.current else LocalContentColor.current.copy(alpha = .38f),
                    )
                }
            }
            Arrow(true)
            TextButton({ sheet = "jump" }, modifier = Modifier.semantics { contentDescription = "Jump to page" }, enabled = !closing && !a.checking, contentPadding = PaddingValues(4.dp)) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("${a.page+1} / $pages")
                        Icon(Icons.Default.KeyboardArrowDown, null, Modifier.size(16.dp))
                    }
                    Text("${start+1}–$end of $total", style = MaterialTheme.typography.labelSmall)
                }
            }
            if (sheet == "jump") {
                var number by remember { mutableStateOf("") }
                val target = jumpIndex(number,pages)
                val focus = remember { androidx.compose.ui.focus.FocusRequester() }
                fun jump(n: Int) {
                    if (n in 1..pages) { a.page = n-1; sheet = ""; feedback("tick") }
                }
                AlertDialog(onDismissRequest = { sheet = "" }, title = { Text("Go to page") },
                    text = {
                        Column {
                            Hint("Current page ${a.page + 1} of $pages")
                            LaunchedEffect(Unit) { focus.requestFocus() }
                            OutlinedTextField(number, { number = it.filter(Char::isDigit).take(8) },
                                label = { Text("Page 1–$pages") }, singleLine = true,
                                modifier = Modifier.focusRequester(focus),
                                keyboardActions = androidx.compose.foundation.text.KeyboardActions(onGo = { target?.let { jump(it + 1) } }),
                                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                                    keyboardType = androidx.compose.ui.text.input.KeyboardType.Number,
                                    imeAction = androidx.compose.ui.text.input.ImeAction.Go,
                                ))
                            Row {
                                TextButton({ jump(1) }) { Text("First page") }
                                TextButton({ jump(pages) }) { Text("Last page") }
                            }
                        }
                    },
                    confirmButton = { TextButton({ target?.let { jump(it+1) } },enabled = target != null) { Text("Go") } },
                    dismissButton = { TextButton({ sheet = "" }) { Text("Cancel") } })
            }
            Arrow(false)
        }
        Spacer(Modifier.weight(1f))
        Box {
            IconButton({ sizing = true }) {
                Icon(painterResource(R.drawable.grid), "Thumbnail size · $columns columns")
            }
            DropdownMenu(sizing, { sizing = false }) {
                listOf("Large", "Medium", "Small").forEachIndexed { index, label ->
                    val size = index + 2
                    DropdownMenuItem(
                        text = { Text("$label · $size columns") },
                        trailingIcon = { if (columns == size) Icon(Icons.Default.Check, "Selected") },
                        onClick = {
                            sizing = false
                            columns = size
                            host.prefs.edit().putInt("galleryColumns", size).apply()
                            feedback("tick")
                        },
                    )
                }
            }
        }
        if (count > 0 && shortWindow) ImportButton(Modifier.weight(4f))
    }
    if (count > 0 && !shortWindow) {
        Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            val span = selectionGap(a.beforeDrag ?: a.selected)
            if (span != null) OutlinedButton(
                { a.range(span) },
                Modifier.weight(1f).heightIn(min = 48.dp).semantics { contentDescription = "Select photos in between" },
                enabled = enabled,
                contentPadding = PaddingValues(6.dp)
            ) { Text("Select between") }
            ImportButton(Modifier.weight(1.2f))
        }
    }
    if (sheet != "" && sheet != "jump")
        ModalBottomSheet({ sheet = "" }) {
            Column(
                Modifier.padding(18.dp).then(
                    if (sheet == "dates") Modifier else Modifier.verticalScroll(rememberScrollState())
                ),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                when (sheet) {
                    "folder" -> Folder()
                    "dates" -> {
                        Title("Jump to shooting date")
                        val dates = a.dates.toMutableMap()
                        val all = if (a.rows == null) g.o("dates") else JSONObject()
                        all.keys().forEach { dates[it] = all.i(it) }
                        val month = java.time.format.DateTimeFormatter.ofPattern("LLLL yyyy")
                        val fullDate = java.time.format.DateTimeFormatter.ofLocalizedDate(
                            java.time.format.FormatStyle.LONG
                        )
                        val groups = dates.keys.sortedDescending().map { key ->
                            key to runCatching { java.time.LocalDate.parse(key) }.getOrNull()
                        }.groupBy { it.second?.format(month) ?: "Other dates" }
                        LazyColumn(Modifier.fillMaxWidth().weight(1f, fill = false)) {
                            for ((heading, days) in groups) {
                                stickyHeader {
                                    Surface(color = BottomSheetDefaults.ContainerColor) {
                                        Text(heading, Modifier.fillMaxWidth().padding(vertical = 10.dp),
                                            color = MaterialTheme.colorScheme.primary,
                                            style = MaterialTheme.typography.titleSmall)
                                    }
                                }
                                items(days.size) { index ->
                                    val (key, date) = days[index]
                                    val pageIndex = dates.getValue(key) / PAGE_SIZE
                                    TextButton(
                                        { a.page = pageIndex; sheet = "" },
                                        Modifier.fillMaxWidth(),
                                    ) {
                                        Text(date?.format(fullDate) ?: key, Modifier.weight(1f))
                                        Hint("Page ${pageIndex + 1}")
                                    }
                                }
                            }
                        }
                    }
                    "status" -> {
                        Title("X-E5 · Connection details")
                        Signals()
                        Hint("Bluetooth · " + signalQuality(ble.dbm, true))
                        Hint("Wi-Fi · " + signalQuality(wifi.dbm, false))
                        Hint(wakeDescription(ble.detail))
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
    if (sheet != "jump" || transfer) a.batch?.let { it.Progress() }
}
