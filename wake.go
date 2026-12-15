package main

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	startupService = "731893F9-744E-4899-B7E3-174106FF2B82"
	startupRED     = "804DAA8E-FFEB-4AB3-8E75-6EDD7303208D"
	remoteOff      = 0x0100
)

// Manufacturer data includes the company ID in CoreBluetooth, unlike Android.
// Match the previously paired peripheral UUID. Never log the manufacturer
// payload, pairing key, camera UUID, Wi-Fi details or photo identifiers.
// Only the manual standby interval measurement requires switch OFF.
// A gallery wake accepts either switch position on a validated startup record.
func startupMatch(service string, data []byte, target, seen string) (bool, string) {
	valid, sleeping, reason := galleryStartup(service, data, target, seen)
	return valid && !sleeping, reason
}
func galleryStartup(service string, data []byte, target, seen string) (valid, sleeping bool, reason string) {
	if target == "" || target != seen {
		return false, false, "no matching remembered camera"
	}
	marker, pos := byte(2), 7
	if service == startupRED {
		marker, pos = 1, 8
	} else if service != startupService {
		return false, false, "unknown service"
	}
	if len(data) <= pos || u16(data) != 1240 || data[2] != marker {
		return false, false, "unrecognized manufacturer record"
	}
	if data[pos]&1 != 0 {
		return true, true, "physical switch ON"
	}
	return true, false, "physical switch OFF"
}

// Classify the new broadcast independently of the switch position at wake.
func afterRelease(service string, data []byte, target, seen string) (string, bool) {
	valid, sleeping, reason := galleryStartup(service, data, target, seen)
	if !valid {
		return reason, false
	}
	if sleeping {
		return "Sleep observed · physical switch ON", true
	}
	return "Standby observed · physical switch OFF", true
}

type wakeSession struct {
	sleeping                                                     bool
	registrationRetries                                          int
	lastRSSI, lastAd                                             time.Time
	recovered, initialZero                                       bool
	origin                                                       string
	requestedAt, releasedAt                                      time.Time
	scanStarted                                                  bool
	seen                                                         int
	target, observedID                                           string
	checking, requested, resumed, direct, lost, ignored, pending bool
}

// A startup callback (success or error) is insufficient. Wait for a normal
// gallery connection to the same paired peripheral.
func (s *wakeSession) galleryConnected(id string) {
	s.observedID = id
	s.resumed = s.requested && id != "" && id == s.target
}
func (s wakeSession) watchAfterRelease(quitting bool) bool {
	return !quitting && s.observedID != ""
}
func (s wakeSession) fallback() wakeSession {
	return wakeSession{sleeping: s.sleeping, registrationRetries: s.registrationRetries, target: s.target, direct: s.direct, requested: s.requested, requestedAt: s.requestedAt, recovered: s.direct && !s.requested}
}
func (s wakeSession) standbyResult() string {
	if !s.scanStarted {
		return "Bluetooth scan never started"
	}
	if s.seen == 0 {
		return "no advertisements from this X-E5"
	}
	return fmt.Sprintf("%d advertisements from this X-E5 without a valid sleep or standby signal", s.seen)
}
func (s wakeSession) wakingMessage() string {
	if s.sleeping {
		return "Waking your X-E5 from sleep…"
	}
	return "Waking your powered-off X-E5…"
}
func (s wakeSession) canRetryRegistration(id string) bool {
	return s.requested && s.target != "" && id == s.target && s.registrationRetries < 2
}
func (s wakeSession) status(phase, message string) string {
	if s.requested && !s.resumed {
		switch phase {
		case "wakeLink", "wakeHandoff", "scan", "connect":
			return s.wakingMessage()
		}
	}
	return message
}
func wakeError(domain string, code int) string {
	if domain == "CBErrorDomain" && code == 15 {
		return "CBErrorDomain code 15 · Bluetooth encryption timed out"
	}
	return fmt.Sprintf("%s code %d", domain, code)
}

func remoteSwitch(b []byte) (bool, string) {
	if len(b) != 2 {
		return false, fmt.Sprintf("unexpected power state length %d", len(b))
	}
	n := u16(b)
	label := map[uint16]string{0x0100: "remote, switch OFF", 0x0101: "remote, switch ON", 0x0200: "normal, switch OFF", 0x0201: "normal, switch ON"}[n]
	if label == "" {
		label = "unknown"
	}
	return n == remoteOff, fmt.Sprintf("F90F 0x%04X · %s", n, label)
}

var wakeLog struct {
	sync.Mutex
	start time.Time
	lines []string
}

func beginWakeLog() {
	if diagnosticsOff.Load() {
		return
	}
	wakeLog.Lock()
	wakeLog.start = time.Now()
	wakeLog.lines = []string{"Frameport " + appVersion + " · X-E5 · " + standbyPlatform + " gallery Bluetooth"}
	wakeLog.Unlock()
}
func wakeNote(format string, args ...any) {
	if diagnosticsOff.Load() {
		return
	}
	wakeLog.Lock()
	defer wakeLog.Unlock()
	if wakeLog.start.IsZero() {
		return
	}
	if len(wakeLog.lines) >= 160 {
		wakeLog.lines = append(wakeLog.lines[:60], wakeLog.lines[61:]...)
	}
	wakeLog.lines = append(wakeLog.lines, fmt.Sprintf("%8.3fs  ", time.Since(wakeLog.start).Seconds())+fmt.Sprintf(format, args...))
}
func wakeReport() string {
	wakeLog.Lock()
	defer wakeLog.Unlock()
	return strings.Join(wakeLog.lines, "\n")
}

//go:embed standby.js
var standbyJS string

func init() {
	page = strings.NewReplacer(
		"</style>", `#leave:not([hidden])~#statsLaunch,#leave:not([hidden])~#backupLaunch,#setup[hidden]+#wakeDetails{display:none!important}
    @media(max-width:780px){#radioMeters{flex-direction:column;align-items:flex-end;gap:0!important}}@media(max-width:1160px){header>.row{gap:7px}#statsLaunch,#backupLaunch,#settings,#leave{padding:7px 9px}#statsLaunch svg,#backupLaunch svg{display:none}}</style>`,
		`<div id="wifiMeter"`, `<div id="startupOrigin" hidden style="font-size:12px;color:var(--muted)"></div>
  <div id="radioMeters" style="display:flex;gap:10px;justify-content:flex-end;flex-wrap:wrap;font-size:12px;color:var(--muted);font-variant-numeric:tabular-nums">
   <div id="btMeter" hidden style="white-space:nowrap;line-height:16px"><svg aria-hidden="true" width="16" height="12" viewBox="0 0 16 12" fill="currentColor" style="vertical-align:-1px"><rect y="9" width="3" height="3" rx="1"/><rect x="4" y="6" width="3" height="6" rx="1"/><rect x="8" y="3" width="3" height="9" rx="1"/><rect x="12" width="3" height="12" rx="1"/></svg> <span id="btDBM"></span></div>
   <div id="wifiMeter"`,
		`<span id="wifiDBM"></span></div></div>`, `Wi-Fi <span id="wifiDBM"></span></div></div></div>`,
		`const run=++session`, `clearBLE();const run=++session`,
		`ending=true;++session`, `clearBLE();ending=true;++session`,
		`gallery.offline=true;stopMeter()`, `gallery.offline=true;stopMeter();clearBLE()`,
		`startMeter(gallery);`, `startMeter(gallery);updateBLE().catch(()=>{});`,
		`</script></html>`, standbyJS+"\n</script></html>",
	).Replace(page)
	galleryWakeLog = wakeReport
	page = strings.Replace(page, `id="stop">Stop</button>`, `id="stop">Stop</button><button hidden id="copyConnection">Copy Bluetooth log</button>`, 1)
	page = strings.Replace(page, `<section hidden id="gallery">`, `<details id="wakeDetails" style="margin-bottom:18px"><summary>Bluetooth interval test<span id="wakeLabel"> &amp; wake diagnostics</span></summary>
 <div id="intervalPanel" style="margin:12px 0 18px">
 <strong>Standby broadcast interval</strong>
 <p>Leave the paired X-E5 switched off with Connect While Power Off enabled. This 60-second test listens without waking the camera.</p>
 <button id="intervalStart">Measure interval</button> <button id="intervalStop" hidden>Cancel test</button> <button id="intervalCopy" hidden>Copy interval log</button>
 <div id="intervalResult" role="status" style="white-space:pre-line;margin-top:8px"></div></div>
 <button id="copyWake" hidden>Copy diagnostics</button><pre id="wakeText" style="max-height:260px;overflow:auto;white-space:pre-wrap"></pre></details>
 <section hidden id="gallery">`, 1)
	page = strings.Replace(page, "</script></html>", `
async function refreshWake(){
 if(!$('diagnosticLogging').checked)return
 const s=await api('wakeReport')
 $('copyWake').hidden=!s
 $('wakeText').textContent=s||''
}

on('copyWake',async()=>{await api('copyWake');$('copyWake').textContent='Copied';setTimeout(()=>$('copyWake').textContent='Copy diagnostics',1800)})

</script></html>`, 1)
	page = strings.Replace(page, "poll=setInterval(()=>readRadio()", "refreshWake().catch(fail);poll=setInterval(()=>readRadio()", 1)
	page = strings.Replace(page, "const result=await api('stop')", "const result=await api('stop');refreshWake().catch(fail)", 1)

	page = strings.NewReplacer(
		"</style>", `body:has(#diagnosticLogging:not(:checked)) :is(#diag,#joinDebug,#statsDetails,#backupDebug,#transferText,#copyTransfer,#copyWake,#wakeText,#wakeLabel){display:none!important}</style>`,
		"</section>\n<section id=\"previewSettings\">", `<label><span><b>Diagnostics</b><small>Record troubleshooting logs in memory and check for sleep or standby after disconnecting. Enable before connecting. The interval test is always available.</small></span><input type="checkbox" role="switch" class="toggle" id="diagnosticLogging" checked></label>
</section>
<section id="previewSettings">`,
		"async function logs(){", "async function logs(){if(!$('diagnosticLogging').checked)return;",
		"Open Gallery diagnostics below and choose Copy diagnostics.", "Choose Refresh to check the camera again.",
		"Choose Copy diagnostics below to see the Bluetooth result.", "Disconnect and try again.",
	).Replace(page)
}
