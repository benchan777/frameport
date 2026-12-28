package app.frameport

import java.nio.ByteBuffer

data class GalleryPacket(val header: String, val image: ByteBuffer?)

fun parseGalleryPacket(bytes: ByteArray): GalleryPacket {
    val end = bytes.indexOf(0)
    require(end > 0) { "Invalid gallery response" }
    val offset = end + 1
    return GalleryPacket(
        String(bytes, 0, end, Charsets.UTF_8),
        if (offset < bytes.size) ByteBuffer.wrap(bytes, offset, bytes.size - offset).slice() else null,
    )
}

// Camera list indices stay stable while the camera discovers additional objects.
const val PAGE_SIZE = 24

fun jumpIndex(number: String, pages: Int): Int? =
    number.toIntOrNull()?.takeIf { it in 1..pages }?.minus(1)

fun itemRange(page: Int, total: Int): IntRange {
    val start = page * PAGE_SIZE
    return start until minOf(total, start + PAGE_SIZE)
}

// Measure maximum displacement, so a pan ending at its start is never a tap.
fun isViewerTap(multiple: Boolean, farthest: Float, elapsed: Long, slop: Float, longPress: Long) =
    !multiple && farthest <= slop && elapsed < longPress

fun startsSelection(dx: Float, dy: Float) = kotlin.math.abs(dx) > kotlin.math.abs(dy)

fun dragSelection(initial: Set<Int>, start: Int, end: Int, selectable: (Int) -> Boolean): Set<Int> =
    initial + rangeFrom(start, end).filter(selectable)

fun selectionGap(selected: Set<Int>): IntRange? {
    if (selected.size < 2) return null
    val span = rangeFrom(selected.min(), selected.max())
    return span.takeIf { it.last - it.first + 1 > selected.size }
}

fun rangeFrom(anchor: Int, target: Int) = minOf(anchor, target)..maxOf(anchor, target)

fun transferProgress(done: Int, count: Int, received: Long, size: Long, running: Boolean): Float {
    if (count == 0) return 0f
    // Publishing to the folder can still fail after the last byte arrives.
    val partial =
        if (running && size > 0) (received.toDouble() / size).coerceIn(0.0, 0.9999) else 0.0
    return ((done + partial) / count).toFloat().coerceIn(0f, 1f)
}

fun stepTitle(step: Int, stage: Int, failed: Boolean, waiting: Boolean, auto: Boolean): String {
    val idle =
        listOf(
            "Connect over Bluetooth",
            "Join camera Wi-Fi",
            if (auto) "Open the gallery automatically" else "Open gallery",
        )
    return when {
        step < stage -> listOf("Bluetooth connected", "Camera Wi-Fi connected")[step]
        step > stage -> idle[step]
        failed ->
            listOf("Check Bluetooth", "Wi-Fi connection failed", "Couldn’t open gallery")[step]
        waiting -> idle[step]
        else -> listOf("Connecting over Bluetooth", "Joining camera Wi-Fi", "Opening gallery")[step]
    }
}

// Keep the current page usable even on low-memory devices. Extra pages
// compete for the remaining budget, with the next page taking priority.
fun cacheVictims(costs: Map<Int, Long>, start: Int, end: Int, budget: Long): List<Int> {
    var used = costs.filterKeys { it in start until end }.values.sum()
    val extras = costs.keys.filter { it !in start until end }
    return extras
        .sortedBy { if (it >= end) it - end else PAGE_SIZE + start - it }
        .filter { index ->
            val bytes = costs.getValue(index)
            if (
                index !in start - PAGE_SIZE until end + PAGE_SIZE ||
                    budget == 0L ||
                    used + bytes > budget
            )
                true
            else {
                used += bytes
                false
            }
        }
}

data class Meter(val dbm: Int = 0, val detail: String = "")

data class ImportReading(
    val name: String,
    val received: Long = 0,
    val size: Long = 0,
    val rate: Double = 0.0,
)

// Running totals for the remaining selection. Advance once per saved
// file, keeping the current file separate when its live size is known.
class BatchSizes(private val sizes: List<Long>) {
    val totalBytes = sizes.takeIf { it.isNotEmpty() && it.all { size -> size > 0 } }?.sum()
    private var known = sizes.sumOf { it.coerceAtLeast(0L) }
    private var unknown = sizes.count { it <= 0 }
    private var cursor = 0

    fun remaining(done: Int, current: ImportReading, average: Double): Double {
        while (cursor < done && cursor < sizes.size) {
            val size = sizes[cursor++]
            if (size > 0) known -= size else unknown--
        }
        val estimate = sizes.getOrNull(done) ?: return 0.0
        val planned = if (estimate > 0) estimate.toDouble() else average
        val live = if (current.size > 0) current.size.toDouble() else planned
        return known + unknown * average - planned +
            (live - current.received.coerceAtLeast(0)).coerceAtLeast(0.0)
    }
}

fun batchEtaSeconds(
    pending: Int,
    done: Int,
    savedBytes: Long,
    current: ImportReading,
    history: Collection<Pair<Long, Double>> = emptyList(),
    sizes: BatchSizes? = null,
): Long? {
    if (pending <= 0) return null
    val live = current.rate.takeIf { it.isFinite() && it > 0 }
    val recent =
        if (history.isEmpty()) null
        else history.sumOf { it.first }.toDouble() / 1e6 / history.sumOf { it.second }
    val rate =
        if (recent != null && live != null) recent * 0.8 + live * 0.2
        else recent ?: live ?: return null
    val average = if (done > 0) savedBytes.toDouble() / done else current.size.toDouble()
    if (current.size <= 0 && average <= 0) return null
    val bytes = sizes?.remaining(done, current, average) ?: run {
        val first = if (current.size > 0) current.size.toDouble() else average
        (pending - 1) * average + (first - current.received.coerceAtLeast(0)).coerceAtLeast(0.0)
    }
    return kotlin.math.ceil(bytes / 1e6 / rate).toLong()
}

const val PROGRESS_INTERVAL_MS = 250L

fun connectionFailed(
    stage: Int,
    setupFailed: Boolean,
    joinStage: String,
    busy: Boolean,
    tried: Boolean,
): Boolean =
    stage >= 0 &&
        !busy &&
        (setupFailed || (stage == 1 && joinStage == "manual") || (stage == 2 && tried))

fun importLabel(count: Int) = if (count == 1) "Import 1 photo" else "Import $count photos"

// Each segment represents the transition to the following step.
fun segmentReached(index: Int, stage: Int) = index in 0..1 && stage > index

fun connectionDetail(
    stage: Int,
    closing: Boolean,
    opening: Boolean,
    failed: Boolean,
    auto: Boolean,
    network: String,
    radioMessage: String,
    joinMessage: String,
    galleryError: String,
): String {
    if (closing) return "Disconnecting…"
    return when (stage) {
        0 ->
            radioMessage.ifBlank {
                if (failed) "Keep the camera nearby and check Bluetooth." else "Looking for X-E5…"
            }
        1 ->
            joinMessage.ifBlank {
                radioMessage.ifBlank {
                    if (network.isBlank()) "Starting camera Wi-Fi…"
                    else "Waiting for the camera network…"
                }
            }
        2 ->
            when {
                opening -> "Check your X-E5 for an approval prompt."
                failed ->
                    galleryError.ifBlank {
                        "Check the camera Wi-Fi connection and retry opening the gallery."
                    }
                auto -> "Preparing the gallery…"
                else -> "Open the gallery when you’re ready."
            }
        else -> ""
    }
}

const val DEFAULT_CAMERA_IP = "192.168.0.1"

fun cameraAddress(manual: Boolean, address: String) =
    if (manual) address.trim().ifEmpty { DEFAULT_CAMERA_IP } else DEFAULT_CAMERA_IP

fun wakeDescription(origin: String) = when (origin.lowercase()) {
    "sleep" -> "Woke from sleep"
    "explicit", "implicit", "standby" -> "Woke from standby"
    "already on" -> "Camera already awake"
    else -> ""
}

fun signalQuality(dbm: Int, bluetooth: Boolean) = when {
    dbm !in -126..-1 -> "Unavailable"
    dbm >= (if (bluetooth) -65 else -60) -> "Strong"
    dbm >= (if (bluetooth) -80 else -72) -> "Good"
    else -> "Weak"
}

// Zoom is relative to fit. At actual size each decoded pixel occupies one screen pixel.
fun actualZoom(width: Int, height: Int, viewportWidth: Int, viewportHeight: Int): Float =
    maxOf(width.toFloat() / viewportWidth.coerceAtLeast(1),
          height.toFloat() / viewportHeight.coerceAtLeast(1))

internal fun galleryHeading(total:Int, selected:Int, transferring:Boolean, loading:Boolean):String =
    when {
        transferring -> "Importing…"
        selected > 0 -> "$selected selected"
        total == 0 && loading -> "Loading photos…"
        total == 1 -> "1 photo"
        else -> "$total photos"
    }

internal fun importDuration(seconds: Long): String =
    if (seconds < 60) "${seconds}s" else "${seconds / 60}m ${seconds % 60}s"

// Sample cumulative batch bytes so crossing a file boundary never resets the rate.
// The initial window absorbs startup fluctuations. Subsequent windows track changes.
class LiveRate {
    private var baseline = 0L
    private var baselineMs = -1L
    private var estimate: Double? = null

    fun sample(ms: Long, bytes: Long): Double? {
        if (bytes <= 0) return null
        if (baselineMs < 0 || bytes < baseline) {
            baseline = bytes
            baselineMs = ms
            estimate = null
        }
        val delta = ms - baselineMs
        val window = if (estimate == null) 3000L else 1000L
        if (delta >= window && bytes > baseline) {
            val rate = (bytes - baseline) / (1000.0 * delta)
            estimate = estimate?.let { it * 0.65 + rate * 0.35 } ?: rate
            baseline = bytes
            baselineMs = ms
        }
        return estimate
    }
}

fun quietSuccess(minimized: Boolean, done: Int, total: Int, untracked: Int, offline: Boolean) =
    minimized && total > 0 && done == total && untracked == 0 && !offline
