@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import android.os.Build
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.*
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.graphics.*
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.*

@Composable
fun Ui.Folder(showRecent: Boolean = false) {
    var choose by remember { mutableStateOf(false) }
    fun destination(action: String) {
        choose = false
        launchUi {
            api(action)
            folder = api("destination").toString()
            album?.invalidateCopies()
            feedback("success")
        }
    }
    if (choose)
        AlertDialog(
            { choose = false },
            title = { Text("Import folder") },
            text = {
                Column {
                    Hint("Current folder · $folder")
                    TextButton({ destination("downloads") }) { Text("Downloads/Frameport") }
                    TextButton({ destination("choose") }) { Text("Choose a folder…") }
                }
            },
            confirmButton = { TextButton({ choose = false }) { Text("Cancel") } },
        )
    CompactGroup {
        @Composable
        fun Actions() {
            TextButton({ choose = true }, enabled = !transfer) { Text("Change") }
            IconButton({ launchUi { api("show") } }) {
                Icon(Icons.AutoMirrored.Filled.ExitToApp, "Open folder")
            }
        }
        BoxWithConstraints {
            if (
                maxWidth < 300.dp ||
                    androidx.compose.ui.platform.LocalDensity.current.fontScale > 1.25f
            ) {
                Column {
                    Title("Import folder")
                    Hint(folder)
                    Row { Actions() }
                }
            } else Line("Import folder", folder) { Actions() }
        }
        if (showRecent && recentImport.isNotBlank() && folder == recentFolder) {
            HorizontalDivider()
            Row(Modifier.padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Default.Check, null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.primary)
                Spacer(Modifier.width(8.dp))
                Hint(recentImport)
            }
        }
    }
}

@Composable
fun Ui.LocationCard() {
    val fixed = geo.i("fixed")
    val active = geo.b("active")
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(active) {
        while (active) {
            now = System.currentTimeMillis()
            delay(1000)
        }
    }
    Surface(shape = RoundedCornerShape(20.dp), color = MaterialTheme.colorScheme.surfaceContainer) {
        Column(Modifier.padding(horizontal = 14.dp, vertical = 6.dp)) {
            val summary =
                when {
                    geo.b("pending") -> "Waiting for permission…"
                    else ->
                        geo.s("message").ifBlank { "Off" } +
                            " · " +
                            if (fixed == 0) "Adaptive" else "Every $fixed s"
                }
            Row(Modifier.fillMaxWidth().heightIn(min = 48.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f).padding(end = 8.dp)) {
                    Title("Location sharing")
                    Text(summary, minLines = if (active) 2 else 1,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Switch(
                    active,
                    {
                        feedback(if (it) "on" else "off")
                        native.geo(if (it) "start" else "stop", fixed, logs)
                    },
                    enabled = idle && !geo.b("pending"),
                )
                if (panel != "Location sharing")
                    IconButton({ go("Location sharing") }) {
                        Icon(androidx.compose.ui.res.painterResource(R.drawable.tune), "Location sharing settings")
                    }
            }
            if (active) {
                val last = geo.optLong("last")
                Hint(
                    if (last == 0L) "No location sent yet"
                    else
                        "Sent ${((now-last)/1000).coerceAtLeast(0)} s ago · ±${geo.i("accuracy")} m · Every ${geo.i("interval")} s"
                )
            }
        }
    }
}

@Composable
fun Ui.LogBlock(label: String, text: String) {
    if (text.isBlank()) return
    var viewing by remember(label) { mutableStateOf<String?>(null) }
    Line(label) {
        TextButton({ viewing = text }) { Text("View") }
        TextButton({ copy(text) }) { Text("Copy") }
    }
    val report = viewing ?: return
    androidx.compose.ui.window.Dialog(
        onDismissRequest = { viewing = null },
        properties = androidx.compose.ui.window.DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(Modifier.fillMaxSize()) {
            Column(Modifier.safeDrawingPadding()) {
                Header(label, back = { viewing = null }) {
                    TextButton({ copy(report) }) { Text("Copy all") }
                }
                HorizontalDivider()
                val accent = MaterialTheme.colorScheme.primary
                val formatted = remember(report, accent) {
                    val timestamp = Regex("""(?m)^[ \t]*[+]?\d+(?:\.\d+)?[ ]*m?s\b""")
                    androidx.compose.ui.text.buildAnnotatedString {
                        append(report)
                        timestamp.findAll(report).forEach {
                            addStyle(androidx.compose.ui.text.SpanStyle(color = accent),
                                it.range.first, it.range.last + 1)
                        }
                    }
                }
                Column(Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(16.dp)) {
                    SelectionContainer {
                        Text(formatted, style = MaterialTheme.typography.bodyMedium,
                            fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace)
                    }
                }
            }
        }
    }
}

@Composable
fun Ui.Preferences() {
    val settingsScroll = rememberScrollState()
    var usage by remember { mutableLongStateOf(-1L) }
    var clearHistory by remember { mutableStateOf(false) }
    var clear by remember { mutableStateOf(false) }
    var interval by remember { mutableStateOf(JSONObject()) }
    var wake by remember { mutableStateOf("") }
    var details by remember { mutableStateOf("") }
    var last by remember { mutableStateOf("") }
    LaunchedEffect(panel, logs) {
        if (panel == "Settings") usage = (api("thumbUsage") as Number).toLong()
        if (panel == "Diagnostics") {
            if (logs) {
                task = obj("backupStatus")
                if (gallery != null) {
                    details = api("diagnostics").toString()
                    last = api("transferLog").toString()
                }
            }
            while (true) {
                interval = obj("intervalReport")
                measuring = interval.b("Running")
                if (logs) wake = api("wakeReport").toString()
                delay(1000)
            }
        }
    }
    fun option(name: String, on: Boolean, commit: () -> Unit) {
        launchUi {
            api("option", "Option" to name, "Enabled" to on)
            commit()
            feedback(if (on) "on" else "off")
        }
    }
    key(panel) {
        Page(if (panel == "Settings") settingsScroll else rememberScrollState()) {
            when (panel) {
                "Settings" -> {
                    Title("General")
                    Hint("Appearance")
                    Group {
                        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                            listOf("auto" to "System", "light" to "Light", "dark" to "Dark").forEachIndexed { index, (id, label) ->
                                SegmentedButton(
                                    selected = theme == id,
                                    shape = SegmentedButtonDefaults.itemShape(index, 3),
                                    onClick = {
                                        launchUi {
                                            api("appearance", "Theme" to id)
                                            theme = id
                                            feedback("tick")
                                        }
                                    },
                                    label = { Text(label) },
                                )
                            }
                        }
                        if (Build.VERSION.SDK_INT >= 31)
                            Line("Wallpaper colors") {
                                Switch(
                                    wallpaper,
                                    {
                                        wallpaper = it
                                        native.wallpaperAccent(it)
                                    },
                                )
                            }
                        Line("Haptic feedback", "Follows Android touch feedback settings") {
                            Switch(
                                haptics,
                                {
                                    haptics = it
                                    native.setHaptics(it)
                                    feedback("on")
                                },
                            )
                        }
                    }
                    Title("Connection")
                    Group {
                        if (native.canSaveWifi())
                            Line(
                                "Prioritize transfer speed",
                                "Use only camera Wi-Fi for faster transfers.",
                            ) {
                                Switch(
                                    save,
                                    {
                                        save = it
                                        native.chooseOriginalWifi(!it)
                                    },
                                    enabled = idle,
                                )
                            }
                        Line("Open gallery automatically", "Load previews once connected.") {
                            Switch(auto, { option("autoGallery", it) { auto = it } })
                        }
                        Line("Release Wi-Fi on disconnect", "Android manages saved networks.") {
                            Switch(restore, { option("restore", it) { restore = it } })
                        }
                    }
                    Title("Storage")
                    Folder()
                    CompactGroup {
                        Line("Organize by shooting date", "Year / YYYY-MM-DD. Undated photos stay in the selected folder.") {
                            Switch(dateFolders, { option("dateFolders",it) { dateFolders = it } },enabled = !transfer)
                        }
                        Line("Import history", "Checkmarks indicate copies in this folder.") {
                            TextButton({ clearHistory = true }, enabled = !transfer) { Text("Clear") }
                        }
                        Line("Thumbnail cache", if (usage < 0) "Measuring…" else "${(usage / 1048576.0).pretty()} of 128 MiB") {
                            TextButton({ clear = true }, enabled = !transfer) { Text("Clear") }
                        }
                        if (usage >= 0) LinearProgressIndicator(
                            progress = { (usage / (128f * 1048576)).coerceIn(0f, 1f) },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    LocationCard()
                    Title("Advanced")
                    CompactGroup { PreferenceLink("Diagnostics") }
                    Title("About")
                    CompactGroup {
                        Line("Frameport", BuildConfig.VERSION_NAME)
                        PreferenceLink("Open-source licenses")
                    }
                }
                "Open-source licenses" -> {
                    var notices by remember { mutableStateOf("") }
                    LaunchedEffect(Unit) {
                        notices =
                            withContext(Dispatchers.IO) {
                                host.assets.open("Notices.txt").bufferedReader().use {
                                    it.readText()
                                }
                            }
                    }
                    SelectionContainer {
                        Text(notices, style = MaterialTheme.typography.bodySmall)
                    }
                }
                "Location sharing" -> {
                    LocationCard()
                    Hint(
                        "Frameport listens for your paired X-E5 even after you swipe the app away. GPS pauses between connections. Turn off sharing here or from the notification to stop the service."
                    )
                    Group {
                        Title("Update frequency")
                        if (sharing) Hint("Stop sharing to change the interval.")
                        val fixed = geo.i("fixed")
                        var previous by remember { mutableIntStateOf(30) }
                        LaunchedEffect(fixed) { if (fixed > 0) previous = fixed }
                        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                            listOf("Adaptive", "Fixed interval").forEachIndexed { i, label ->
                                SegmentedButton(
                                    selected = (fixed == 0) == (i == 0),
                                    enabled = !sharing,
                                    shape = SegmentedButtonDefaults.itemShape(i, 2),
                                    onClick = {
                                        val next = if (i == 0) 0 else previous
                                        if (fixed != next) {
                                            feedback("tick")
                                            native.geo("save", next, logs)
                                        }
                                    },
                                    modifier = Modifier.heightIn(min = 48.dp),
                                ) {
                                    Text(label)
                                }
                            }
                        }
                        if (fixed == 0)
                            Hint(
                                "Every 2 min when still, 30 s walking, 15 s running or cycling and 5 s driving."
                            )
                        else
                            Column(Modifier.selectableGroup()) {
                                for (n in listOf(5, 10, 15, 30, 60, 120, 300)) {
                                    Row(
                                        Modifier.fillMaxWidth()
                                            .selectable(
                                                n == fixed,
                                                enabled = !sharing,
                                                role = Role.RadioButton,
                                                onClick = {
                                                    previous = n
                                                    native.geo("save", n, logs)
                                                    feedback("tick")
                                                },
                                            )
                                            .heightIn(min = 48.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        RadioButton(n == fixed, null, enabled = !sharing)
                                        Spacer(Modifier.width(12.dp))
                                        Text(
                                            if (n < 60) "Every $n seconds" else "Every ${n/60} min"
                                        )
                                    }
                                }
                            }
                    }
                    Group {
                        Fold("Camera setup") {
                            Hint(
                                "Pair once in Frameport, disconnect the gallery and close XApp. Enable Smartphone Location Sync on your X-E5. Allow precise location, then turn sharing on."
                            )
                        }
                    }
                    if (logs && geo.s("report").isNotBlank()) {
                        val log = geo.s("report")
                        Fold("Location diagnostics") {
                            Line("Session events") {
                                TextButton({ copy(log) }) { Text("Copy") }
                            }
                            for (event in log.lines().filter { it.isNotBlank() }) {
                                val ms = event.substringBefore(" ms  ").toLongOrNull()
                                Row(Modifier.fillMaxWidth().padding(vertical = 5.dp)) {
                                    if (ms != null) Text(
                                        "%.2f s".format(ms / 1000.0),
                                        Modifier.widthIn(min = 76.dp).padding(end = 8.dp),
                                        style = MaterialTheme.typography.labelMedium,
                                        color = MaterialTheme.colorScheme.primary,
                                    )
                                    Text(event.substringAfter(" ms  "), Modifier.weight(1f),
                                        style = MaterialTheme.typography.bodySmall)
                                }
                            }
                        }
                    }
                }
                "Diagnostics" -> {
                    Group {
                        Line(
                            "Diagnostic logging",
                            "Enable before connecting. Logs stay in memory.",
                        ) {
                            Switch(
                                logs,
                                {
                                    option("diagnosticLogging", it) {
                                        logs = it
                                        if (!it) {
                                            statsLog = ""
                                            backupLog = ""
                                        }
                                    }
                                },
                            )
                        }
                        if (logs) {
                            LogBlock("Bluetooth", wake)
                            LogBlock("Wi-Fi", radio.o("Join").s("Log"))
                            LogBlock("Gallery", details)
                            LogBlock("Last transfer", last)
                            LogBlock("Camera stats", statsLog)
                            LogBlock("Backup & Restore", backupLog)
                            LogBlock("Location", geo.s("report"))
                        }
                    }
                    Group {
                        Fold("Manual connection") {
                            var address by remember { mutableStateOf(DEFAULT_CAMERA_IP) }
                            var join by remember { mutableStateOf(true) }
                            val available = idle && !geo.b("pending")
                            Hint("For troubleshooting only. These options apply to one connection.")
                            if (!available)
                                Hint("Finish the current camera task before starting manual setup.")
                            Line("Join Wi-Fi automatically") {
                                Switch(join, { join = it }, enabled = available)
                            }
                            OutlinedTextField(
                                address,
                                { address = it },
                                label = { Text("Camera IP address") },
                                singleLine = true,
                                enabled = available,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            if (sharing)
                                Hint(
                                    "Scanning pauses location sharing until disconnect. Turn sharing off to open an existing Wi-Fi gallery."
                                )
                            Button(
                                { connection.startManual(address, join, false) },
                                Modifier.fillMaxWidth(),
                                enabled = available,
                            ) {
                                Text("Scan for X-E5")
                            }
                            OutlinedButton(
                                { connection.startManual(address, join, true) },
                                Modifier.fillMaxWidth(),
                                enabled = available && !sharing,
                            ) {
                                Text(
                                    if (opening) "Opening gallery…"
                                    else "Open existing Wi-Fi gallery"
                                )
                            }
                        }
                    }
                    Group {
                        Title("Bluetooth interval test")
                        Hint(
                            "Leave your paired X-E5 switched off for 60 seconds. Disconnect the gallery and stop location sharing first."
                        )
                        Hint(interval.s("Result"))
                        Button(
                            {
                                launchUi {
                                    interval = obj(if (measuring) "wakeCancel" else "wakeMeasure")
                                    measuring = interval.b("Running")
                                }
                            },
                            enabled = measuring || idle && !sharing,
                        ) {
                            Text(if (measuring) "Stop" else "Measure intervals")
                        }
                        LogBlock("Interval report", interval.s("Details"))
                    }
                }
            }
        }
    }
    if (clearHistory) AlertDialog(
        onDismissRequest = { clearHistory = false },
        title = { Text("Clear import history?") },
        text = { Text("Remove saved import records for all destinations on this device. No photos will be deleted.") },
        confirmButton = { TextButton({
            clearHistory = false
            launchUi {
                api("clearHistory")
                album?.invalidateCopies()
                toast("Import history cleared")
            }
        }, enabled = !transfer) { Text("Clear history") } },
        dismissButton = { TextButton({ clearHistory = false }) { Text("Cancel") } }
    )
    if (clear)
        AlertDialog(
            { clear = false },
            title = { Text("Clear cached thumbnails?") },
            text = { Text("Your imported photos will be kept.") },
            confirmButton = {
                TextButton({
                    clear = false
                    launchUi {
                        api("clearThumbs")
                        usage = (api("thumbUsage") as Number).toLong()
                    }
                }) {
                    Text("Clear")
                }
            },
            dismissButton = { TextButton({ clear = false }) { Text("Cancel") } },
        )
}

@Composable
private fun Ui.PreferenceLink(destination: String) {
    Row(Modifier.fillMaxWidth().clickable { go(destination) }.heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically) {
        Text(destination, Modifier.weight(1f))
        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, null)
    }
}
