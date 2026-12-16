package main

import (
	"fmt"
	"github.com/ebitengine/purego/objc"
	"strings"
	"time"
	"unsafe"
)

// All CoreBluetooth state lives on the main queue. Only radio snapshots leave it.
const (
	appInfo  = "8B5ECF55-FC6B-40D0-B4C1-76F64E5453C7"
	identity = "F557D96B-8284-4667-8793-B971C1DECA2A"
	client   = "85B9163E-62D1-49FF-A6F5-054B4630D4A1"
	pass     = "E809256A-915C-4967-92E8-53B7D4CAD213"
	launch   = "600655E6-3637-42F1-8FB2-44EFC5C63B13"
)

var manager, device ID
var found map[string]ID
var pending int
var network, key string
var step string

var link string
var wifi wifiState
var rawBLE rawTransfer
var list []string
var subscribed int
var startup macStartup
var firstRead bool

func report(s string) { update(radio{RAW: rawBLE, Message: wake.status(step, s), Link: link}) }

var wait pairingWait
var phase string
var named, identified bool

// Timer callbacks are dispatched through the same main-thread selector as UI actions.
func schedule(kind string, seconds int) {
	token := fmt.Sprintf("%s:%d", kind, wait.advance())
	time.AfterFunc(time.Duration(seconds)*time.Second, func() { bluetooth(token) })
}
func begin(label string) {
	phase = label
	report(label + "…")
	schedule("timeout", 15)
}
func retryIdentity() {
	if !wait.retry() {
		failPair("No valid camera identifier after 20 reads.")
		return
	}
	step = "retry"
	report(fmt.Sprintf("Waiting for the X-E5 identifier · %d of %d", wait.attempt, maxReads))
	schedule("retry", 1)
}

// Recover only a paired gallery handoff. Never replay settings, Wi-Fi
// launch, or transfers. Replacing the manager retires stale callbacks.
func recoverRegistration(reason string) bool {
	if nativeSettings != nil || !setupBLE.quickPhoto || !wake.requested || endingWake || quitting.Load() || device == 0 || manager == 0 {
		return false
	}
	switch step {
	case "connect", "services", "write" + client, "read" + identity, "write" + identity, "retry", "read2A25", "write" + appInfo:
	default:
		return false
	}
	if !wake.canRetryRegistration(peripheralID(device)) || msg(manager, "state") != 5 {
		return false
	}
	delegate := msg(manager, "delegate")
	if delegate == 0 {
		return false
	}
	wake.registrationRetries++
	wakeNote("Wake registration failed at %.9s · %s · retry %d of 2", step, reason, wake.registrationRetries)
	fallbackScan(delegate, "Retrying registration with the same X-E5")
	schedule("timeout", 35)
	return true
}
func failPair(reason string) {
	if recoverRegistration("setup error or timeout") {
		return
	}
	if setupBLE.quickPhoto {
		rediscovery.report(time.Now(), "failed")
		wakeNote("Failed at %s", step)
	}
	if nativeSettings != nil {
		nativeSettings.log(phase + " · " + reason)
		wait.advance()
		step = "failed"
		nativeSettings.fail(fmt.Errorf("%s", reason))
		return
	}
	wait.advance()
	step = "failed"
	update(radio{RAW: rawBLE, Link: link, SetupFailed: true, Message: reason + " Choose Cancel and restart pairing."})
}
func resetRadio() {
	if measurement != nil {
		intervalDone(measurement, "Measurement interrupted")
		measurement = nil
	}
	setBLESignal(0)
	showOrigin("")
	if step == "standbyDelay" || step == "verifyStandby" {
		wakeNote("Power check interrupted · Bluetooth session reset after %.3f s", time.Since(wake.releasedAt).Seconds())
	}
	rediscovery = rediscoveryStats{}
	wake = wakeSession{}
	setupBLE = bluetoothSetup{}
	launchMode.Store(0)
	wait.advance()
	wait.attempt = 0
	link = ""
	wifi = wifiState{}
	rawBLE = rawTransfer{}
	list = nil
	subscribed = 0
	startup = macStartup{}
	firstRead = false
	named = false
	identified = false
	phase = ""
	step = ""
	network = ""
	key = ""
	found = nil
	if manager != 0 && msg(manager, "state") == 5 {
		msg(manager, "stopScan")
		if device != 0 {
			msg(manager, "cancelPeripheralConnection:", device)
		}
	}
	if device != 0 {
		msg(device, "setDelegate:", ID(0))
		msg(device, "release")
		device = 0
	}
	if manager != 0 {
		msg(manager, "setDelegate:", ID(0))
		msg(manager, "release")
		manager = 0
	}
	report("")
}

// All launch writes and polls run on CoreBluetooth's main queue. A
// matching timer token is required even for the first poll of a retry.
func startCameraWiFi(request byte) {
	if wifi.ready() {
		showNetwork()
		return
	}
	if device == 0 || link != "Bluetooth connected" || rawBLE.Pending {
		return
	}
	startup.sentAt(time.Now())
	if setupBLE.quickPhoto {
		wakeNote("Gallery Wi-Fi launch · request %d · attempt %d", request, startup.attempt)
	}
	setupBLE.note(fmt.Sprintf("Wi-Fi request #%d sent", startup.attempt))
	write(launch, []byte{request, 0})
	if startup.automatic && setupBLE.quickPhoto && startup.attempt == 1 {
		setupBLE.note(fmt.Sprintf("Waiting for Wi-Fi ready before scanning · first retry after %s if still off", firstRetryDelay))
	}
}
func waitingForWiFi() {
	if startup.automatic {
		report(startup.label() + " · " + wifi.label())
	} else {
		report(wifi.label() + " · waiting for the gallery…")
	}
}
func pollCameraWiFi(action string) {
	if action != fmt.Sprintf("poll:%d", wait.serial) || step != "waiting" || device == 0 || link != "Bluetooth connected" {
		return
	}
	if wifi.ready() {
		showNetwork()
		return
	}
	startup.ticks++
	setupBLE.note(fmt.Sprintf("Wi-Fi #%d poll %d · status %04X valid %t", startup.attempt, startup.ticks, wifi.state, wifi.valid))
	now := time.Now()
	if startup.retryAt(now, wifi) {
		startup.recordAt(time.Now(), wifi)
		startCameraWiFi(3)
		return
	}
	if startup.ticks >= wifiStatusLimit {
		startup.recordAt(time.Now(), wifi)
		wait.advance()
		launchMode.Store(0)
		step = "offer"
		phase = "Waiting for camera Wi-Fi"
		message := "Timed out waiting for camera Wi-Fi. " + wifi.label() + "."
		if startup.automatic {
			message = fmt.Sprintf("Camera Wi-Fi didn’t become ready after %d attempts. %s. Try starting Wi-Fi manually.", startup.attempt, wifi.label())
			if startup.attempt == 1 {
				message = "Timed out waiting for camera Wi-Fi. " + wifi.label() + ". Check the camera before retrying."
			}
		}
		update(radio{RAW: rawBLE, Link: link, CanStart: true, SetupFailed: true, Message: message})
		return
	}
	if readable(ap) {
		msg(device, "readValueForCharacteristic:", found[ap])
	}
	schedule("poll", 1)
}
func command(self ID, _ SEL, arg ID) {
	action := text(arg)
	if wakeCommand(self, action) {
		return
	}
	if endingWake && (action == "scan" || action == "quickscan" || action == "stop" || action == "settingsConnect" || action == "startwifi" || action == "alternate" || action == "autowifi") {
		return
	}
	if action == "settingsConnect" || action == "settingsEnd" || action == "settingsIO" {
		settingsCommand(self, action)
		return
	}
	if strings.HasPrefix(action, "poll:") {
		pollCameraWiFi(action)
		return
	}
	if action == "autowifi" || action == "startwifi" || action == "alternate" {
		if step == "offer" {
			startup = macStartup{wifiStartup: wifiStartup{automatic: action == "autowifi"}}
			request := byte(3)
			if action == "alternate" {
				request = 4
			}
			startCameraWiFi(request)
		}
		return
	}
	if strings.HasPrefix(action, "timeout:") || strings.HasPrefix(action, "retry:") {
		if action == fmt.Sprintf("retry:%d", wait.serial) && step == "retry" {
			read(identity)
		}
		if action == fmt.Sprintf("timeout:%d", wait.serial) {
			if step == "wakeLink" || step == "wakeHandoff" {
				handoffNote("Timed out after 60 s in %s", step)
				if nativeSettings != nil {
					failPair("The X-E5 didn’t finish waking. Switch it on and try again.")
				} else {
					failPair("No Bluetooth wake handoff.")
				}
				return
			}
			if failToolRegistration("registration timed out") {
				return
			}
			if step == "direct" {
				fallbackScan(self, "Direct connection timed out")
				return
			}
			if step == "write"+rafSetting {
				rawBLE.finish(false, "timed out")
				offerLaunch("")
				return
			}
			failPair("Timed out · " + phase + ".")
		}
		return
	}
	switch action {
	case "finishQuit":
		msg(msg(cls("NSApplication"), "sharedApplication"), "replyToApplicationShouldTerminate:", true)
	case "wifiPermission", "wifiCheck":
		checkLocation(self, action == "wifiPermission")
	case "appearance":
		applyAppAppearance()
	case "macImport", "macExport":
		backupPath <- chooseBackupFile(action == "macExport")
	case "choose":
		panel := msg(cls("NSOpenPanel"), "openPanel")
		msg(panel, "setCanChooseDirectories:", true)
		msg(panel, "setCanChooseFiles:", false)
		msg(panel, "setCanCreateDirectories:", true)
		msg(panel, "setAllowsMultipleSelection:", false)
		msg(panel, "setPrompt:", str("Choose destination"))
		path := ""
		if msg(panel, "runModal") == 1 {
			path = text(msg(msg(panel, "URL"), "path"))
		}
		picked <- path
	case "pair":
		if step == "found" {
			step = "connect"
			begin("Connecting to X-E5")
			msg(manager, "connectPeripheral:options:", device, ID(0))
		}
	case "scan", "quickscan":
		interrupted := step == "standbyDelay" || step == "verifyStandby"
		resetRadio()
		if action == "scan" {
			beginWakeLog()
			wakeNote("Manual pairing · remote wake disabled")
		}
		if action == "quickscan" {
			startLookup(true)
			wakeStart()
		}
		if interrupted {
			wakeNote("Previous power check interrupted by new connection · result unknown")
		}
		step = "scan"
		report("Looking for an X-E5 nearby…")
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
	default:
		resetRadio()
	}
}
func changed(_ ID, _ SEL, m ID) {
	if manager != m {
		return
	}
	if measurement != nil {
		startMeasurement(m)
		return
	}
	if step == "verifyStandby" {
		wakeNote("Post-disconnect observer · Bluetooth state %d", msg(m, "state"))
		if msg(m, "state") == 5 {
			wake.scanStarted = true
			if repeatedScan(m) {
				wakeNote("Post-disconnect scan · duplicate reporting enabled")
			} else {
				wakeNote("Duplicate reporting unavailable · ordinary scan")
				msg(m, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
			}
		}
		return
	}
	if nativeSettings != nil {
		switch msg(m, "state") {
		case 2, 3, 4:
			failPair("Check Bluetooth power and Frameport’s Bluetooth permission")
			settingsDropped()
			return
		}
	}
	switch msg(m, "state") {
	case 5:
		if step == "scan" {
			if (setupBLE.quickPhoto || nativeSettings != nil) && wake.target != "" && !wake.requested && setupBLE.directID != "" {
				startWakeScan(m)
				return
			}
			if setupBLE.directID != "" {
				if tryDirect(m) {
					return
				}
				setupBLE.directID = ""
				lookupLog("Remembered X-E5 unavailable")
			}
			if !rediscovery.started.IsZero() && rediscovery.scanning.IsZero() {
				rediscovery.scanning = time.Now()
				rediscovery.report(rediscovery.scanning, "scan requested")
			}
			lookupLog("Scanning for X-E5")
			report("Looking for an X-E5 nearby…")
			msg(m, "scanForPeripheralsWithServices:options:", ID(0), ID(0))
		}
	case 4:
		report("Turn Bluetooth on, then scan again.")
	case 3:
		report("Allow Bluetooth in System Settings → Privacy & Security.")
	case 2:
		report("Bluetooth LE is unavailable.")
	}
}
func discovered(self ID, _ SEL, m, p, adv, rssi ID) {
	if m == manager && measurement != nil {
		recordMeasurement(p, adv, rssi)
		return
	}
	if m == manager && step == "verifyStandby" {
		observeStandby(p, adv, rssi)
		return
	}
	if m != manager || step != "scan" {
		return
	}
	if !rediscovery.scanning.IsZero() && !diagnosticsOff.Load() {
		paired := peripheralID(p) == wake.target
		now := time.Now()
		if rediscovery.record(now, paired, paired && startupUUID(adv) != "") {
			rediscovery.report(now, "scan update")
		}
	}
	if handleWakeAd(m, p, adv, rssi) {
		return
	}
	n := text(msg(adv, "objectForKey:", str("kCBAdvDataLocalName")))
	if n == "" {
		n = text(msg(p, "name"))
	}
	// CoreBluetooth may omit the local name immediately after a handoff.
	knownTool := nativeSettings != nil && nativeSettings.cameraID != "" && nativeSettings.cameraID == peripheralID(p)
	if !xe5Name(n) && !(n == "" && (knownTool || ((wake.requested || wake.direct) && peripheralID(p) == wake.target))) {
		return
	}
	if nativeSettings != nil {
		id := peripheralID(p)
		if !nativeSettings.matchCamera(id) {
			return
		}
	}
	if nativeSettings == nil {
		setBLESignal(int(msg(rssi, "integerValue")))
	}
	rediscovery.report(time.Now(), "camera selected")
	rediscovery = rediscoveryStats{}
	msg(m, "stopScan")
	device = msg(p, "retain")
	if nativeSettings != nil || setupBLE.quickPhoto {
		step = "connect"
		begin("Connecting to X-E5")
		lookupLog("X-E5 discovered · opening Bluetooth link")
		if nativeSettings != nil {
			nativeSettings.stage("Connecting", "X-E5 found. Confirm only matching pairing codes.")
		}
		msg(manager, "connectPeripheral:options:", device, ID(0))
		return
	}
	step = "found"
	update(radio{CanPair: true, Link: link, Message: "Found " + n + " · Choose Connect. Confirm only matching codes."})
}
func connected(self ID, _ SEL, m, p ID) {
	if m == manager && p == device && step == "wakeLink" {
		handoffNote("Startup BLE connected · waiting for expected disconnect")
		step = "wakeHandoff"
		handoffStatus(wake.wakingMessage())
		return
	}
	if m != manager || p != device || (step != "connect" && step != "direct") {
		return
	}
	if step == "direct" {
		id := peripheralID(p)
		if id != setupBLE.directID || (nativeSettings != nil && !nativeSettings.matchCamera(id)) {
			fallbackScan(self, "Direct identifier mismatch")
			return
		}
		lookupLog("Direct connection established")
	}
	if nativeSettings == nil {
		wake.galleryConnected(peripheralID(p))
	}
	if setupBLE.quickPhoto {
		wake.checking = false
		if wake.resumed {
			showOrigin(wake.classify("handoff", 0))
			wakeNote("Explicit wake · startup service matched")
			wakeNote("Wake handoff confirmed · same X-E5 connected for gallery · %.3f s since wake request", time.Since(wake.requestedAt).Seconds())
		}
		wakeNote("Gallery BLE connected · same peripheral %t · after wake %t", peripheralID(p) == wake.target, wake.resumed)
	}
	setupBLE.note("Link established")
	link = "Bluetooth connected"
	if nativeSettings != nil {
		nativeSettings.log("Bluetooth link established · discovering services")
	}
	step = "services"
	begin("Checking Bluetooth services")
	found = map[string]ID{}
	msg(p, "setDelegate:", self)
	msg(p, "discoverServices:", ID(0))
}
func lost(self ID, _ SEL, m, p, e ID) {
	if m != manager || p != device {
		return
	}
	if endingWake {
		finishWake("Link ended during " + step + " · switch reading unavailable")
		return
	}
	if step == "wakeHandoff" || step == "wakeLink" {
		wakeReconnect(self, e)
		return
	}
	if setupBLE.quickPhoto {
		wakeNote("BLE disconnected at %s · %s", step, bluetoothEndReason(e))
		wake.lost = true
	}
	if recoverRegistration("Bluetooth disconnected") {
		return
	}
	if step == "direct" {
		fallbackScan(self, "Direct connection failed")
		return
	}
	if nativeSettings != nil {
		if step == "failed" {
			return
		}
		reason := bluetoothEndReason(e)
		if (e == 0 || transientToolError(text(msg(e, "domain")), int(msg(e, "code")))) && failToolRegistration(reason) {
			return
		}
		wait.advance()
		nativeSettings.log("Bluetooth link lost · " + phase + " · " + reason)
		step = "failed"
		settingsDropped()
		return
	}
	setBLESignal(0)
	link = "Bluetooth disconnected"
	rawBLE.finish(false, "Bluetooth disconnected")
	if step == "ready" {
		showNetwork()
		return
	}
	if step == "failed" {
		radioLock.Lock()
		status.Link = link
		radioLock.Unlock()
		return
	}
	if step != "" {
		wait.advance()
		step = ""
		report("Disconnected · " + phase + ". Restart camera pairing and scan again.")
	}
}
func problem(e ID) bool {
	if e == 0 {
		return false
	}
	if nativeSettings != nil {
		reason := bluetoothEndReason(e)
		if transientToolError(text(msg(e, "domain")), int(msg(e, "code"))) && failToolRegistration(reason) {
			return true
		}
		nativeSettings.log(phase + " · " + reason)
		failPair("Couldn’t communicate with the X-E5. Check Bluetooth pairing and close other camera apps.")
		return true
	}
	failPair(phase + " · " + text(msg(e, "localizedDescription")))
	return true
}
func services(_ ID, _ SEL, p, e ID) {
	if p != device || step != "services" || problem(e) {
		return
	}
	a := msg(p, "services")
	pending = int(msg(a, "count"))
	if pending == 0 {
		failPair("No Bluetooth services found.")
		return
	}
	for i := 0; i < pending; i++ {
		msg(p, "discoverCharacteristics:forService:", ID(0), msg(a, "objectAtIndex:", i))
	}
}
func uuid(c ID) string { return strings.ToUpper(text(msg(msg(c, "UUID"), "UUIDString"))) }
func characteristics(_ ID, _ SEL, p, s, e ID) {
	if p != device || step != "services" || problem(e) {
		return
	}
	a := msg(s, "characteristics")
	for i := 0; i < int(msg(a, "count")); i++ {
		c := msg(a, "objectAtIndex:", i)
		found[uuid(c)] = c
	}
	pending--
	if pending != 0 {
		return
	}
	if setupBLE.quickPhoto {
		wakeNote("Services ready · F90F readable %t", readable(powerKey))
	}
	required := []string{identity, client, ssid, launch}
	if nativeSettings != nil {
		req, state := backupRequest, backupState
		if nativeSettings.stats {
			req, state = vitalRequest, vitalState
		}
		required = []string{identity, client, req, state, fileState, fileResult, fileIndex, blockSize, fileBlock, fileInfo}
	}
	for _, k := range required {
		if found[k] == 0 {
			failPair("Missing camera service " + k[:4])
			return
		}
	}
	write(client, deviceName())
}
func read(k string) {
	step = "read" + k
	switch k {
	case identity:
		wait.attempt++
		begin(fmt.Sprintf("Reading camera identifier · %d of %d", wait.attempt, maxReads))
	case ap:
		begin("Checking camera Wi-Fi status")
	case transfer:
		begin("Checking camera transfer status")
	case ssid:
		begin("Reading camera Wi-Fi name")
	case pass:
		begin("Reading camera Wi-Fi settings")
	default:
		begin("Reading camera information")
	}
	msg(device, "readValueForCharacteristic:", found[k])
}
func afterName() {
	if !identified {
		named = true
		read(identity)
		return
	}
	if found[appInfo] != 0 && msg(found[appInfo], "properties")&8 != 0 {
		write(appInfo, []byte{0x80, 1, 1})
		return
	}
	if nativeSettings != nil {
		nativeSettings.log("App information characteristic unavailable")
	}
	afterAppInfo()
}
func write(k string, b []byte) {
	step = "write" + k
	switch k {
	case client:
		if !identified {
			begin("Registering Frameport · confirm matching codes on the Mac and X-E5")
			schedule("timeout", 55)
		} else {
			begin("Confirming the device name")
		}
	case identity:
		begin("Acknowledging the X-E5 identifier")
	case appInfo:
		begin("Sending connection information")
	case rafSetting:
		begin("Requesting RAW transfer")
	case launch:
		begin(startup.label())
	}
	flags := msg(found[k], "properties")
	if flags&8 == 0 && flags&4 == 0 {
		failPair(phase + " · characteristic is read-only.")
		return
	}
	data := msg(cls("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), len(b))
	if flags&8 == 0 {
		if msg(device, "canSendWriteWithoutResponse") == 0 {
			if k == rafSetting {
				rawBLE.finish(false, "Bluetooth busy")
				offerLaunch("")
				return
			}
			failPair(phase + " · Bluetooth busy.")
			return
		}
		msg(device, "writeValue:forCharacteristic:type:", data, found[k], 1)
		if k == launch {
			launchMode.Store(uint32(b[0]))
		}
		writeDone(k)
		return
	}
	msg(device, "writeValue:forCharacteristic:type:", data, found[k], 0)
	if k == launch {
		launchMode.Store(uint32(b[0]))
	}
}
func readable(k string) bool { return found[k] != 0 && msg(found[k], "properties")&2 != 0 }
func askGallery() {
	list = subscriptions()
	// Register the entire set before the first launch. Optional
	// characteristics that the camera lacks are skipped below.
	setupBLE.note(fmt.Sprintf("Full gallery setup · %d candidates", len(list)))
	subscribeNext()
}
func subscribeNext() {
	for len(list) > 0 {
		k := list[0]
		list = list[1:]
		if found[k] == 0 || msg(found[k], "properties")&0x30 == 0 {
			continue
		}
		step = "notify" + k
		begin(fmt.Sprintf("Registering camera updates · %d", subscribed+1))
		msg(device, "setNotifyValue:forCharacteristic:", true, found[k])
		return
	}
	setupBLE.note(fmt.Sprintf("%d subscriptions ready", subscribed))
	if !readable(ap) && (found[ap] == 0 || msg(found[ap], "properties")&0x30 == 0) {
		failPair("Wi-Fi status is unavailable.")
		return
	}
	if readable(transfer) {
		read(transfer)
		return
	}
	initialAP()
}
func notified(_ ID, _ SEL, p, c, e ID) {
	if nativeSettings != nil && step == "settings" && p == device {
		settingsEvent("notify", c, e)
		return
	}
	if p != device || step != "notify"+uuid(c) {
		return
	}
	if e != 0 && uuid(c) == ap && !readable(ap) {
		problem(e)
		return
	}
	if e != 0 {
		setupBLE.note(fmt.Sprintf("Notification %.4s failed · code %d", uuid(c), msg(e, "code")))
	} else {
		setupBLE.note(fmt.Sprintf("Notification %.4s ready", uuid(c)))
		subscribed++
	}
	subscribeNext()
}
func initialAP() {
	if readable(ap) {
		firstRead = true
		read(ap)
		return
	}
	offerLaunch("")
}

// This runs after subscribing and reading the AP state. Serialize the
// optional RAW write with the same main-queue state machine as the launch.
// AP notifications received during the write only update wifi.state.
func offerLaunch(prefix string) {
	if rawBLE.Pending {
		return
	}
	if rawBLE.Diagnostic == "" {
		var service string
		var props uint64
		if ch := found[rafSetting]; ch != 0 {
			service = uuid(msg(ch, "service"))
			props = uint64(msg(ch, "properties"))
		}
		if payload := rawBLE.begin(service, props, wifi.ready()); payload != nil {
			write(rafSetting, payload)
			return
		}
	}
	wait.advance()
	if wifi.ready() {
		showNetwork()
		return
	}
	launchMode.Store(0)
	step = "offer"
	phase = "Waiting for camera pairing"
	update(radio{RAW: rawBLE, Link: link, CanStart: true, Message: fmt.Sprintf("%s%s · %d subscriptions. Once pairing finishes, start camera Wi-Fi.", prefix, wifi.label(), subscribed)})
}
func showNetwork() {
	if !wifi.ready() {
		return
	}
	wait.advance()
	if step != "ready" {
		if setupBLE.quickPhoto {
			wakeNote("Wi-Fi ready · RAW acknowledged %t · wake handoff confirmed %t", rawBLE.Confirmed, wake.resumed)
		}
		setupBLE.note("Wi-Fi ready")
		if wake.observedID != "" && powerReadable() && !wake.pending {
			wakeNote("Wi-Fi ready · checking F90F in background")
			wake.pending = true
			msg(device, "readValueForCharacteristic:", found[powerKey])
		} else {
			wakeNote("Wi-Fi power check skipped · prior read pending %t · identified %t", wake.pending, identified)
		}
		if identified && network != "" && device != 0 {
			rememberCamera(peripheralID(device))
		}
		startup.recordAt(time.Now(), wifi)
	}
	step = "ready"
	update(radio{RAW: rawBLE, Link: link, StartHistory: startup.history, BluetoothHistory: setupBLE.history, Message: "Camera Wi-Fi is ready.", Network: network, Key: key})
}
func handleAP(b []byte) {
	before := wifi
	wifi.parse(b)
	if before != wifi && step != "ready" {
		setupBLE.note(fmt.Sprintf("AP status %04X valid %t", wifi.state, wifi.valid))
	}
	switch step {
	case "offer":
		if wifi.ready() {
			showNetwork()
		}
	case "read" + ap:
		firstRead = false
		offerLaunch("")
	case "waiting":
		if wifi.ready() {
			showNetwork()
		} else {
			waitingForWiFi()
		}
	case "ready":
		if !wifi.ready() && link == "Bluetooth connected" {
			offerLaunch("")
		}
	}
}
func value(_ ID, _ SEL, p, c, e ID) {
	if nativeSettings != nil && step == "settings" && p == device {
		settingsEvent("read", c, e)
		return
	}
	if p != device {
		return
	}
	k := uuid(c)
	if k == powerKey && (wake.pending || step == "wakeEndRead") {
		wakeRead(c, e)
		return
	}
	if endingWake {
		return
	}
	if k == transfer && step == "read"+transfer {
		initialAP()
		return
	}
	if k == ap {
		if nativeSettings != nil {
			return
		}
		if step == "failed" || step == "" {
			return
		}
		if e != 0 {
			if firstRead {
				firstRead = false
				offerLaunch("Status read failed. ")
			}
			return
		}
		d := msg(c, "value")
		if msg(d, "length") != 2 {
			handleAP(nil)
			return
		}
		var v [2]byte
		msg(d, "getBytes:length:", unsafe.Pointer(&v[0]), 2)
		handleAP(v[:])
		return
	}
	if step != "read"+k {
		return
	}
	if k == "2A25" {
		if nativeSettings != nil && e != 0 && transientToolError(text(msg(e, "domain")), int(msg(e, "code"))) && failToolRegistration(bluetoothEndReason(e)) {
			return
		}
		write(client, deviceName())
		return
	}
	if k == identity && e != 0 && text(msg(e, "domain")) == "CBATTErrorDomain" && msg(e, "code") == 14 {
		retryIdentity()
		return
	}
	if problem(e) {
		return
	}
	d := msg(c, "value")
	n := int(msg(d, "length"))
	if n > 512 || n < 0 {
		failPair("Unexpected Bluetooth response.")
		return
	}
	b := make([]byte, n)
	if n > 0 {
		msg(d, "getBytes:length:", unsafe.Pointer(&b[0]), n)
	}
	switch k {
	case "2A26":
		if nativeSettings != nil {
			firmwareRead(b)
		}
	case identity:
		reply := pairingReply(b)
		if reply == nil {
			retryIdentity()
			return
		}
		write(identity, reply)

	case ssid:
		network = strings.TrimRight(string(b), "\x00")
		if network == "" {
			failPair("No network name received.")
			return
		}
		if found[pass] != 0 {
			read(pass)
		} else {
			askGallery()
		}
	case pass:
		key = strings.TrimRight(string(b), "\x00")
		askGallery()
	}
}
func wrote(_ ID, _ SEL, p, c, e ID) {
	if nativeSettings != nil && step == "settings" && p == device {
		settingsEvent("write", c, e)
		return
	}
	if p != device || step != "write"+uuid(c) {
		return
	}
	k := uuid(c)
	if e != 0 && k == client && !identified && !named && text(msg(e, "domain")) == "CBATTErrorDomain" && msg(e, "code") == 3 {
		read(identity)
		return
	}
	if e != 0 && k == rafSetting {
		rawBLE.finish(false, fmt.Sprintf("Bluetooth error %d", int(msg(e, "code"))))
		offerLaunch("")
		return
	}
	if e != 0 && k == appInfo && nativeSettings == nil {
		afterAppInfo()
		return
	}
	if problem(e) {
		return
	}
	writeDone(k)
}
func writeDone(k string) {
	switch k {
	case client:
		afterName()
	case identity:
		identified = true
		if nativeSettings != nil {
			nativeSettings.log("Camera identifier acknowledged")
		}
		if found["2A25"] != 0 && msg(found["2A25"], "properties")&2 != 0 {
			read("2A25")
		} else {
			write(client, deviceName())
		}
	case appInfo:
		if nativeSettings != nil {
			nativeSettings.log("App information written")
		}
		afterAppInfo()
	case rafSetting:
		rawBLE.finish(msg(found[k], "properties")&8 != 0, "")
		offerLaunch("")
	case launch:
		setupBLE.note(fmt.Sprintf("Wi-Fi request #%d acknowledged · status %04X", startup.attempt, wifi.state))
		if wifi.ready() {
			showNetwork()
			return
		}
		step = "waiting"
		phase = "Waiting for the camera to start Wi-Fi"
		waitingForWiFi()
		schedule("poll", 1)
	}
}
func makeDelegate() ID {
	table := map[string]any{
		"locationManagerDidChangeAuthorization:":                        locationChanged,
		"radioAction:":                                                  command,
		"centralManagerDidUpdateState:":                                 changed,
		"centralManager:didDiscoverPeripheral:advertisementData:RSSI:":  discovered,
		"centralManager:didConnectPeripheral:":                          connected,
		"centralManager:didFailToConnectPeripheral:error:":              lost,
		"centralManager:didDisconnectPeripheral:error:":                 lost,
		"peripheral:didReadRSSI:error:":                                 readSignal,
		"peripheral:didDiscoverServices:":                               services,
		"peripheral:didDiscoverCharacteristicsForService:error:":        characteristics,
		"peripheral:didUpdateValueForCharacteristic:error:":             value,
		"peripheral:didWriteValueForCharacteristic:error:":              wrote,
		"peripheral:didUpdateNotificationStateForCharacteristic:error:": notified,
	}
	var methods []objc.MethodDef
	for s, f := range table {
		methods = append(methods, objc.MethodDef{Cmd: sel(s), Fn: f})
	}
	cl, e := objc.RegisterClass("FrameportDelegate", objc.GetClass("NSObject"), nil, nil, methods)
	if e != nil {
		panic(e)
	}
	return msg(ID(cl), "new")
}
