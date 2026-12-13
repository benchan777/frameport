package main

import (
	"github.com/ebitengine/purego/objc"
	"strings"
	"unsafe"
)

// All CoreBluetooth state lives on the main queue. Only radio snapshots leave it.
const (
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
func resetRadio() {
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
	switch text(arg) {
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
			report("Confirm matching codes on the Mac and camera.")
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
	if m != manager || p != device {
		return
	}
	step = "services"
	found = map[string]ID{}
	msg(p, "setDelegate:", self)
	msg(p, "discoverServices:", ID(0))
}
func lost(_ ID, _ SEL, m, p, e ID) {
	if m == manager && p == device && step != "ready" {
		step = ""
		report("Bluetooth disconnected. Select Pairing on the camera and scan again.")
	}
}
func problem(e ID) bool {
	if e == 0 {
		return false
	}
	step = ""
	report("Bluetooth · " + text(msg(e, "localizedDescription")) + " Try pairing again.")
	return true
}
func services(_ ID, _ SEL, p, e ID) {
	if p != device || problem(e) {
		return
	}
	a := msg(p, "services")
	pending = int(msg(a, "count"))
	if pending == 0 {
		report("No Bluetooth services found.")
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
			report("The camera did not expose the expected pairing services. Check Pairing mode.")
			return
		}
	}
	report("Approve the Bluetooth pairing request on both devices.")
	read(identity)
}
func read(k string) { step = "read" + k; msg(device, "readValueForCharacteristic:", found[k]) }
func write(k string, b []byte) {
	step = "write" + k
	data := msg(cls("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), len(b))
	msg(device, "writeValue:forCharacteristic:type:", data, found[k], 0)
}
func askGallery() {
	if found[ap] != 0 && msg(found[ap], "properties")&0x30 != 0 {
		step = "notify"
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
	if problem(e) {
		return
	}
	d := msg(c, "value")
	n := int(msg(d, "length"))
	if n > 512 || n < 0 {
		report("Unexpected Bluetooth response.")
		return
	}
	b := make([]byte, n)
	if n > 0 {
		msg(d, "getBytes:length:", unsafe.Pointer(&b[0]), n)
	}
	switch k {
	case identity:
		if n != 4 {
			report("Camera identification was incomplete. Retry pairing.")
			return
		}
		b[3] |= 0x20
		write(identity, b)
	case ssid:
		network = strings.TrimRight(string(b), "\x00")
		if network == "" {
			report("No network name received. Retry pairing.")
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
	if p != device || step != "write"+uuid(c) || problem(e) {
		return
	}
	switch uuid(c) {
	case identity:
		write(client, []byte("Frameport"))
	case client:
		read(ssid)
	case launch:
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
