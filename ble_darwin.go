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
	ssid     = "BF6DC9CF-3606-4EC9-A4C8-D77576E93EA4"
	pass     = "E809256A-915C-4967-92E8-53B7D4CAD213"
	ap       = "A68E3F66-0FCC-4395-8D4C-AA980B5877FA"
	launch   = "600655E6-3637-42F1-8FB2-44EFC5C63B13"
)

var manager, device ID
var found map[string]ID
var pending int
var network, key string
var step string

func report(s string) { update(radio{Message: s}) }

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
func failPair(reason string) {
	wait.advance()
	step = "failed"
	report(reason + " Choose Stop and restart pairing.")
}
func resetRadio() {
	wait.advance()
	wait.attempt = 0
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
			msg(manager, "cancelPeripheralConnection:options:", device, ID(0))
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
func command(self ID, _ SEL, arg ID) {
	action := text(arg)
	if strings.HasPrefix(action, "timeout:") || strings.HasPrefix(action, "retry:") {
		if action == fmt.Sprintf("retry:%d", wait.serial) && step == "retry" {
			read(identity)
		}
		if action == fmt.Sprintf("timeout:%d", wait.serial) {
			failPair("Timed out · " + phase + ".")
		}
		return
	}
	switch action {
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
	case "scan":
		resetRadio()
		step = "scan"
		report("Looking for an X-E5 in pairing mode…")
		manager = msg(msg(cls("CBCentralManager"), "alloc"), "initWithDelegate:queue:", self, ID(0))
	default:
		resetRadio()
	}
}
func changed(_ ID, _ SEL, m ID) {
	if manager != m {
		return
	}
	switch msg(m, "state") {
	case 5:
		if step == "scan" {
			report("Looking for an X-E5 in pairing mode…")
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
	if m != manager || step != "scan" {
		return
	}
	n := text(msg(adv, "objectForKey:", str("kCBAdvDataLocalName")))
	if n == "" {
		n = text(msg(p, "name"))
	}
	if !strings.Contains(strings.ToUpper(strings.ReplaceAll(n, "-", "")), "XE5") {
		return
	}
	msg(m, "stopScan")
	device = msg(p, "retain")
	step = "found"
	report("Found " + n + " · Choose Pair and check the codes.")
}
func connected(self ID, _ SEL, m, p ID) {
	if m != manager || p != device || step != "connect" {
		return
	}
	step = "services"
	begin("Checking Bluetooth services")
	found = map[string]ID{}
	msg(p, "setDelegate:", self)
	msg(p, "discoverServices:", ID(0))
}
func lost(_ ID, _ SEL, m, p, e ID) {
	if m == manager && p == device && step != "ready" && step != "failed" {
		wait.advance()
		step = ""
		report("Disconnected · " + phase + ". Restart camera pairing and scan again.")
	}
}
func problem(e ID) bool {
	if e == 0 {
		return false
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
	for _, k := range []string{identity, client, ssid, launch} {
		if found[k] == 0 {
			failPair("The camera did not expose the expected pairing services.")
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
	read(ssid)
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
	case launch:
		begin("Requesting the camera gallery")
	}
	flags := msg(found[k], "properties")
	if flags&8 == 0 && flags&4 == 0 {
		failPair(phase + " · characteristic is read-only.")
		return
	}
	data := msg(cls("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), len(b))
	if flags&8 == 0 {
		if msg(device, "canSendWriteWithoutResponse") == 0 {
			failPair(phase + " · Bluetooth busy.")
			return
		}
		msg(device, "writeValue:forCharacteristic:type:", data, found[k], 1)
		writeDone(k)
		return
	}
	msg(device, "writeValue:forCharacteristic:type:", data, found[k], 0)
}
func askGallery() {
	if found[ap] != 0 && msg(found[ap], "properties")&0x30 != 0 {
		step = "notify"
		begin("Subscribing to camera Wi-Fi status")
		msg(device, "setNotifyValue:forCharacteristic:", true, found[ap])
		return
	}
	write(launch, []byte{3, 0})
}
func notified(_ ID, _ SEL, p, c, e ID) {
	if p == device && step == "notify" && uuid(c) == ap && !problem(e) {
		write(launch, []byte{3, 0})
	}
}
func value(_ ID, _ SEL, p, c, e ID) {
	if p != device {
		return
	}
	k := uuid(c)
	if step != "read"+k {
		return
	}
	if k == "2A25" {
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
	if p != device || step != "write"+uuid(c) {
		return
	}
	k := uuid(c)
	if e != 0 && k == client && !identified && !named && text(msg(e, "domain")) == "CBATTErrorDomain" && msg(e, "code") == 3 {
		read(identity)
		return
	}
	if e != 0 && k == appInfo {
		read(ssid)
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
		if found["2A25"] != 0 && msg(found["2A25"], "properties")&2 != 0 {
			read("2A25")
		} else {
			write(client, deviceName())
		}
	case appInfo:
		read(ssid)
	case launch:
		wait.advance()
		step = "ready"
		update(radio{"Join this camera network in the Mac Wi-Fi menu, then open the gallery.", network, key})
	}
}
func makeDelegate() ID {
	table := map[string]any{
		"applicationShouldTerminateAfterLastWindowClosed:": func(ID, SEL, ID) bool { return true },
		"radioAction:":                  command,
		"centralManagerDidUpdateState:": changed,
		"centralManager:didDiscoverPeripheral:advertisementData:RSSI:":  discovered,
		"centralManager:didConnectPeripheral:":                          connected,
		"centralManager:didFailToConnectPeripheral:error:":              lost,
		"centralManager:didDisconnectPeripheral:error:":                 lost,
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
