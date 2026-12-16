package app.frameport

import org.junit.Assert.*
import org.junit.Test

class ReportFormattingTest {
    @Test fun cameraDates() {
        for (value in listOf("2000-00-00-00:08:00", "2025-02-29", "0000-01-01"))
            assertEquals("Not available", reportValue("cmos_cleaning_datetime", value))
        assertNotEquals("Not available", reportValue("sensor_dust_check_datetime", "2024-02-29"))
    }

    @Test fun durationAndLabels() {
        assertEquals("123 h 11 min", reportValue("total_operation_second", "443506"))
        assertEquals("10 s", reportValue("gps_positioning_second", "10"))
        assertEquals("USB connections", reportLabel("usb_insertion_count"))
        assertEquals("123", reportValue("total_shot_count", "123"))
    }

    @Test fun technicalErrorKeepsRestoreWarning() {
        val message = bluetoothMessage("GATT 133 on 85B9. Restore could not be confirmed.")
        assertFalse(message.contains("GATT"))
        assertTrue(message.contains("Restore could not be confirmed"))
    }
}
