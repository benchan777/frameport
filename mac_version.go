//go:build darwin || mactest

package main

import (
	_ "embed"
	"strings"
)

//go:embed mac/preferences.js
var macSettingsJS string

//go:embed mac/layout.js
var macLayout string

//go:embed mac/layout.css
var macCSS string

func init() {
	// Keep platform-specific changes out of the Android page.
	replaceBlock := func(start, end, content string) {
		before, rest, found := strings.Cut(page, start)
		_, after, complete := strings.Cut(rest, end)
		if !found || !complete {
			panic("missing Mac UI template section: " + start)
		}
		page = before + content + end + after
	}
	replaceBlock("for(const action of ['Restore','Rename','Delete'])", "row.append(info,controls)", "macBackupActions(item,controls,choose,notice);")
	replaceBlock("$('backupStage').textContent=s.Stage", "$('backupConfirmBox').hidden=!s.Confirm", "macProgress('backup',s);")
	replaceBlock("notice(s.Message+(s.Bytes?", "setTimeout(watch,300)", "macProgress('stats',s);")

	page = strings.NewReplacer(
		"$('note').textContent=r.Message", "$('pairingTip').hidden=!r.SetupFailed;$('note').textContent=r.Message",
		"const running=!$('stop').hidden", "const running=!$('stop').hidden;if(!running&&$('pairingTip'))$('pairingTip').hidden=true",

		"running=on;$('backupClose')", "macUtilityBusy('backup',on);running=on;$('backupClose')",
		"statsRunning=on;", "macUtilityBusy('stats',on);statsRunning=on;",
		"$('backupFolder').onclick=", `$('backups').addEventListener('click',async e=>{
          if(e.target.id!=='importBackup'||running)return
          try{const result=await api('macImport');if(result){resetForm();notice(result);await list()}}catch(err){notice(err.message,true)}
        })
        $('backupFolder').onclick=`,
		"else{$('backupDebug').hidden=s.Stats||!s.Log;$('backupLog').textContent=s.Stats?'':s.Log}", "",
		"$('backupBar').hidden=$('backupConfirmBox').hidden=$('backupStop').hidden=true", "$('backupConfirmBox').hidden=$('backupStop').hidden=true",

		"$('preferences').open&&!usageTimer", "($('preferences').open||window.macStorageVisible)&&!usageTimer",
		"</script></html>", "\n"+macLayout+"\n"+macSettingsJS+"\n</script></html>",
		"@media(max-width:965px){header>.row", "@media(max-width:1020px){header>.row",
		"</style>", `@media(max-width:910px){header{padding-inline:2%;gap:8px}header>.row{gap:6px}header strong{font-size:18px}#settings svg{display:none}}`+macCSS+"</style>",
	).Replace(page)
}
