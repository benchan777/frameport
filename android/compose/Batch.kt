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
import androidx.compose.ui.graphics.*
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import org.json.*

class Batch(val album: Album) {
    private val ui = album.ui
    private val ids = album.selected.sorted()
    private var done by mutableIntStateOf(0)
    private var file by mutableStateOf(ImportReading(""))
    private var stopping by mutableStateOf(false)
    private var saving by mutableStateOf(false)
    private var message by mutableStateOf("")
    private var savedBytes by mutableLongStateOf(0)
    private var token = 0
    private var index = -1

    fun start() {
        ui.transfer = true
        ui.feedback("bulk")
        ui.launchUi {
            try {
                for (i in ids) {
                    if (stopping) break
                    index = i
                    val key = ++ui.serial
                    token = key
                    file = ImportReading(album.tiles[i]?.name ?: "")
                    val poll =
                        ui.launchUi {
                            // Only the display sampler follows activity visibility.
                            ui.whileVisible {
                                while (token == key) {
                                    delay(PROGRESS_INTERVAL_MS)
                                    val v = ui.api("importProgress", "Index" to i, "Token" to key)
                                    if (v is JSONObject && token == key)
                                        file = ImportReading(v.s("name"), v.optLong("received"),
                                            v.optLong("size"), v.optDouble("rate", 0.0))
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
                    file = ImportReading(result.s("name"), bytes, bytes, result.optDouble("rate", 0.0))
                    savedBytes += result.optLong("size")
                    album.selected -= i
                    done++
                    if (album.offline) break
                }
            } catch (e: CameraError) {
                message = e.message.orEmpty()
                if (e.offline) album.offline = true
            } finally {
                ui.transfer = false
                album.anchor = null
                album.base = emptySet()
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

    @Composable
    fun Progress() {
        val running = ui.transfer
        val n = file.received
        val size = file.size
        val rate = file.rate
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
            Column(
                Modifier.verticalScroll(rememberScrollState()).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Title(
                    when {
                        running -> "Importing photo ${done+1} of ${ids.size}"
                        done == ids.size -> "Import complete"
                        stopping -> "Import stopped"
                        else -> "Import interrupted"
                    }
                )
                Hint("$done of ${ids.size} saved · ${savedBytes.mb()} · ${(overall*100).toInt()}%")
                LinearProgressIndicator({ overall }, Modifier.fillMaxWidth())
                Title(file.name.ifEmpty { "Preparing…" })
                if (size > 0) {
                    Hint(
                        "${n.mb()} of ${size.mb()}" +
                            if (rate > 0) " · ${rate.pretty()} MB/s" else ""
                    )
                    LinearProgressIndicator({ part }, Modifier.fillMaxWidth())
                    if (running && rate > 0) {
                        val remaining = (size - n) / 1e6 / rate
                        val avg = if (done > 0) savedBytes / done else size
                        val total = remaining + avg / 1e6 / rate * (ids.size - done - 1)
                        Hint(
                            "Estimated · ${remaining.toInt()} s for photo · ${total.toInt()} s overall"
                        )
                    }
                }
                Hint(message)
                if (album.offline) Hint("Camera disconnected. Reconnect to continue.")
                if (running) {
                    if (stopping) Hint(if (saving) "Finishing the verified file…" else "Stopping…")
                    Button(::stop, Modifier.fillMaxWidth(), enabled = !stopping) {
                        Text("Stop now")
                    }
                } else {
                    if (ui.logs)
                        TextButton({ ui.launchUi { ui.copy(ui.api("transferLog").toString()) } }) {
                            Text("Copy last photo log")
                        }
                    Button(::dismiss, Modifier.fillMaxWidth()) { Text("Done") }
                }
            }
        }
    }
}
