//go:build !darwin && !android

package main

import (
	_ "embed"
	"strings"
)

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
