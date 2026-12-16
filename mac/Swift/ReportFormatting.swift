import Foundation

enum CameraReading {
    static let labels = [
        "total_shot_count": "Total shots",
        "front_curtain_shutter_count": "Front curtain actuations",
        "rear_curtain_shutter_count": "Mechanical shutter",
        "electronic_shutter_count": "Electronic shutter",
        "lens_attachment_count": "Lens attachments",
        "flash_count": "Flash uses",
        "start_count": "Power cycles",
        "total_operation_second": "Total operating time",
        "shooting_mode_operation_second": "Time in shooting mode",
        "evf_total_display_second": "Electronic viewfinder usage",
        "gps_positioning_second": "GPS positioning time",
        "cmos_cleaning_datetime": "Last sensor cleaning",
        "sensor_dust_check_datetime": "Last sensor dust check",
        "usb_insertion_count": "USB connections",
        "ok_switch_count": "OK button presses",
        "s1_switch_count": "Shutter half-presses",
        "command_dial_push": "Command dial presses",
        "command_dial_rotation": "Command dial rotations",
        "temp_warning_count": "Temperature warnings",
        "temp_warning_power_off_count": "Temperature shutdowns",
        "cmos_temp_performance": "Sensor temperature · performance",
        "cmos_temp_function": "Sensor temperature · function",
        "cmos_temp_unguaranteed": "Sensor temperature · outside rated range"
    ]

    static func label(_ field: String) -> String {
        if let label = labels[field] { return label }
        let words = field.replacingOccurrences(of:"_", with:" ")
        return words.prefix(1).uppercased() + String(words.dropFirst())
    }

    static func formatted(_ field: String, _ raw: String, group: String) -> String {
        if group == "Dates" {
            // Validate the camera's calendar date independently of its clock and time zone.
            let digits = raw.prefix(10).filter { $0.isNumber }
            guard digits.count >= 8, let year = Int(digits.prefix(4)), year > 0,
                  let month = Int(digits.dropFirst(4).prefix(2)),
                  let day = Int(digits.dropFirst(6).prefix(2)) else { return "Not available" }
            let calendar = Calendar(identifier: .gregorian)
            let parts = DateComponents(year:year, month:month, day:day, hour:12)
            guard parts.isValidDate(in:calendar), let date = calendar.date(from:parts) else { return "Not available" }
            return date.formatted(date:.abbreviated,time:.omitted)
        }
        guard group == "Counters", let n = Int(raw), n >= 0 else { return raw }
        if field.hasSuffix("_second") {
            return n < 60 ? "\(n) s" : "\((n / 3600).formatted()) h \(n / 60 % 60) min"
        }
        return n.formatted()
    }

    static func timestamp(_ raw: String) -> String {
        let parser = ISO8601DateFormatter()
        parser.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date = parser.date(from:raw) ?? ISO8601DateFormatter().date(from:raw)
        return date?.formatted(date:.abbreviated,time:.shortened) ?? raw
    }
}
