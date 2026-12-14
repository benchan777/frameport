//go:build android || mobiletest

package main

import (
	_ "embed"
	"strings"
)

//go:embed android/mobile.js
var deviceJS string

//go:embed android/location.html
var locationHTML string

//go:embed android/mobile.css
var deviceCSS string

// Use the same gallery state machine and report renderer on both platforms.
// Android serves no HTTP endpoint. The only transport is the local JNI bridge.
func mobileHTML() string {
	s := settingsHTML(page)
	if darkMode.Load() {
		s = strings.Replace(s, `data-theme="light"`, `data-theme="dark"`, 1)
	}
	start := strings.Index(s, " const response=await fetch(")
	end := strings.Index(s, " if(g&&g===gallery)")
	s = s[:start] + ` const x=await nativeAction({action,index,version,ip:$('ip').value.trim()||'192.168.0.1',...extra})
` + s[end:]
	return androidLabel(strings.NewReplacer(
		`<section id="connectionPrefs"`, locationHTML+`<section id="connectionPrefs"`,
		`<main>`, `<main><section id="geoBanner" hidden>
<div class="geoHero"><svg aria-hidden="true" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2"><circle cx="16" cy="16" r="10"/><path d="M16 1v8m0 14v8M1 16h8m14 0h8"/><circle cx="16" cy="16" r="3" fill="currentColor"/></svg>
<h2 id="geoHeading">Location sharing</h2><div id="geoBrief" role="status"></div></div>
<div class="geoInfo"><div>Update mode<b id="geoMode"></b></div><div><span id="geoAccuracyLabel">Last accuracy</span><b id="geoAccuracy"></b></div><div>Last sent<b id="geoTime"></b></div></div>
<p id="geoHelp"></p><button id="geoNext" hidden>Send next test location</button><button id="geoStop" class="primary">Stop sharing</button></section>`,
		"v.Running||!v.Count", "v.Running||!v.Result",
		"This 60-second test listens without waking the camera.", "This 60-second test listens without waking the camera. Keep Frameport open. You can copy the log even if no reports match.",
		`<h3 id="prefsTitle">Connection</h3>`, `<h3 id="prefsTitle">Connection</h3>
<label id="originalWifiRow" hidden><span><b>Prioritize transfer speed</b><small>Switch exclusively to the camera’s Wi-Fi network for faster photo transfers.</small></span><input type="checkbox" role="switch" class="toggle" id="originalWifi"></label>`,
		`<div id="quickWarning"`, `<div id="speedChoice" class="singleSteps" hidden><span id="speedHint"></span><button id="fastConnect">Fast connect</button></div>
<div id="quickWarning"`,
		`<div id="manualJoin" hidden>`, `<div id="manualJoin" hidden>
<button id="chooseWifi" class="primary">Open Wi-Fi settings</button>`,
		"Choose this network in the Mac Wi-Fi menu, then open the gallery. Stay connected if macOS reports no internet.", "Stay connected if Android reports no internet. If the gallery doesn’t open when you return, tap Open gallery.",
		"<title>", `<meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'"><title>`,
		"</style>", deviceCSS+"</style>",
		"<script>", "<script>\n"+deviceJS+"\n",
		"Disconnect your phone from the camera before pairing.", "Close XApp before pairing.",
		"disconnect any phone using the camera", "close XApp",
		"Restore previous Wi-Fi", "Release camera Wi-Fi",
		"When you disconnect or quit, ask macOS to rejoin the network Frameport switched away from.", "Release the separate camera connection on disconnect. Android manages saved networks.",
		"Frameport will try to restore your Wi-Fi when you disconnect.", "Android manages your usual Wi-Fi after disconnecting.",
		"Your Mac", "Your device", "Checking Mac Wi-Fi", "Checking Wi-Fi",
		"in the Mac Wi-Fi menu", "in Android Wi-Fi settings",
		"Checking your previous Wi-Fi connection…", "Releasing the camera network…",
		"Shift-click to select a range", "Tap the first photo, then hold the last to select a range",
		"tile.onclick=e=>choosePhoto(i,e.shiftKey)", "wireTile(tile,i)",
		"Press ⌘C to copy", "Touch and hold to copy",
		`id="backupFolder">Show in Finder`, `id="backupFolder">Import file`,
		"Show in Finder", "Open folder", " Check the folder in Finder.", "",
		"['Restore','Rename','Delete']", "['Restore','Export','Rename','Delete']",
		"b.onclick=()=>choose(item,action);controls.append(b)", `b.onclick=action==='Export'?async()=>{try{notice(await api('backupExport',0,{id:item.ID}))}catch(e){notice(e.message,true)}}:()=>choose(item,action);controls.append(b)`,
		"$('backupFolder').onclick=()=>api('backupFolder').catch(e=>notice(e.message,true))", `$('backupFolder').onclick=async()=>{try{const msg=await api('backupFolder');await list();notice(msg)}catch(e){notice(e.message,true)}}`,
	).Replace(s))
}
