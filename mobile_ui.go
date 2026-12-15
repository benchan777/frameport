//go:build android || mobiletest

package main

import (
	_ "embed"
	"strings"
)

//go:embed android/gallery.html
var galleryHTML string

//go:embed android/gallery.css
var galleryCSS string

//go:embed android/gallery.js
var galleryJS string

//go:embed android/mobile.js
var deviceJS string

//go:embed android/settings.html
var mobileSettings string

//go:embed android/settings.css
var settingsCSS string

//go:embed android/settings.js
var settingsJS string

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
		`<section id="connectionPrefs"`, mobileSettings+locationHTML+`<section id="connectionPrefs"`,
		`<main>`, `<main><section id="geoBanner">
<span id="geoSwitchTitle">Location sharing</span><input id="geoSwitch" aria-labelledby="geoSwitchTitle" type="checkbox" role="switch" class="toggle" disabled>
<button id="geoGear" aria-label="Location sharing settings"><svg viewBox="0 0 24 24" width="21" height="21" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M3 6h5m4 0h9M3 12h11m4 0h3M3 18h4m4 0h10"/><circle cx="10" cy="6" r="2"/><circle cx="16" cy="12" r="2"/><circle cx="9" cy="18" r="2"/></svg></button>
<div id="geoBrief" role="status"></div><div id="geoLive" hidden></div>
</section>`,
		`clearBLE();const run=++session`, `window.releaseGeoForGallery?.();clearBLE();const run=++session`,
		`$('intervalStart').disabled=photoSessionActive()`, `$('intervalStart').disabled=photoSessionActive()||$('geoSwitch').checked`,
		"v.Running||!v.Count", "v.Running||!v.Result",
		"This 60-second test listens without waking the camera.", "This 60-second test listens without waking the camera. Keep Frameport open. You can copy the log even if no reports match.",
		`<h3 id="prefsTitle">Connection</h3>`, `<h3 id="prefsTitle">Connection</h3>
<label id="originalWifiRow" hidden><span><b>Prioritize transfer speed</b><small>Switch exclusively to the camera’s Wi-Fi network for faster photo transfers.</small></span><input type="checkbox" role="switch" class="toggle" id="originalWifi"></label>`,
		`<div id="quickWarning" class="singleSteps"></div>`, `<button id="fastConnect" class="singleSteps" hidden>Fast connect</button>
<details id="connectionTips" class="singleSteps"><summary>Wi-Fi connection tips</summary>
<div id="speedChoice" hidden><span id="speedHint"></span></div>
<div id="quickWarning"></div></details>`,
		`<div id="manualJoin" hidden>`, `<div id="manualJoin" hidden>
<button id="chooseWifi" class="primary">Open Wi-Fi settings</button>`,
		"Choose this network in the Mac Wi-Fi menu, then open the gallery. Stay connected if macOS reports no internet.", "Stay connected if Android reports no internet. If the gallery doesn’t open when you return, tap Open gallery.",
		"<title>", `<meta name="viewport" content="width=device-width, initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'"><title>`,
		"</style>", deviceCSS+"\n"+settingsCSS+"\n"+galleryCSS+"</style>",
		"<script>", "<script>\n"+deviceJS+"\n"+settingsJS+"\n"+galleryJS+"\n",
		`<section hidden id="gallery">`, `<section hidden id="gallery">`+galleryHTML,
		`for(const tile of $('grid').children){tile.disabled`, `renderPhotoBar(pending)
 for(const tile of $('grid').children){tile.disabled`,
		"Open Gallery diagnostics below and choose Copy diagnostics.", "Open More options for gallery diagnostics when logging is enabled.",
		"Choose Copy diagnostics below to see the Bluetooth result.", "Check gallery diagnostics in More options if logging is enabled.",
		"Copy diagnostics, then disconnect and reopen the gallery.", "Disconnect from More options and reopen the gallery.",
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
		`if(one){$('autoJoin')`, `setupFailureReported=false;if(one)feedback('tap')
 if(one){$('autoJoin')`,
		`await readRadio()
 }catch(e){fail(e)}`, `await readRadio()
 }catch(e){if(run===session){setupFailed();phase(0,e.message,'failed')};fail(e)}`,
		`showRAW('rawSetup',r.RAW)`, `if(r.SetupFailed)setupFailed();else if(!r.Join?.Stage)setupFailureReported=false
  showRAW('rawSetup',r.RAW)`,
		`function renderJoin(j){`, `function renderJoin(j){
 if(j.Stage==='starting')setupFailureReported=false
 if(j.Stage==='manual'&&!j.Busy)setupFailed()`,
		`openingTried=true;openingGallery=true`, `setupFailureReported=false;openingTried=true;openingGallery=true`,
		`try{enter(await api('connect'))}`, `try{enter(await api('connect'));feedback('success')}`,
		`available(true)
  openError=`, `setupFailed();available(true)
  openError=`,
		`if(shift&&g.anchor`, `feedback('tick')
 if(shift&&g.anchor`,
		`page=Math.floor(i/size);load()`, `if(page!==Math.floor(i/size))feedback('tick')
 page=Math.floor(i/size);load()`,
		`const complete=done===count`, `const complete=done===count
  if(complete)feedback('success');else if(failed&&!cancel)feedback('failure')`,
		`busyUI(false);resetForm();notice(s.Message,s.Failed)`, `if(running&&s.Completed)feedback('success')
    busyUI(false);resetForm();notice(s.Message,s.Failed)`,
		`if(x?.error)throw Error(x.error);return x`, `if(x?.error){
  if(['pair','autowifi','startwifi','alternate'].includes(action)&&!ending)setupFailed()
  throw Error(x.error)
 }
 return x`,
		"Press ⌘C to copy", "Touch and hold to copy",
		"$('backupStage').textContent=s.Stage+' · '+s.Name", "renderDeviceTask('backup',s)",
		"$('backupNote').textContent=s.Message", "",
		"$('backupAmount').textContent=s.Bytes?s.Bytes.toLocaleString()+(s.Total?' / '+s.Total.toLocaleString():'')+' bytes':''", "",
		"notice(s.Message+(s.Bytes?' · '+s.Bytes.toLocaleString()+' B':''))", "renderDeviceTask('stats',s)",
		"statsRunning=on;", "setDeviceBusy('stats',on);statsRunning=on;",
		"running=on;$('backupClose')", "setDeviceBusy('backup',on);running=on;$('backupClose')",
		"else{$('backupDebug').hidden=s.Stats||!s.Log;$('backupLog').textContent=s.Stats?'':s.Log}", "",
		`id="backupFolder">Show in Finder`, `id="backupFolder">Import file`,
		"Show in Finder", "Open folder", " Check the folder in Finder.", "",
		"['Restore','Rename','Delete']", "['Restore','Export','Rename','Delete']",
		"b.onclick=()=>choose(item,action);controls.append(b)", `b.onclick=action==='Export'?async()=>{try{notice(await api('backupExport',0,{id:item.ID}))}catch(e){notice(e.message,true)}}:()=>choose(item,action);controls.append(b)`,
		"$('backupFolder').onclick=()=>api('backupFolder').catch(e=>notice(e.message,true))", `$('backupFolder').onclick=async()=>{try{const msg=await api('backupFolder');await list();notice(msg)}catch(e){notice(e.message,true)}}`,
	).Replace(s))
}
