package app.frameport

import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

// Keep the original Bluetooth event in diagnostics and preserve restore warnings.
private val gattFailure = Regex("""GATT \d+ on [A-Fa-f0-9]{4}\.?""")
internal fun bluetoothMessage(message: String): String =
    gattFailure.replace(message,
        "Bluetooth communication failed. Keep the X-E5 awake and close other camera apps.")

private val reportLabels = mapOf(
    "total_operation_second" to "Total operating time",
    "shooting_mode_operation_second" to "Time in shooting mode",
    "evf_total_display_second" to "Electronic viewfinder usage",
    "gps_positioning_second" to "GPS positioning time",
    "cmos_cleaning_datetime" to "Last sensor cleaning",
    "sensor_dust_check_datetime" to "Last sensor dust check",
    "usb_insertion_count" to "USB connections",
    "ok_switch_count" to "OK button presses",
    "s1_switch_count" to "Shutter half-presses",
    "start_count" to "Power cycles",
    "lens_attachment_count" to "Lens attachments",
    "command_dial_push" to "Command dial presses",
    "command_dial_rotation" to "Command dial rotations",
    "temp_warning_count" to "Temperature warnings",
    "temp_warning_power_off_count" to "Temperature shutdowns",
    "cmos_temp_performance" to "Sensor temperature · performance",
    "cmos_temp_function" to "Sensor temperature · function",
    "cmos_temp_unguaranteed" to "Sensor temperature · outside rated range",
    "total_shot_count" to "Total shots",
    "rear_curtain_shutter_count" to "Mechanical shutter",
    "electronic_shutter_count" to "Electronic shutter",
)

internal fun reportLabel(key: String): String =
    reportLabels[key] ?: key.replace('_', ' ').replaceFirstChar { it.uppercase() }

private val cameraDate = Regex("""^(\d{4})[-/ .]?(\d{2})[-/ .]?(\d{2})""")

internal fun reportValue(key: String, raw: String): String {
    if (key.endsWith("_second")) {
        val seconds = raw.toLongOrNull()?.takeIf { it >= 0 } ?: return "Not available"
        return if (seconds < 60) "$seconds s" else "${seconds / 3600} h ${seconds / 60 % 60} min"
    }
    if (key.endsWith("_datetime")) {
        val match = cameraDate.find(raw) ?: return "Not available"
        val (y, m, d) = match.destructured
        val date = runCatching { LocalDate.of(y.toInt(), m.toInt(), d.toInt()) }.getOrNull()
        if (date == null || date.year == 0) return "Not available"
        return date.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM))
    }
    return raw
}
