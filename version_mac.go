//go:build darwin || mactest

package main

import (
	_ "embed"
	"strings"
)

//go:embed signal_mac.js
var signalJS string

func init() {
	appVersion = "0.39.10"
	const state = `<span id="state">Gallery offline</span>`
	page = strings.NewReplacer(
		"@media(max-width:965px){header>.row", "@media(max-width:1020px){header>.row",
		"</style>", `@media(max-width:910px){header{padding-inline:2%;gap:8px}header>.row{gap:6px}header strong{font-size:18px}#settings svg{display:none}}</style>`,
		"0.39</small>", appVersion+"</small>",
		state, `<div style="text-align:right">`+state+`
 <div id="wifiMeter" hidden role="img" style="color:var(--muted);font-size:12px;line-height:16px;font-variant-numeric:tabular-nums;white-space:nowrap">
 <svg aria-hidden="true" width="18" height="13" viewBox="0 0 18 13" style="vertical-align:-1px" fill="currentColor">
 <rect x="0" y="9" width="3" height="4" rx="1"/><rect x="5" y="6" width="3" height="7" rx="1"/><rect x="10" y="3" width="3" height="10" rx="1"/><rect x="15" width="3" height="13" rx="1"/>
 </svg> <span id="wifiDBM"></span></div></div>`,
		"startGallery(x);version=x.version;", "startGallery(x);version=x.version;startMeter(gallery);",
		"gallery.offline=true;", "gallery.offline=true;stopMeter();",
		"clearInterval(heartbeat);gallery=null", "clearInterval(heartbeat);gallery=null;stopMeter()",
		"</script></html>", signalJS+"\n</script></html>",
	).Replace(page)
}
