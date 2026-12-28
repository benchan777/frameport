@file:OptIn(
    ExperimentalMaterial3Api::class,
    ExperimentalMaterial3ExpressiveApi::class,
    ExperimentalFoundationApi::class,
)

package app.frameport

import android.os.Build
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.*
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.*
import androidx.compose.ui.semantics.*
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.*
import org.json.*

fun JSONObject.s(k: String) = if (isNull(k)) "" else optString(k)

fun JSONObject.b(k: String) = optBoolean(k)

fun JSONObject.i(k: String) = optInt(k)

fun JSONObject.o(k: String) = optJSONObject(k) ?: JSONObject()

fun Double.pretty() = "%.1f".format(this)

fun Number.mb() = (toDouble() / 1e6).pretty() + " MB"

class CameraError(msg: String, val offline: Boolean) : Exception(msg)

class Ui(val host: Main, initial: String) {
    val connection = Connection(this)
    var serial = 0
    internal val native = host.bridge
    val scope = host.lifecycleScope
    private val boot = JSONObject(initial)
    var theme by mutableStateOf(boot.s("theme"))
    var wallpaper by mutableStateOf(host.prefs.getBoolean("wallpaperAccent", false))
    var haptics by mutableStateOf(native.hapticsEnabled())
    var save by mutableStateOf(!native.useOriginalWifi())
    var auto by mutableStateOf(boot.o("options").b("Gallery"))
    var dateFolders by mutableStateOf(boot.o("options").b("DateFolders"))
    var restore by mutableStateOf(boot.o("options").b("Restore"))
    var logs by mutableStateOf(boot.o("options").b("Diagnostics"))
    var geo by mutableStateOf(JSONObject())
    val sharing
        get() = geo.b("active") || geo.b("pending")

    fun geoChanged(state: JSONObject) {
        geo = state
    }

    var folder by mutableStateOf("")
    var panel by mutableStateOf("")
    var parent = ""
    var error by mutableStateOf("")
    var ip by mutableStateOf(DEFAULT_CAMERA_IP)
    var connecting by mutableStateOf(false)
    var opening by mutableStateOf(false)
    var recentImport by mutableStateOf("")
    var recentFolder by mutableStateOf("")
    var closeStage by mutableStateOf("")
    var closing by mutableStateOf(false)
    var gallery by mutableStateOf<JSONObject?>(null)
    var radio by mutableStateOf(JSONObject())
    var ble by mutableStateOf(Meter())
    var wifi by mutableStateOf(Meter())
    var allowPreload by mutableStateOf(false)
    var album: Album? = null
    private val lowRam =
        host.getSystemService(android.app.ActivityManager::class.java).isLowRamDevice

    fun previewVisibility(visible: Boolean) {
        allowPreload = visible && !lowRam
        if (!allowPreload) album?.trim(0L)
    }

    suspend fun whileVisible(block: suspend () -> Unit) {
        host.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { block() }
    }

    var measuring by mutableStateOf(false)
    var statsLog by mutableStateOf("")
    var backupLog by mutableStateOf("")
    var task by mutableStateOf(JSONObject())
    var report by mutableStateOf(JSONObject())
    var transfer by mutableStateOf(false)
    val idle
        get() =
            !connecting && gallery == null && !closing && !opening && !task.b("Busy") && !measuring

    fun feedback(kind: String = "tap") = native.feedback(kind)

    fun toast(text: String) {
        android.widget.Toast.makeText(host, text, android.widget.Toast.LENGTH_SHORT).show()
    }

    fun copy(text: String) {
        if (text.isBlank()) return toast("No log available yet")
        host
            .getSystemService(android.content.ClipboardManager::class.java)
            .setPrimaryClip(android.content.ClipData.newPlainText("Frameport", text))
        toast("Copied")
    }

    fun fail(e: Exception) {
        if (e is CancellationException) throw e
        feedback("failure")
        error = e.message ?: "Camera unavailable"
    }

    fun launchUi(block: suspend () -> Unit) =
        scope.launch {
            try {
                block()
            } catch (e: Exception) {
                fail(e)
            }
        }

    suspend fun api(action: String, vararg fields: Pair<String, Any>): Any {
        val q =
            Main.fields(
                "Action",
                action,
                "IP",
                cameraAddress(connection.manual, ip),
                "Version",
                gallery?.i("version") ?: 0,
            )
        fields.forEach { q.put(it.first, it.second) }
        return withContext(Dispatchers.IO) {
            val r = when (action) {
                "largePreview", "preview", "connect", "scanGallery", "refreshGallery", "clearFilter" ->
                    GalleryReply(parseGalleryPacket(Main.galleryPacket(q.toString())))
                else -> JSONTokener(Main.rpc(1, q.toString())).nextValue()
            }
            if (r is JSONObject && r.has("error")) throw CameraError(r.s("error"), r.b("offline"))
            r
        }
    }

    suspend fun obj(action: String, vararg fields: Pair<String, Any>) =
        api(action, *fields) as JSONObject

    fun go(name: String) {
        parent = if (panel == "Settings") panel else ""
        panel = name
        feedback()
    }

    fun back() {
        panel = parent
        parent = ""
    }

    fun show() {
        host.setContent {
            val dark = theme == "dark" || theme == "auto" && isSystemInDarkTheme()
            val colors =
                when {
                    wallpaper && Build.VERSION.SDK_INT >= 31 ->
                        if (dark) dynamicDarkColorScheme(host) else dynamicLightColorScheme(host)
                    dark ->
                        darkColorScheme(
                            primary = Color(0xff9ecaff),
                            onPrimary = Color(0xff003258),
                            background = Color(0xff151518),
                            surface = Color(0xff19191b),
                            surfaceContainer = Color(0xff252528),
                            primaryContainer = Color(0xff26496a),
                            onPrimaryContainer = Color(0xffd3e5ff),
                            secondaryContainer = Color(0xff394c61),
                            onSecondaryContainer = Color(0xffe0edff),
                            onSurfaceVariant = Color(0xffcacbd1),
                        )
                    else ->
                        lightColorScheme(
                            primary = Color(0xff285e95),
                            background = Color(0xfff6f6f7),
                            surface = Color(0xfffafafa),
                            surfaceContainer = Color(0xffeaeaec),
                            primaryContainer = Color(0xffd3e5ff),
                            onPrimaryContainer = Color(0xff123455),
                            secondaryContainer = Color(0xffdce7f4),
                            onSecondaryContainer = Color(0xff1c3048),
                            onSurfaceVariant = Color(0xff44474e),
                        )
                }
            LaunchedEffect(dark) { native.appearance(dark) }
            LaunchedEffect(connecting, gallery != null, transfer, task.b("Busy"), measuring) {
                native.awake(
                    measuring || connecting || gallery != null || transfer || task.b("Busy")
                )
            }
            LaunchedEffect(measuring) {
                while (measuring) {
                    delay(1000)
                    measuring = obj("intervalStatus").b("Running")
                }
            }
            LaunchedEffect(Unit) {
                folder = api("destination").toString()
                task = obj("backupStatus")
                if (task.has("Report")) report = task.o("Report")
                if (task.b("Busy"))
                    panel = if (task.b("Stats")) "Camera stats" else "Backup & Restore"
                measuring = obj("intervalStatus").b("Running")
            }
            LaunchedEffect(connecting, gallery != null) {
                ble = Meter()
                wifi = Meter()
                if (connecting || gallery != null)
                    whileVisible {
                        while (connecting || gallery != null) {
                            val b = obj("wakeSignal")
                            ble = Meter(b.i("DBM"), b.s("Origin"))
                            if (gallery != null) {
                                val w = api("wifiSignal") as? JSONObject
                                wifi = if (w == null) Meter() else Meter(w.i("dbm"), w.s("details"))
                            }
                            delay(3000)
                        }
                    }
            }
            MaterialExpressiveTheme(colorScheme = colors) {
                Surface(Modifier.fillMaxSize(), color = colors.background) {
                    Column(Modifier.safeDrawingPadding().imePadding()) {
                        if (gallery != null) Gallery(Modifier.weight(1f))
                        when {
                            panel != "" -> {
                                BackHandler { if (!task.b("Busy")) back() }
                                Header(panel, if (task.b("Busy")) null else ::back)
                                when (panel) {
                                    "Camera stats",
                                    "Backup & Restore" -> Tools()
                                    else -> Preferences()
                                }
                            }
                            gallery != null -> Unit
                            else -> Home()
                        }
                    }
                    if (error != "")
                        AlertDialog(
                            onDismissRequest = { error = "" },
                            title = { Text("Frameport") },
                            text = { Text(error) },
                            confirmButton = { TextButton({ error = "" }) { Text("OK") } },
                        )
                }
            }
        }
    }
}

@Composable
fun Header(
    title: String,
    back: (() -> Unit)? = null,
    selection: Boolean = false,
    compact: Boolean = false,
    actions: @Composable RowScope.() -> Unit = {},
) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp).heightIn(min = if (compact) 48.dp else 56.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (title == "Frameport")
            Image(painterResource(R.drawable.icon), null, Modifier.size(32.dp))
        if (back != null) {
            if (selection) TextButton(back, Modifier.semantics { contentDescription = "Clear selection" }) {
                Text("Clear")
            } else IconButton(back) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back")
            }
        }
        Text(
            title,
            Modifier.weight(1f).padding(start = 6.dp),
            style =
                if (selection) MaterialTheme.typography.titleMedium
                else MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
        )
        actions()
    }
}

@Composable
fun Page(scroll: ScrollState = rememberScrollState(), content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier.widthIn(max = 680.dp)
                .fillMaxWidth()
                .verticalScroll(scroll)
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
            content = content,
        )
    }
}

@Composable
fun CompactGroup(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), content = content)
    }
}

@Composable
fun Group(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(24.dp),
        color = MaterialTheme.colorScheme.surfaceContainer,
    ) {
        Column(
            Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            content = content,
        )
    }
}

@Composable
fun Title(text: String) =
    Text(text, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

@Composable
fun Hint(text: String) {
    if (text.isNotBlank())
        Text(
            text,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
}

@Composable
fun Line(label: String, detail: String = "", end: @Composable () -> Unit = {}) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Title(label)
            Hint(detail)
        }
        end()
    }
}

@Composable
fun Ui.Fold(label: String, content: @Composable () -> Unit) {
    var open by remember(label) { mutableStateOf(false) }
    val angle by androidx.compose.animation.core.animateFloatAsState(if (open) 180f else 0f)
    Column(Modifier.fillMaxWidth()) {
        Box(
            Modifier.clickable {
                feedback("tick")
                open = !open
            }
        ) {
            Line(label) {
                Icon(
                    Icons.Default.KeyboardArrowDown,
                    if (open) "Collapse" else "Expand",
                    Modifier.rotate(angle),
                )
            }
        }
        androidx.compose.animation.AnimatedVisibility(visible = open) { Column { content() } }
    }
}

@Composable
fun Ui.Signals() {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        for ((value, res) in listOf(ble.dbm to R.drawable.bluetooth, wifi.dbm to R.drawable.wifi)) {
            if (value in -126..-1)
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Icon(
                        painterResource(res),
                        (if (res == R.drawable.wifi) "Wi-Fi" else "Bluetooth") + " · " + signalQuality(value, res == R.drawable.bluetooth),
                        Modifier.size(18.dp),
                        tint = if (signalQuality(value, res == R.drawable.bluetooth) == "Weak")
                            if (MaterialTheme.colorScheme.surface.luminance() < .5f) Color(0xFFFFBE55) else Color(0xFF905000)
                        else MaterialTheme.colorScheme.primary,
                    )
                    Text("$value dBm", style = MaterialTheme.typography.labelMedium)
                }
        }
    }
}
