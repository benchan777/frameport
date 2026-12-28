package app.frameport

import org.junit.Assert.*
import org.junit.Test

class PolicyTest {
    @Test fun estimateIgnoresStartupAndSmoothsSamples() {
        val rate = LiveRate()
        assertNull(rate.sample(250, 1000000))
        assertNull(rate.sample(750, 7000000))
        assertNull(rate.sample(1250, 7000000))
        assertNull(rate.sample(2250, 21000000))
        assertEquals(12.0, rate.sample(3250, 37000000)!!, 0.001)
        assertEquals(12.0, rate.sample(3500, 38000000)!!, 0.001)
        assertEquals(9.9, rate.sample(4250, 43000000)!!, 0.001)
        assertNull(rate.sample(4500, 100))
    }

    @Test fun batchTotalRequiresEveryOriginalSize() {
        assertNull(BatchSizes(emptyList()).totalBytes)
        assertNull(BatchSizes(listOf(25L, 0L)).totalBytes)
        val sizes = BatchSizes(listOf(25L, 15L))
        sizes.remaining(1, ImportReading("next"), 25.0)
        assertEquals(40L, sizes.totalBytes)
    }

    @Test fun onlyMinimizedCompleteImportsDismissQuietly() {
        assertTrue(quietSuccess(true, 3, 3, 0, false))
        assertFalse(quietSuccess(false, 3, 3, 0, false))
        assertFalse(quietSuccess(true, 2, 3, 0, false))
        assertFalse(quietSuccess(true, 3, 3, 1, false))
        assertFalse(quietSuccess(true, 3, 3, 0, true))
    }

    @Test fun pageJumpChecksCurrentBounds() {
        assertEquals(0, jumpIndex("1", 35))
        assertEquals(34, jumpIndex("35", 35))
        assertEquals(816..821, itemRange(34, 822))
        listOf("", "0", "-1", "36", "99999999999").forEach { assertNull(jumpIndex(it,35)) }
    }

    @Test fun conciseImportDuration() {
        assertEquals("3s", importDuration(3))
        assertEquals("59s", importDuration(59))
        assertEquals("1m 0s", importDuration(60))
        assertEquals("2m 5s", importDuration(125))
    }

    @Test fun galleryHeadingSeparatesLoadingSelectionAndTransfer() {
        assertEquals("Loading photos…", galleryHeading(0,0,false,true))
        assertEquals("0 photos", galleryHeading(0,0,false,false))
        assertEquals("1 photo", galleryHeading(1,0,false,true))
        assertEquals("2 selected", galleryHeading(824,2,false,false))
        assertEquals("Importing…", galleryHeading(824,2,true,false))
        assertEquals("Importing…", galleryHeading(824,0,true,false))
    }

    @Test fun signalAndWakeLabelsMatchMac() {
        assertEquals("Strong", signalQuality(-65, true))
        assertEquals("Good", signalQuality(-80, true))
        assertEquals("Weak", signalQuality(-81, true))
        assertEquals("Good", signalQuality(-72, false))
        assertEquals("Weak", signalQuality(-73, false))
        assertEquals("Unavailable", signalQuality(0, false))
        assertEquals("Woke from sleep", wakeDescription("sleep"))
        assertEquals("Woke from standby", wakeDescription("explicit"))
        assertEquals("", wakeDescription("direct"))
    }

    @Test fun zoomUsesDecodedPixelsAndBothViewportDimensions() {
        assertEquals(2f, actualZoom(2400, 1600, 1200, 2600))
        assertEquals(3f, actualZoom(1500, 3000, 1800, 1000))
        assertEquals(.5f, actualZoom(600, 400, 1200, 2400))
    }

    @Test
    fun binaryGalleryPacketKeepsImageBytesSeparate() {
        val header = """{"name":"café.RAF"}"""
        val bytes = header.toByteArray() + byteArrayOf(0, -1, -40, 0, -1, -39)
        val packet = parseGalleryPacket(bytes)
        assertEquals(header, packet.header)
        val image = requireNotNull(packet.image)
        assertEquals(5, image.remaining())
        assertEquals(0, image.get(2).toInt())
        assertEquals(-1, image.get(0).toInt())
        assertNull(parseGalleryPacket(byteArrayOf(123, 125, 0)).image)
        assertTrue(runCatching { parseGalleryPacket(header.toByteArray()) }.isFailure)
    }

    @Test
    fun pendingByteTotalsFollowMixedSizesAndHandoffs() {
        val sizes = BatchSizes(listOf(0L, 200L, 0L, 75L))
        val current = ImportReading("test", size = 100, received = 25)
        assertEquals(400.0, sizes.remaining(0, current, 50.0), 0.0)
        assertEquals(400.0, sizes.remaining(0, current, 50.0), 0.0)
        assertEquals(375.0, sizes.remaining(1, ImportReading(""), 100.0), 0.0)
        assertEquals(250.0, sizes.remaining(1, current, 100.0), 0.0)
        assertEquals(150.0, sizes.remaining(2, current, 100.0), 0.0)
        assertEquals(75.0, sizes.remaining(3, ImportReading(""), 100.0), 0.0)
        assertEquals(0.0, sizes.remaining(4, ImportReading(""), 100.0), 0.0)
    }

    @Test
    fun mixedBatchUsesKnownSizesAndElapsedTimes() {
        val recent = listOf(4_000_000L to 1.0, 6_000_000L to 4.0)
        val sizes = BatchSizes(listOf(0L, 0L, 8_000_000L, 2_000_000L))
        assertEquals(5L, batchEtaSeconds(2, 2, 10_000_000, ImportReading(""), recent, sizes))
        assertEquals(
            2L,
            batchEtaSeconds(
                2,
                2,
                10_000_000,
                ImportReading("c", 4_000_000, 8_000_000, 7.0),
                recent,
                sizes,
            ),
        )
    }

    @Test
    fun batchEstimateSurvivesPhotoHandoff() {
        val first = ImportReading("a", 10_000_000, 10_000_000, 2.0)
        var seconds = batchEtaSeconds(3, 0, 0, first)
        assertEquals(10L, seconds)
        for (file in
            listOf(
                ImportReading("", rate = 2.0),
                ImportReading("b"),
                ImportReading("b", size = 6_000_000),
            )) {
            seconds = batchEtaSeconds(2, 1, 10_000_000, file) ?: seconds
            assertEquals(10L, seconds)
        }
        assertEquals(
            7L,
            batchEtaSeconds(2, 1, 10_000_000, ImportReading("b", 2_000_000, 6_000_000, 2.0)),
        )
    }

    @Test
    fun batchEstimateRequiresUsefulSamples() {
        assertNull(batchEtaSeconds(1, 0, 0, ImportReading("", rate = 1.0)))
        assertNull(batchEtaSeconds(1, 0, 0, ImportReading("", size = 20, rate = Double.NaN)))
        assertNull(batchEtaSeconds(0, 1, 20, ImportReading("", rate = 1.0)))
        assertEquals(1L, batchEtaSeconds(1, 0, 0, ImportReading("", 19, 20, 1.0)))
    }

    @Test
    fun manualAddressIsIsolated() {
        assertEquals("192.168.0.1", cameraAddress(false, "192.168.5.1"))
        assertEquals("192.168.0.1", cameraAddress(true, "   "))
        assertEquals("192.168.5.1", cameraAddress(true, " 192.168.5.1 "))
    }

    @Test
    fun progressLinesFollowReachedSteps() {
        for (stage in -1..2) {
            assertEquals(stage >= 1, segmentReached(0, stage))
            assertEquals(stage == 2, segmentReached(1, stage))
            assertFalse(segmentReached(2, stage))
        }
    }

    @Test
    fun activeStepUsesItsOwnStatus() {
        fun status(
            stage: Int,
            closing: Boolean = false,
            opening: Boolean = false,
            failed: Boolean = false,
        ) =
            connectionDetail(
                stage,
                closing,
                opening,
                failed,
                false,
                "X-E5",
                "Pairing",
                "Joining",
                "Camera refused",
            )
        assertEquals("", status(-1))
        assertEquals("Pairing", status(0))
        assertEquals("Joining", status(1))
        assertEquals("Open the gallery when you’re ready.", status(2))
        assertEquals("Check your X-E5 for an approval prompt.", status(2, opening = true))
        assertEquals("Camera refused", status(2, failed = true))
        assertEquals("Disconnecting…", status(1, closing = true))
    }

    @Test
    fun cachePreservesCurrentPageAndPrioritizesNext() {
        val costs = (0..95).associateWith { 1024L }
        fun kept(budget: Long) = costs.keys - cacheVictims(costs, 24, 48, budget).toSet()
        assertEquals((24..47).toSet(), kept(0))
        assertEquals((24..47).toSet(), kept(1000))
        assertEquals((24..55).toSet(), kept(32 * 1024L))
        assertEquals((0..71).toSet(), kept(Long.MAX_VALUE))
        assertEquals(listOf(23, 0), cacheVictims(mapOf(0 to 8L, 23 to 2L, 24 to 8L), 24, 48, 9L))
    }

    @Test
    fun displaySnapshotsCompareByValue() {
        assertEquals(Meter(-63, "sleep"), Meter(-63, "sleep"))
        assertNotEquals(Meter(-63, "sleep"), Meter(-63, "awake"))
        assertEquals(ImportReading("a", 10), ImportReading("a", 10))
        assertNotEquals(ImportReading("a", 10), ImportReading("a", 11))
        assertEquals(4L, 1000 / PROGRESS_INTERVAL_MS)
    }

    @Test
    fun onlyBriefSingleFingerTapsToggleViewerControls() {
        assertTrue(isViewerTap(false, 3f, 150, 8f, 500))
        assertFalse(isViewerTap(true, 0f, 50, 8f, 500))
        assertFalse(isViewerTap(false, 9f, 50, 8f, 500))
        assertFalse(isViewerTap(false, 1f, 500, 8f, 500))
    }

    @Test
    fun dragAcrossPhotos() {
        assertTrue(startsSelection(-15f, 3f))
        assertFalse(startsSelection(5f, -20f))
        assertFalse(startsSelection(10f, 10f))
        val existing = setOf(2, 28)
        assertEquals(setOf(2, 25, 26, 28, 29), dragSelection(existing, 29, 25) { it != 27 })
        assertEquals(setOf(2, 28, 29), dragSelection(existing, 29, 28) { true })
        assertEquals(setOf(2, 28, 29, 30), dragSelection(existing, 28, 30) { true })
    }

    @Test
    fun galleryBoundaries() {
        assertTrue(itemRange(0, 0).isEmpty())
        assertEquals(0..23, itemRange(0, 814))
        assertEquals(792..813, itemRange(33, 814))
        assertEquals(21..26, rangeFrom(26, 21))
        assertEquals(21..26, rangeFrom(21, 26))
        assertEquals(null, selectionGap(emptySet()))
        assertEquals(null, selectionGap(setOf(21)))
        assertEquals(null, selectionGap(setOf(21, 22, 23)))
        assertEquals(21..26, selectionGap(setOf(26, 21, 24)))
    }

    @Test
    fun saveBoundary() {
        assertEquals(0.75f, transferProgress(1, 2, 50, 100, true))
        assertTrue(transferProgress(1, 2, 100, 100, true) < 1f)
        assertEquals(0.5f, transferProgress(1, 2, 50, 100, false))
        assertEquals(1f, transferProgress(2, 2, 100, 100, false))
        assertEquals(0f, transferProgress(0, 2, 0, 0, true))
    }

    @Test
    fun stages() {
        assertEquals("Bluetooth connected", stepTitle(0, 1, false, false, true))
        assertEquals("Check Bluetooth", stepTitle(0, 0, true, false, true))
        assertEquals("Open gallery", stepTitle(2, 2, false, true, false))
        assertEquals("Opening gallery", stepTitle(2, 2, false, false, true))
        assertEquals("Camera Wi-Fi connected", stepTitle(1, 2, true, false, true))
    }

    @Test
    fun connectionStates() {
        assertFalse(connectionFailed(-1, true, "", false, false))
        assertTrue(connectionFailed(0, true, "", false, false))
        assertTrue(connectionFailed(1, false, "manual", false, false))
        assertFalse(connectionFailed(1, false, "manual", true, false))
        assertFalse(connectionFailed(2, false, "joined", true, true))
        assertTrue(connectionFailed(2, false, "joined", false, true))
        assertEquals("Wi-Fi connection failed", stepTitle(1, 1, true, true, true))
    }

    @Test
    fun selectionLabels() {
        assertEquals("Import 1 photo", importLabel(1))
        assertEquals("Import 24 photos", importLabel(24))
    }

    @Test fun location() = GeoTest.main(emptyArray())

    @Test fun wake() = WakeTest.main(emptyArray())

    @Test fun advertisements() = AdvertisementTest.main(emptyArray())

    @Test fun wifi() = SavedJoinTest.main(emptyArray())
}
