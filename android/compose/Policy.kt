package app.frameport

// Camera list indices stay stable while the camera discovers additional objects.
const val PAGE_SIZE = 24

fun itemRange(page: Int, total: Int): IntRange {
    val start = page * PAGE_SIZE
    return start until minOf(total, start + PAGE_SIZE)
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

fun batchEtaSeconds(
    pending: Int,
    done: Int,
    savedBytes: Long,
    current: ImportReading,
    history: Collection<Pair<Long, Double>> = emptyList(),
    sizes: List<Long> = emptyList(),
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
    var bytes = 0.0
    for (i in done until done + pending) {
        val size =
            if (i == done && current.size > 0) current.size.toDouble()
            else sizes.getOrNull(i)?.takeIf { it > 0 }?.toDouble() ?: average
        bytes +=
            if (i == done) (size - current.received.coerceAtLeast(0)).coerceAtLeast(0.0) else size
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
