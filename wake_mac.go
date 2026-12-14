//go:build darwin || mactest

package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	startupService = "731893F9-744E-4899-B7E3-174106FF2B82"
	startupRED     = "804DAA8E-FFEB-4AB3-8E75-6EDD7303208D"
	powerControl   = "43070F6C-51E0-4887-86A7-5F762BDA5791"
	remoteOff      = 0x0100
)

// Manufacturer data includes the company ID in CoreBluetooth, unlike Android.
// Match the previously paired peripheral UUID. Never log the manufacturer
// payload, pairing key, camera UUID, Wi-Fi details or photo identifiers.
func startupMatch(service string, data []byte, target, seen string) (bool, string) {
	if target == "" || target != seen {
		return false, "no matching remembered camera"
	}
	marker, pos := byte(2), 7
	if service == startupRED {
		marker, pos = 1, 8
	} else if service != startupService {
		return false, "unknown service"
	}
	if len(data) <= pos || u16(data) != 1240 || data[2] != marker {
		return false, "unrecognized manufacturer record"
	}
	if data[pos]&1 != 0 {
		return false, "physical switch ON"
	}
	return true, "physical switch OFF"
}

type wakeSession struct {
	direct                                        bool // A connection to the remembered peripheral was actually issued.
	target                                        string
	checking, requested, resumed, confirmed, lost bool
	ignored                                       bool
	pending                                       bool   // Never allow an earlier F90F callback to authorize the final write.
	observedID                                    string // Actual gallery peripheral, used only for passive scanning.
}

// A later sample may revoke, but never grant, permission to send PowerOff.
func (s *wakeSession) observePower(off bool) {
	s.confirmed = s.confirmed && off
}

func (s wakeSession) watchAfterRelease(quitting bool) bool {
	return !quitting && s.observedID != ""
}

func (s wakeSession) canEnd(id string, ack bool) bool {
	return !s.pending && ((s.requested && s.resumed) || (!s.requested && s.direct)) && s.confirmed && !s.lost && ack && s.target != "" && s.target == id
}

// A failed initial direct connection may be followed by a remote boot.
// Preserve only the attempted route and target, never previous permission
// to end a session. Require new identity and power reads on the new link.
func (s wakeSession) fallback() wakeSession {
	return wakeSession{target: s.target, direct: s.direct}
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
	wakeLog.Lock()
	wakeLog.start = time.Now()
	wakeLog.lines = []string{"Frameport " + appVersion + " · X-E5 · Mac gallery Bluetooth"}
	wakeLog.Unlock()
}
func wakeNote(format string, args ...any) {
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

func init() {
	galleryWakeLog = wakeReport
	page = strings.Replace(page, `<section hidden id="gallery">`, `<details id="wakeDetails" hidden style="margin-bottom:18px"><summary>Bluetooth wake diagnostics</summary>
 <button id="copyWake">Copy diagnostics</button><pre id="wakeText" style="max-height:260px;overflow:auto;white-space:pre-wrap"></pre></details>
 <section hidden id="gallery">`, 1)
	page = strings.Replace(page, "</script></html>", `
async function refreshWake(){
 const s=await api('wakeReport')
 $('wakeDetails').hidden=!s
 $('wakeText').textContent=s||''
}
$('wakeDetails').ontoggle=()=>{if($('wakeDetails').open)refreshWake().catch(fail)}
on('copyWake',async()=>{await api('copyWake');$('copyWake').textContent='Copied';setTimeout(()=>$('copyWake').textContent='Copy diagnostics',1800)})
setInterval(()=>{if($('wakeDetails').open&&!document.hidden)refreshWake().catch(fail)},1200)
</script></html>`, 1)
	page = strings.Replace(page, "poll=setInterval(()=>readRadio()", "refreshWake().catch(fail);poll=setInterval(()=>readRadio()", 1)
	page = strings.Replace(page, "const result=await api('stop')", "const result=await api('stop');refreshWake().catch(fail)", 1)
}
