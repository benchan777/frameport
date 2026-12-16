@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.graphics.*
import androidx.compose.ui.semantics.*
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.*

@Composable
fun Ui.Tools() {
    val stats = panel == "Camera stats"
    var library by remember { mutableStateOf(JSONObject()) }
    var dialog by remember { mutableStateOf("") }
    var item by remember { mutableStateOf(JSONObject()) }
    var name by remember { mutableStateOf("") }
    var pending by remember { mutableStateOf(false) }
    val busy = task.b("Busy")
    val failedStats = stats && task.b("Stats") && task.b("Failed") && !busy
    var showLog by remember { mutableStateOf(false) }
    if (showLog && failedStats && logs) {
        val log = task.s("Log")
        AlertDialog(
            onDismissRequest = { showLog = false },
            title = { Text("Camera stats diagnostics") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    SelectionContainer { Text(log, style = MaterialTheme.typography.bodySmall) }
                }
            },
            confirmButton = { TextButton({ showLog = false }) { Text("Close") } },
            dismissButton = { TextButton({ copy(log) }) { Text("Copy") } },
        )
    }
    fun request(action: String, id: String = "", title: String = "", ticket: String = "") {
        if (pending) return
        pending = true
        launchUi {
            try {
                val result = api(action, "ID" to id, "Name" to title, "Ticket" to ticket)
                if (result is String && result.isNotBlank()) toast(result)
                task = obj("backupStatus")
                if (!stats && !task.b("Busy")) library = obj("backupList")
            } finally {
                pending = false
            }
        }
    }
    LaunchedEffect(busy) {
        try {
            if (busy) {

                while (task.b("Busy")) {
                    delay(300)
                    task = obj("backupStatus")
                }
                if (task.b("Stats")) statsLog = task.s("Log") else backupLog = task.s("Log")
                if (task.has("Report")) report = task.o("Report")
                if (!task.b("Stopped")) feedback(if (task.b("Failed")) "failure" else "success")
            }
            if (!stats) library = obj("backupList")
        } catch (e: Exception) {
            fail(e)
        }
    }
    Page {
        if (!busy) {
            Hint(
                "Turn on your X-E5, exit camera menus and disconnect XApp. This uses Bluetooth only."
            )
            Button(
                {
                    if (stats) request("cameraStats")
                    else {
                        name =
                            "X-E5 · " +
                                java.time.LocalDateTime.now()
                                    .format(
                                        java.time.format.DateTimeFormatter.ofPattern("MMM d, HH:mm")
                                    )
                        dialog = "Create backup"
                    }
                },
                Modifier.fillMaxWidth(),
                enabled = !pending,
            ) {
                Text(if (failedStats) "Try again" else if (stats) "Read from camera" else "Create backup")
            }
        }
        if (stats == task.b("Stats") && (busy || task.s("Message").isNotEmpty())) {
            if (
                stats &&
                    !busy &&
                    !task.b("Failed") &&
                    !task.b("Confirm") &&
                    task.s("Stage").isBlank()
            ) {
                Row(
                    Modifier.fillMaxWidth().padding(vertical = 4.dp).semantics(
                        mergeDescendants = true
                    ) {
                        liveRegion = LiveRegionMode.Polite
                    },
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (!task.b("Stopped")) Icon(Icons.Default.CheckCircle, null, tint = MaterialTheme.colorScheme.primary)
                    Text(task.s("Message"))
                }
            } else
                Group {
                    Title(
                        task.s("Stage").ifBlank {
                            if (task.b("Failed")) "Unable to finish" else task.s("Name")
                        }
                    )
                    Hint(task.s("Message"))
                    if (failedStats) {
                        if (logs && task.s("Log").isNotBlank())
                            TextButton({ showLog = true }) { Text("View diagnostics") }
                        else TextButton({ go("Diagnostics") }) { Text("Diagnostic settings") }
                    }
                    if (busy && !task.b("Confirm")) {
                        val total = task.i("Total")
                        if (total > 0) {
                            LinearProgressIndicator(
                                { task.i("Bytes").toFloat() / total },
                                Modifier.fillMaxWidth(),
                            )
                            Hint("${task.i("Bytes")} of $total bytes")
                        } else {
                            LinearProgressIndicator(Modifier.fillMaxWidth())
                            if (task.i("Bytes") > 0) Hint("${task.i("Bytes")} bytes received")
                        }
                        if (task.s("Stage") == "Connecting" || (stats && task.s("Stage") != "Finishing camera stats"))
                            OutlinedButton({ request("backupStop") }, Modifier.fillMaxWidth()) {
                                Text("Stop")
                            }
                    }
                }
        }
        if (!busy && stats && report.length() > 0) Report(report)
        if (!busy && !stats) {
            Line("Saved backups") {
                TextButton({ request("backupFolder") }, enabled = !pending) { Text("Import file…") }
            }
            if (library.i("Unreadable") > 0) Hint("${library.i("Unreadable")} unreadable backups")
            val entries = library.optJSONArray("Items") ?: JSONArray()
            if (entries.length() == 0) Hint("No saved backups yet.")
            for (i in 0 until entries.length()) {
                val entry = entries.getJSONObject(i)
                key(entry.s("ID")) {
                    Group {
                        var menu by remember { mutableStateOf(false) }
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.weight(1f)) { Title(entry.s("Name")) }
                            Box {
                                IconButton({ menu = true }, enabled = !pending) {
                                    Icon(
                                        Icons.Default.MoreVert,
                                        "More options for ${entry.s("Name")}",
                                    )
                                }
                                DropdownMenu(menu, { menu = false }) {
                                    for (action in listOf("Rename", "Delete")) {
                                        DropdownMenuItem(
                                            text = { Text(action) },
                                            onClick = {
                                                menu = false
                                                item = entry
                                                name = entry.s("Name")
                                                dialog = action
                                            },
                                        )
                                    }
                                }
                            }
                        }
                        Hint(
                            "${entry.s("Date").take(16).replace('T',' ')} · Firmware ${entry.s("Firmware")} · ${entry.i("Size")} bytes"
                        )
                        Hint(entry.s("Unverified"))
                        if (entry.b("Reverified")) Hint("Integrity reverified")
                        FlowRow {
                            for (label in listOf("Restore", "Export")) {
                                TextButton(
                                    {
                                        item = entry
                                        name = entry.s("Name")
                                        if (label == "Export")
                                            request("backupExport", entry.s("ID"))
                                        else dialog = label
                                    },
                                    enabled =
                                        !pending &&
                                            (label != "Restore" || entry.s("Unverified") == ""),
                                ) {
                                    Text(label)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    if (task.b("Confirm")) {
        val ticket = task.s("Ticket")
        fun cancel() {
            request("backupCancel", ticket = ticket)
        }
        AlertDialog(
            ::cancel,
            title = { Text("Restore ${task.s("Name")}?") },
            text = { Text(task.s("Message")) },
            confirmButton = {
                Button({ request("backupConfirm", ticket = ticket) }, enabled = !pending) {
                    Text("Replace settings")
                }
            },
            dismissButton = { TextButton(::cancel) { Text("Cancel") } },
        )
    } else if (dialog != "") {
        val edit = dialog == "Create backup" || dialog == "Rename"
        AlertDialog(
            { dialog = "" },
            title = { Text(dialog) },
            text = {
                if (edit)
                    OutlinedTextField(
                        name,
                        { name = it },
                        label = { Text("Backup name") },
                        singleLine = true,
                    )
                else
                    Text(
                        if (dialog == "Delete") "Permanently delete “$name”?"
                        else
                            "Connect to your X-E5 and create a safety backup before restoring “$name”? You’ll confirm again before any settings are written."
                    )
            },
            confirmButton = {
                TextButton(
                    {
                        request(
                            when (dialog) {
                                "Delete" -> "backupDelete"
                                "Restore" -> "backupPrepare"
                                "Rename" -> "backupRename"
                                else -> "backupCreate"
                            },
                            if (dialog == "Create backup") "" else item.s("ID"),
                            name,
                        )
                        dialog = ""
                    },
                    enabled = !edit || name.isNotBlank(),
                ) {
                    Text(if (dialog == "Restore") "Continue" else dialog)
                }
            },
            dismissButton = { TextButton({ dialog = "" }) { Text("Cancel") } },
        )
    }
}

@Composable
fun Ui.Report(data: JSONObject) {
    val id = data.s("ReadAt")
    var confirm by remember(id) { mutableStateOf(false) }
    var privateData by remember(id) { mutableStateOf("") }
    Group {
        Title("X-E5 · Firmware ${data.s("Firmware")}")
        Hint(data.s("Lens"))
        Hint("${id.take(19).replace('T',' ')} · ${data.i("FieldCount")} fields")
        val count = data.o("Counters")
        for ((k, label) in
            listOf(
                "total_shot_count" to "Total shots",
                "rear_curtain_shutter_count" to "Mechanical shutter",
                "electronic_shutter_count" to "Electronic shutter",
            )) {
            if (count.has(k)) Line(label) { Text(count.s(k)) }
        }
    }
    Group {
        for (section in listOf("Device", "Counters", "Dates", "Logging")) {
            val values = data.o(section)
            if (values.length() > 0)
                Fold(section) {
                    for (k in values.keys().asSequence().sorted()) Line(
                        k.replace('_', ' ').replaceFirstChar { it.uppercase() },
                        values.s(k),
                    )
                }
        }
        OutlinedButton({ if (privateData == "") confirm = true else privateData = "" }) {
            Text(if (privateData == "") "Reveal full report" else "Hide full report")
        }
        if (privateData != "") {
            TextButton({ copy(privateData) }) { Text("Copy full report") }
            SelectionContainer { Text(privateData) }
        }
    }
    if (confirm)
        AlertDialog(
            { confirm = false },
            title = { Text("Show private identifiers?") },
            text = { Text("This report can include serial numbers and Bluetooth identifiers.") },
            confirmButton = {
                TextButton({
                    confirm = false
                    launchUi {
                        val v = obj("cameraReportDetails", "ID" to id)
                        privateData = v.o("Bluetooth").toString(2) + "\n" + v.s("Vital")
                    }
                }) {
                    Text("Reveal")
                }
            },
            dismissButton = { TextButton({ confirm = false }) { Text("Cancel") } },
        )
}
