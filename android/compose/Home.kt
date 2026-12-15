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

    fun start(quick: Boolean, fast: Boolean = false) =
        with(ui) {
            if (!idle) return@with
            manual = !quick
            if (quick) join = true
            feedback()
            connecting = true
            radio = JSONObject()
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
            tried = true
            opening = true
            launchUi {
                try {
                    gallery = obj("connect")
                    connecting = false
                    poll?.cancel()
                    feedback("success")
                } finally {
                    opening = false
                }
            }
        }

    fun stop() =
        with(ui) {
            if (closing || opening || transfer) return@with
            closing = true
            feedback()
            launchUi {
                try {
                    poll?.cancelAndJoin()
                    if (gallery != null) api("disconnect")
                } finally {
                    try {
                        api("stop")
                    } finally {
                        connecting = false
                        gallery = null
                        closing = false
                        radio = JSONObject()
                        manual = false
                    }
                }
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
    BackHandler(connecting || c.manual) { if (connecting) c.stop() else c.manual = false }
    Header("Frameport") {
        Signals()
        IconButton({ go("Settings") }) { Icon(Icons.Default.Settings, "Settings") }
    }
    Page {
        if (!connecting) {
            LocationCard()
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                for (label in listOf("Camera stats", "Backup & Restore")) {
                    FilledTonalButton(
                        { go(label) },
                        Modifier.weight(1f).heightIn(min = 60.dp),
                        enabled = idle && !sharing,
                        shape = RoundedCornerShape(20.dp),
                        contentPadding = PaddingValues(6.dp),
                    ) {
                        Text(label)
                    }
                }
            }
            if (sharing)
                Hint("Connecting stops location sharing. Turn sharing off to use camera tools.")
            if (measuring) Hint("Stop the Bluetooth interval test in Diagnostics to connect.")
        }
        Group {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Hint("FUJIFILM   /   X-E5")
                    Text(
                        "Import your photos",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                    )
                }
                Image(
                    painterResource(R.drawable.camera),
                    null,
                    Modifier.fillMaxWidth(.43f).aspectRatio(1.59f),
                )
            }
            HorizontalDivider()
            Title(if (connecting) "Connecting to your X-E5" else "Connect your X-E5")
            Hint(
                if (connecting) "Confirm a pairing code only if it matches on both devices."
                else
                    "Turn on your X-E5 for first pairing. Hold the camera’s Bluetooth button and choose Pairing if needed."
            )
            val stage =
                when {
                    !connecting -> -1
                    opening || j.s("Stage") == "joined" -> 2
                    network != "" || r.b("CanStart") || r.s("Link") == "Bluetooth connected" -> 1
                    else -> 0
                }
            val failed = r.b("SetupFailed") || stage == 2 && c.tried && !opening
            val waiting = stage == 2 && !opening || stage == 1 && network != "" && !busy
            LaunchedEffect(failed) { if (failed) feedback("failure") }
            for (i in 0..2) {
                val label = stepTitle(i, stage, failed, waiting, auto)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    when {
                        stage > i ->
                            Icon(
                                Icons.Default.Check,
                                null,
                                tint = MaterialTheme.colorScheme.primary,
                            )
                        stage == i && !failed && !waiting -> LoadingIndicator(Modifier.size(26.dp))
                        i == 2 -> Icon(Icons.AutoMirrored.Filled.List, null)
                        else ->
                            Icon(
                                painterResource(
                                    if (i == 0) R.drawable.bluetooth else R.drawable.wifi
                                ),
                                null,
                            )
                    }
                    Text(
                        label,
                        color =
                            if (i == stage) MaterialTheme.colorScheme.primary
                            else LocalContentColor.current,
                    )
                }
            }
            if (!connecting) {
                Button(
                    { c.start(!c.manual, !c.manual && save) },
                    Modifier.fillMaxWidth().heightIn(min = 54.dp),
                    enabled = idle && !geo.b("pending"),
                ) {
                    Text(if (c.manual) "Scan for X-E5" else "Connect to X-E5")
                }
                if (!save && other > 0 && !c.manual)
                    OutlinedButton(
                        { c.start(true, true) },
                        Modifier.fillMaxWidth(),
                        enabled = idle,
                    ) {
                        Text("Fast connect")
                    }
                TextButton({ c.manual = !c.manual }, Modifier.fillMaxWidth()) {
                    Text(if (c.manual) "Use automatic setup" else "Use manual steps")
                }
            } else {
                Text(
                    when {
                        closing -> "Disconnecting…"
                        opening -> "Opening gallery…"
                        else ->
                            j.s("Message").ifEmpty {
                                r.s("Message").ifEmpty { "Looking for X-E5…" }
                            }
                    }
                )
                Hint(r.o("RAW").s("Status"))
                if (r.b("CanPair") && c.manual)
                    Button({ launchUi { api("pair") } }) { Text("Pair") }
                if (r.b("CanStart") && !busy && !r.o("RAW").b("Pending")) {
                    Row {
                        TextButton({ launchUi { api("startwifi") } }) { Text("Start Wi-Fi") }
                        TextButton({ launchUi { api("alternate") } }) { Text("Alternate request") }
                    }
                }
                if (network != "") {
                    Title(network)
                    if (r.s("Key") != "")
                        Fold("Wi-Fi password") { SelectionContainer { Text(r.s("Key")) } }
                    if (!busy && !r.o("RAW").b("Pending") && j.s("Stage") != "joined") {
                        OutlinedButton({
                            c.tried = false
                            launchUi { api("joinWiFi", "Token" to r.i("Epoch")) }
                        }) {
                            Text("Retry automatic join")
                        }
                        TextButton({
                            launchUi {
                                api("manualWiFi")
                                native.openWifiSettings()
                            }
                        }) {
                            Text("Choose Wi-Fi in Android")
                        }
                    }
                }
                if (logs) TextButton({ go("Diagnostics") }) { Text("Connection diagnostics") }
                OutlinedButton(
                    { c.stop() },
                    Modifier.fillMaxWidth(),
                    enabled = !opening && !closing,
                ) {
                    Text("Stop")
                }
            }
            if (c.manual) {
                if (!connecting) Line("Join automatically") { Switch(c.join, { c.join = it }) }
                OutlinedTextField(
                    ip,
                    { ip = it },
                    label = { Text("Camera IP address") },
                    singleLine = true,
                )
            }
            if (c.manual || network != "")
                Button(
                    { c.open() },
                    Modifier.fillMaxWidth(),
                    enabled = !busy && !sharing && !measuring,
                ) {
                    Text("Open gallery")
                }
            HorizontalDivider()
            Fold("Wi-Fi connection tips") {
                Hint(
                    if (save)
                        "Android saves your X-E5. If prompted, select its network and stay connected without internet."
                    else
                        "For faster transfers, leave Wi-Fi on and disconnect your current network before connecting."
                )
                TextButton({ native.openWifiSettings() }) { Text("Wi-Fi settings") }
            }
        }
        Hint("RAW photos · Frameport enables RAF transfer over Bluetooth before Wi-Fi starts.")
        Folder()
    }
}
