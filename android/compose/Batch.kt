@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.*
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.*

class Batch(val album: Album, private val ids: List<Int>) {
    private val ui = album.ui
    private val positions = buildMap<Int,Int> {
        album.rows?.indices?.forEach { i -> album.files(i).forEach { put(it,i) } }
    }
    private val requested = ids.toHashSet()
    private fun position(i:Int) = positions[i] ?: i
    private fun tile(i:Int) = album.tiles[position(i)]?.takeIf { album.source(position(i)) == i }
    private var untracked = 0
    private var minimized by mutableStateOf(false)
    private var done by mutableIntStateOf(0)
    private var file by mutableStateOf(ImportReading(""))
    private var overallSeconds by mutableStateOf<Long?>(null)
    private val sizes = BatchSizes(ids.map { tile(it)?.bytes ?: 0L })
    private val liveRate = LiveRate()
    private var displayRate by mutableStateOf<Double?>(null)
    private val history = ArrayDeque<Pair<Long, Double>>()
    private var started = 0L
    private var stopping by mutableStateOf(false)
    private var saving by mutableStateOf(false)
    private var message by mutableStateOf("")
    private var savedBytes by mutableLongStateOf(0)
    private var token = 0
    private var index by mutableIntStateOf(-1)

    private var elapsed by mutableLongStateOf(0)
    fun active(i:Int) = ui.transfer && index >= 0 && position(index) == i
    val progress: Float get() = if(file.size > 0) (file.received.toFloat()/file.size).coerceIn(0f,1f) else 0f

    fun start() {
        ui.recentImport = ""
        ui.host.prepareImportAlerts()
        val batchStart = android.os.SystemClock.elapsedRealtime()
        ui.transfer = true
        ui.feedback("bulk")
        ui.launchUi {
            try {
                for (i in ids) {
                    if (stopping) break
                    started = android.os.SystemClock.elapsedRealtime()
                    index = i
                    val key = ++ui.serial
                    token = key
                    file = ImportReading(tile(i)?.name ?: "")
                    val poll =
                        ui.launchUi {
                            // Only the display sampler follows activity visibility.
                            ui.whileVisible {
                                while (token == key) {
                                    delay(PROGRESS_INTERVAL_MS)
                                    val v = ui.api("importProgress", "Index" to i, "Token" to key)
                                    if (v is JSONObject && token == key) {
                                        file =
                                            ImportReading(
                                                v.s("name"),
                                                v.optLong("received"),
                                                v.optLong("size"),
                                                v.optDouble("rate", 0.0),
                                            )
                                        updateEstimate(file)
                                    }
                                }
                            }
                        }
                    val result =
                        try {
                            ui.obj("import", "Index" to i, "Token" to key)
                        } finally {
                            token = 0
                            poll.cancel()
                        }
                    if (result.b("offline")) album.offline = true
                    if (result.b("stopped")) break
                    val bytes = result.optLong("size")
                    file =
                        ImportReading(result.s("name"), bytes, bytes, result.optDouble("rate", 0.0))
                    val seconds = (android.os.SystemClock.elapsedRealtime() - started) / 1000.0
                    if (bytes > 0 && seconds > 0) {
                        history.addLast(bytes to seconds)
                        if (history.size > 5) history.removeFirst()
                    }
                    savedBytes += bytes
                    if (result.b("tracked")) album.marked[i] = true else untracked++
                    val pos = position(i)
                    val last = album.files(pos).last()
                    if (last == i || last !in requested) album.selected -= pos
                    done++
                    updateEstimate(ImportReading(""))
                    if (album.offline) break
                    if (minimized && !stopping && done < ids.size && ui.allowPreload) {
                        file = ImportReading("")
                        album.loadBetweenFiles()
                    }
                }
            } catch (e: CameraError) {
                message = e.message.orEmpty()
                if (e.offline) album.offline = true
            } finally {
                elapsed = (android.os.SystemClock.elapsedRealtime() - batchStart)/1000
                ui.transfer = false
                if (done == ids.size && done > 0) {
                    ui.recentFolder = ui.folder
                    ui.recentImport = (if (done == 1) "1 photo imported" else "$done photos imported") +
                        " · " + savedBytes.mb() + " · " + importDuration(elapsed)
                    ui.host.importComplete(ui.recentImport)
                }
                if (untracked > 0) ui.toast("$untracked saved without import history")
                ui.feedback(if (done == ids.size) "success" else if (stopping) "tap" else "failure")
                ui.api(
                    "batchEnd",
                    "Count" to ids.size,
                    "Done" to done,
                    "Stopped" to (stopping && message == ""),
                )
            }
        }
    }

    private fun updateEstimate(current: ImportReading) {
        val rate = liveRate.sample(android.os.SystemClock.elapsedRealtime(), savedBytes + current.received) ?: return
        displayRate = rate
        overallSeconds =
            batchEtaSeconds(ids.size - done, done, savedBytes, current.copy(rate = rate), history, sizes)
                ?: overallSeconds
    }

    private fun stop() {
        stopping = true
        ui.feedback()
        val key = token
        ui.launchUi {
            while (key != 0 && token == key) {
                when (ui.api("stopImport", "Index" to index, "Token" to key)) {
                    "saving" -> {
                        saving = true
                        break
                    }
                    "stopping" -> break
                    else -> delay(80)
                }
            }
        }
    }

    private val quiet get() = quietSuccess(minimized, done, ids.size, untracked, album.offline)
    val browsing get() = minimized && ui.transfer

    @Composable
    fun CompletionSnackbar(modifier: Modifier) {
        if (ui.transfer || !quiet) return
        val accessibility = androidx.compose.ui.platform.LocalAccessibilityManager.current
        fun dismiss() {
            if (album.batch === this@Batch) album.batch = null
        }
        LaunchedEffect(this@Batch) {
            delay(accessibility?.calculateRecommendedTimeoutMillis(
                originalTimeoutMillis = 5000L, containsText = true, containsControls = true
            ) ?: 5000L)
            dismiss()
        }
        Snackbar(
            modifier = modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            action = {
                if (ui.folder == ui.recentFolder) TextButton({
                    dismiss()
                    ui.launchUi { ui.api("show") }
                }, colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.inversePrimary)) {
                    Text("Open folder")
                }
            },
        ) {
            Text(ui.recentImport.substringBefore(" · "))
        }
    }

    @Composable
    fun CompactProgress() {
        if (!browsing) return
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("$done of ${ids.size} saved" + (overallSeconds?.let { " · ${importDuration(it)} left" } ?: ""), Modifier.weight(1f))
                TextButton({ minimized = false }) { Text("Details") }
                TextButton(::stop, enabled = !stopping) { Text(if (stopping) "Stopping…" else "Stop") }
            }
            LinearProgressIndicator({ transferProgress(done, ids.size, file.received, file.size, true) }, Modifier.fillMaxWidth())
        }
    }

    @Composable
    fun Progress() {
        val running = ui.transfer
        if (browsing || quiet) return
        val n = file.received
        val size = file.size
        val rate = displayRate
        val part = if (size > 0) n.toFloat() / size else 0f
        val overall = transferProgress(done, ids.size, n, size, running)
        fun dismiss() {
            if (!ui.transfer) album.batch = null
        }
        val sheet =
            rememberModalBottomSheetState(
                skipPartiallyExpanded = true,
                confirmValueChange = { it != SheetValue.Hidden || !ui.transfer },
            )
        ModalBottomSheet(::dismiss, sheetState = sheet) {
            if (!running && done == ids.size && done > 0) {
                Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(20.dp),
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Icon(androidx.compose.material.icons.Icons.Default.Check, null, Modifier.size(36.dp), tint = MaterialTheme.colorScheme.primary)
                    Title(ui.recentImport.substringBefore(" · "))
                    Text(ui.recentImport.substringAfter(" · "))
                    Hint("Saved to " + ui.recentFolder)
                    if (untracked > 0) Hint("$untracked saved without import history")
                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        OutlinedButton({ ui.launchUi { ui.api("show") } }) { Text("Open folder") }
                        Button(::dismiss) { Text("Done") }
                    }
                    if (!album.offline && !ui.closing) TextButton({
                        dismiss()
                        ui.connection.stop()
                    }) { Text("Disconnect camera") }
                }
                return@ModalBottomSheet
            }
            @Composable
            fun Reading(value:String) {
                if (value.isNotBlank()) Text(value, style = MaterialTheme.typography.bodyMedium.copy(fontFeatureSettings="tnum"), color=MaterialTheme.colorScheme.onSurface)
            }
            Column(
                Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.weight(1f)) {
                        Title(when {
                            running -> "Importing " + if (ids.size == 1) "1 photo" else "${ids.size} photos"
                            stopping -> "Import stopped"
                            else -> "Import interrupted"
                        })
                    }
                    if (running) Title("${(overall * 100).toInt()}%")
                }
                if (ids.size > 1) {
                    LinearProgressIndicator({ overall }, Modifier.fillMaxWidth().height(8.dp))
                    val transferred = (savedBytes + if (running) n else 0L).mb()
                    val volume = sizes.totalBytes?.let { "$transferred of ${it.mb()}" } ?: "$transferred transferred"
                    Reading("$done of ${ids.size} saved · $volume")
                    if (running && !stopping) {
                        Reading(
                            when (val seconds = overallSeconds) {
                                null -> "Estimating time remaining…"
                                0L -> "Finishing import…"
                                else -> "About ${importDuration(seconds)} left overall"
                            }
                        )
                    }
                    HorizontalDivider()
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    tile(index)?.bitmap?.let {
                        Image(
                            it,
                            null,
                            Modifier.size(54.dp).clip(MaterialTheme.shapes.medium),
                            contentScale = androidx.compose.ui.layout.ContentScale.Fit,
                        )
                    }
                    Column(Modifier.weight(1f)) {
                        Title(file.name.ifEmpty { "Preparing…" })
                        val speed = if (running && rate != null) " · ${rate.pretty()} MB/s" else ""
                        Reading(if (size > 0) "${n.mb()} of ${size.mb()}$speed" else "Preparing file…$speed")
                    }
                }
                if (ids.size == 1) {
                    LinearProgressIndicator({ part }, Modifier.fillMaxWidth().height(8.dp))
                    if (running && !stopping) {
                        val estimate = overallSeconds
                        Reading(when {
                            estimate == null -> "Estimating time remaining…"
                            estimate == 0L -> "Finishing import…"
                            else -> "About ${importDuration(estimate)} left"
                        })
                    }
                } else {
                    LinearProgressIndicator({ part }, Modifier.fillMaxWidth().height(3.dp))
                }
                Hint(message)
                if (album.offline) Hint("Camera disconnected. Reconnect to continue.")
                if (running) {
                    if (stopping) Hint(if (saving) "Finishing the verified file…" else "Stopping…")
                    @Composable
                    fun Actions(modifier: Modifier) {
                        TextButton({ minimized = true }, modifier, enabled = !stopping) { Text("Browse gallery") }
                        OutlinedButton(::stop, modifier, enabled = !stopping,
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error)
                        ) { Text("Stop import") }
                    }
                    BoxWithConstraints(Modifier.fillMaxWidth()) {
                        if (maxWidth >= 312.dp * androidx.compose.ui.platform.LocalDensity.current.fontScale) {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Actions(Modifier.weight(1f).heightIn(min = 48.dp))
                            }
                        } else Column { Actions(Modifier.fillMaxWidth().heightIn(min = 48.dp)) }
                    }
                } else {
                    Button(::dismiss, Modifier.fillMaxWidth()) { Text("Done") }
                }
            }
        }
    }
}
