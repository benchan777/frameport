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
        failed -> listOf("Check Bluetooth", "Check camera Wi-Fi", "Couldn’t open gallery")[step]
        waiting -> idle[step]
        else -> listOf("Connecting over Bluetooth", "Joining camera Wi-Fi", "Opening gallery")[step]
    }
}
