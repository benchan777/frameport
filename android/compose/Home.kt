@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.*
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.*
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.*

class Connection(val ui: Ui) {
    var poll: Job? = null
    var manual by mutableStateOf(false)
    var join by mutableStateOf(true)
    var tried by mutableStateOf(false)
    var galleryError by mutableStateOf("")

    fun startManual(address: String, autoJoin: Boolean, existing: Boolean) =
        with(ui) {
            if (!idle || geo.b("pending") || (existing && sharing)) return@with
            ip = cameraAddress(true, address)
            join = autoJoin
            if (existing) {
                manual = true
                open()
            } else {
                panel = ""
                parent = ""
                start(quick = false)
            }
        }

    fun start(quick: Boolean, fast: Boolean = false) =
        with(ui) {
            if (!idle) return@with
            manual = !quick
            if (quick) join = true
            feedback()
            recentImport = ""
            connecting = true
            radio = JSONObject()
            galleryError = ""
            tried = false
            native.geo("gallery", 0, logs)
            poll = launchUi {
                if (sharing) delay(350)
                api("scan", "Enabled" to quick, "Option" to if (fast) "fast" else "")
                var paired = false
                var launched = fast
                var epoch = -1
                var probe = 0L
                while (connecting) {
                    delay(500)
                    val r = obj("radio")
                    radio = r
                    if (
                        opening ||
                            closing ||
                            panel != "" ||
                            r.b("SetupFailed") ||
                            r.o("RAW").b("Pending")
                    )
                        continue
                    val j = r.o("Join")
                    val token = r.i("Epoch")
                    when {
                        quick && r.b("CanPair") && !paired -> {
                            paired = true
                            api("pair")
                        }
                        quick && r.b("CanStart") && !launched && !r.o("RAW").b("Pending") -> {
                            launched = true
                            api("autowifi")
                        }
                        r.s("Network") == "" -> continue
                        token != epoch -> {
                            epoch = token
                            if (join && j.s("Stage") == "")
                                try {
                                    api("joinWiFi", "Token" to token)
                                } catch (e: CameraError) {
                                    fail(e)
                                }
                        }
                        !tried && auto && !j.b("Busy") -> {
                            val now = android.os.SystemClock.elapsedRealtime()
                            if (now > probe) {
                                probe = now + 2400
                                if (
                                    j.s("Stage") == "joined" ||
                                        api("manualReady", "Token" to token) == true
                                )
                                    open()
                            }
                        }
                    }
                }
            }
        }

    fun open() =
        with(ui) {
            if (opening || closing || gallery != null) return@with
            galleryError = ""
            tried = true
            opening = true
            launchUi {
                try {
                    gallery = obj("connect")
                    if (!connecting && manual) {
                        panel = ""
                        parent = ""
                    }
                    connecting = false
                    poll?.cancel()
                    feedback("success")
                } catch (e: CameraError) {
                    if (!connecting) throw e
                    galleryError = e.message.orEmpty()
                } finally {
                    opening = false
                    if (!connecting && gallery == null) {
                        manual = false
                        ip = DEFAULT_CAMERA_IP
                        join = true
                    }
                }
            }
        }

    fun stop(retry: Boolean = false) =
        with(ui) {
            if (closing || opening || transfer) return@with
            val quick = !manual
            val wasGallery = gallery != null
            closeStage = "Closing camera session…"
            closing = true
            feedback()
            launchUi {
                try {
                    poll?.cancelAndJoin()
                    if (gallery != null) api("disconnect")
                } finally {
                    try {
                        closeStage = if (wasGallery) "Gallery closed · Releasing camera connection…" else "Disconnecting from X-E5…"
                        api("stop")
                        if (wasGallery && !retry) toast("Disconnected successfully")
                    } finally {
                        connecting = false
                        gallery = null
                        closing = false
                        radio = JSONObject()
                        manual = false
                        if (!retry) {
                            native.geo("galleryEnd", 0, logs)
                            ip = DEFAULT_CAMERA_IP
                            join = true
                        }
                    }
                }
                if (retry) start(quick, quick && save)
            }
        }
}

@Composable
private fun ConnectionStep(
    index: Int,
    stage: Int,
    failed: Boolean,
    waiting: Boolean,
    auto: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    val current = index == stage
    val complete = segmentReached(index, stage)
    val colors = MaterialTheme.colorScheme
    val tone =
        when {
            current && failed -> colors.error
            current || complete -> colors.primary
            else -> colors.onSurfaceVariant
        }
    val line by
        androidx.compose.animation.animateColorAsState(
            if (complete) colors.primary else colors.outlineVariant,
            label = "Connection progress",
        )
    val label = stepTitle(index, stage, failed, waiting, auto)
    // Rows touch. Draw from just below this icon to just above the next one,
    // using the measured row height so multi-line instructions cannot break the line.
    Row(
        Modifier.fillMaxWidth()
            .drawBehind {
                if (index < 2) {
                    val inset = 14.dp.toPx()
                    val x =
                        if (layoutDirection == androidx.compose.ui.unit.LayoutDirection.Ltr) inset
                        else size.width - inset
                    drawLine(
                        line,
                        Offset(x, 30.dp.toPx()),
                        Offset(x, size.height - 2.dp.toPx()),
                        strokeWidth = if (complete) 3.dp.toPx() else 2.dp.toPx(),
                        cap = StrokeCap.Round,
                    )
                }
            }
            .heightIn(min = if (index == 2) 36.dp else if (stage < 0) 48.dp else 52.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.size(28.dp), contentAlignment = Alignment.Center) {
            when {
                complete -> Icon(Icons.Default.CheckCircle, "Completed", tint = tone)
                current && failed -> Icon(Icons.Default.Warning, "Needs attention", tint = tone)
                current && !waiting ->
                    CircularProgressIndicator(Modifier.size(22.dp), strokeWidth = 2.dp)
                index == 2 -> Icon(Icons.AutoMirrored.Filled.List, null, tint = tone)
                else ->
                    Icon(
                        painterResource(if (index == 0) R.drawable.bluetooth else R.drawable.wifi),
                        null,
                        tint = tone,
                    )
            }
        }
        Column(
            Modifier.weight(1f).padding(bottom = if (index < 2) 10.dp else 0.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Box(Modifier.heightIn(min = 28.dp), contentAlignment = Alignment.CenterStart) {
                Text(
                    label,
                    fontWeight = if (current) FontWeight.Bold else FontWeight.Medium,
                    color =
                        when {
                            current -> tone
                            stage >= 0 && index > stage -> colors.onSurfaceVariant
                            else -> LocalContentColor.current
                        },
                )
            }
            content()
        }
    }
}

@Composable
fun Ui.Home() {
    val c = connection
    val r = radio
    val j = r.o("Join")
    val network = r.s("Network")
    val busy = opening || closing || j.b("Busy")
    var other by remember { mutableIntStateOf(0) }
    LaunchedEffect(connecting, save) {
        if (!connecting && !save) other = withContext(Dispatchers.IO) { native.otherConnections() }
    }
    BackHandler(connecting) { c.stop() }
    var diagnostics by remember(connecting) { mutableStateOf(false) }
    if (diagnostics) AlertDialog(
        onDismissRequest = { diagnostics = false },
        title = { Text("Connection diagnostics") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                listOf(r.s("Message"), j.s("Message"), r.o("RAW").s("Status"))
                    .filter { it.isNotBlank() }.distinct().ifEmpty { listOf("Waiting for camera status…") }
                    .forEach { Hint(it) }
            }
        },
        confirmButton = { TextButton({ diagnostics = false }) { Text("Done") } },
        dismissButton = {
            if (logs) TextButton({ diagnostics = false; go("Diagnostics") }) { Text("View logs") }
        },
    )
    Header("Frameport") {
        Signals()
        if (connecting) Box {
            var menu by remember { mutableStateOf(false) }
            IconButton({ menu = true }) { Icon(Icons.Default.MoreVert, "Connection options") }
            DropdownMenu(menu, { menu = false }) {
                DropdownMenuItem({ Text("Connection diagnostics") }, { menu = false; diagnostics = true })
                DropdownMenuItem({ Text("Settings") }, { menu = false; go("Settings") })
            }
        } else IconButton({ go("Settings") }) { Icon(Icons.Default.Settings, "Settings") }
    }
    Page {
        Group {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Image(
                    painterResource(R.drawable.camera),
                    null,
                    Modifier.fillMaxWidth(.43f).aspectRatio(1.59f),
                )
                Spacer(Modifier.width(14.dp))
                Column(Modifier.weight(1f)) {
                    Hint("FUJIFILM   /   X-E5")
                    Text(
                        "Import your photos",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                    )
                }
            }
            HorizontalDivider()
            if (!connecting)
                Hint("Connect over Bluetooth and Wi-Fi to browse and import originals.")
            val stage =
                when {
                    !connecting -> -1
                    opening || j.s("Stage") == "joined" || c.tried && c.galleryError.isNotBlank() ->
                        2
                    network != "" || r.b("CanStart") || r.s("Link") == "Bluetooth connected" -> 1
                    else -> 0
                }
            val failed = connectionFailed(stage, r.b("SetupFailed"), j.s("Stage"), busy, c.tried)
            val waiting =
                when (stage) {
                    0 -> c.manual && r.b("CanPair")
                    1 -> !busy && (network.isNotEmpty() || c.manual && r.b("CanStart"))
                    2 -> !opening && (!auto || c.tried)
                    else -> false
                }
            LaunchedEffect(failed) { if (failed) feedback("failure") }
            val detail = when {
                closing -> closeStage
                !failed && !waiting && stage == 1 && network.isBlank() -> "Starting camera Wi-Fi…"
                !failed && !waiting && stage == 1 && j.s("Stage") == "address" -> "Finishing Wi-Fi setup…"
                !failed && !waiting && stage == 1 && network.isNotBlank() -> "Select $network if prompted."
                else -> connectionDetail(
                    stage,
                    closing,
                    opening,
                    failed,
                    auto,
                    network,
                    bluetoothMessage(r.s("Message")),
                    j.s("Message"),
                    c.galleryError,
                )
            }
            @Composable
            fun galleryAction() {
                Button(
                    { c.open() },
                    Modifier.fillMaxWidth(),
                    enabled = !busy && (!sharing || connecting) && !measuring,
                ) {
                    Text(if (failed && stage == 2) "Retry gallery" else "Open gallery")
                }
            }
            if (connecting) Column {
                for (i in 0..2) {
                    ConnectionStep(i, stage, failed, waiting, auto) {
                        if (i == 0 && stage > 0) {
                            Hint(wakeDescription(ble.detail))
                        }
                        if (i == 1 && network.isNotEmpty() && (failed || waiting)) SelectionContainer { Hint("Camera network · $network") }
                        if (i == stage) {
                            if (!waiting && !failed && !closing) {
                                var elapsed by remember(stage) { mutableIntStateOf(0) }
                                LaunchedEffect(stage) {
                                    val begin = android.os.SystemClock.elapsedRealtime()
                                    delay(10000)
                                    while (isActive) {
                                        elapsed = ((android.os.SystemClock.elapsedRealtime()-begin)/1000).toInt()
                                        delay(1000)
                                    }
                                }
                                if (elapsed >= 10) Hint("${elapsed}s elapsed")
                            }
                            if (detail != stepTitle(i, stage, failed, waiting, auto) + "…")
                                Hint(detail)
                            if (i == 0 && r.b("CanPair") && !failed && !detail.contains("code", true))
                                Hint("Confirm a pairing code only if it matches on both devices.")
                            if (i == 0 && failed)
                                Button({ c.stop(retry = true) }, enabled = !busy) {
                                    Text("Retry Bluetooth")
                                }
                            if (failed && i == 1 && network.isNotBlank())
                                Hint("Retry or select the camera network in Android settings.")
                            if (failed && i == 1 && network.isBlank())
                                Hint("Keep the camera awake and try starting Wi-Fi again.")
                            if (failed)
                                Fold("Connection details") {
                                    listOf(r.s("Message"), j.s("Message"), r.o("RAW").s("Status"))
                                        .filter { it.isNotBlank() && it != detail }
                                        .distinct()
                                        .forEach { Hint(it) }
                                    Hint(
                                        when (i) {
                                            0 ->
                                                "Keep the X-E5 nearby and disconnect other camera apps."
                                            1 ->
                                                "Stay connected even if Android reports no internet."
                                            else -> "Check the camera for a confirmation prompt."
                                        }
                                    )
                                }
                            if (i == 2 && !busy && (waiting || failed || c.manual))
                                galleryAction()
                            if (i == 0 && r.b("CanPair") && c.manual)
                                Button({ launchUi { api("pair") } }) { Text("Pair") }
                            if (
                                i == 1 &&
                                    network.isEmpty() &&
                                    r.b("CanStart") &&
                                    !busy &&
                                    !r.o("RAW").b("Pending")
                            ) {
                                FlowRow {
                                    Button({ launchUi { api("startwifi") } }) {
                                        Text(if (failed) "Retry Wi-Fi" else "Start Wi-Fi")
                                    }
                                    TextButton({ launchUi { api("alternate") } }) {
                                        Text("Alternate request")
                                    }
                                }
                            }
                        }
                        if (i == 1 && stage == 1 && !failed && !closing && network.isNotBlank())
                            Hint("No internet is normal. Stay connected.")
                        if (i == 1 && stage == 1 && network != "") {
                            if (r.s("Key") != "")
                                Fold("Show Wi-Fi password") { SelectionContainer { Text(r.s("Key")) } }
                            if (!busy && !r.o("RAW").b("Pending") && j.s("Stage") != "joined") {
                                Button(
                                    {
                                        c.tried = false
                                        launchUi { api("joinWiFi", "Token" to r.i("Epoch")) }
                                    },
                                    Modifier.fillMaxWidth(),
                                ) {
                                    Text("Retry Wi-Fi")
                                }
                                TextButton(
                                    {
                                        launchUi {
                                            api("manualWiFi")
                                            native.openWifiSettings()
                                        }
                                    },
                                    Modifier.fillMaxWidth(),
                                ) {
                                    Text("Open Wi-Fi settings")
                                }
                            }
                        }
                    }
                }
            }
            if (!connecting) {
                Button(
                    { c.start(quick = true, fast = save) },
                    Modifier.fillMaxWidth().heightIn(min = 54.dp),
                    enabled = idle && !geo.b("pending"),
                ) {
                    Text("Connect to X-E5")
                }
                if (!save && other > 0)
                    OutlinedButton(
                        { c.start(true, true) },
                        Modifier.fillMaxWidth(),
                        enabled = idle,
                    ) {
                        Text("Fast connect")
                    }
            } else {
                if (failed && logs) TextButton({ go("Diagnostics") }) { Text("View logs") }
                OutlinedButton(
                    { c.stop() },
                    Modifier.fillMaxWidth(),
                    enabled = !opening && !closing,
                ) {
                    Text("Cancel")
                }
            }
            if (connecting && stage != 2 && !busy && (c.manual || (waiting || failed) && network != "")) galleryAction()
        }
        if (!connecting) {
            if (recentImport.isNotBlank()) LaunchedEffect(recentImport) {
                delay(9000)
                recentImport = ""
            }
            val scale = androidx.compose.ui.platform.LocalDensity.current.fontScale
            val stacked = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp < 46 + 308 * scale
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
                maxItemsInEachRow = if (stacked) 1 else 2,
            ) {
                for ((label, icon) in listOf("Camera stats" to R.drawable.camera_stats, "Backup & Restore" to R.drawable.backup_restore)) {
                    FilledTonalButton(
                        { go(label) },
                        Modifier.weight(1f).heightIn(min = 48.dp),
                        enabled = idle && !sharing,
                        shape = RoundedCornerShape(16.dp),
                        contentPadding = PaddingValues(6.dp),
                    ) {
                        Icon(painterResource(icon), null, Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(label)
                    }
                }
            }
        }
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            if (!connecting) {
                LocationCard()
                if (sharing)
                    Hint("Sharing pauses in the gallery. Turn it off to use camera tools.")
                if (measuring) Hint("Stop the Bluetooth interval test in Diagnostics to connect.")
            }
            Fold("Connection tips") {
                Hint("For first pairing, turn on your X-E5. Hold its Bluetooth button and choose Pairing if needed. Confirm only matching codes.")
                Hint("Frameport enables RAW (.RAF) transfer over Bluetooth before Wi-Fi starts.")
                Hint(
                    if (save)
                        "Android saves your X-E5. If prompted, select its network and stay connected without internet."
                    else
                        "For faster transfers, leave Wi-Fi on and disconnect your current network before connecting."
                )
                TextButton({ native.openWifiSettings() }) { Text("Wi-Fi settings") }
            }
            Folder(showRecent = !connecting)
        }
    }
}
