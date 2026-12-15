// Mac-only additions to the shared gallery. Keep the original action handlers.
function macProgress(key,s){
 const bar=$(key+'Bar'),amount=$(key+'Amount'), bytes=s.Bytes||0
 const connecting=s.Stage==='Connecting'
 $(key+'Stage').textContent=connecting?'Connecting to X-E5…':s.Stage+(s.Name&&key==='backup'?' · '+s.Name:'')
 $(key+'Note').textContent=s.Message||''
 $(key+'Link').textContent=connecting?'Bluetooth · Connecting':s.Confirm?'Bluetooth · Awaiting confirmation':'Bluetooth · Connected'
 if(s.Total>0){
  bar.value=Math.min(bytes/s.Total,1)
  amount.textContent=Math.floor(bar.value*100)+'% · '+bytes.toLocaleString()+' / '+s.Total.toLocaleString()+' bytes sent'
 }else{
  bar.removeAttribute('value')
  amount.textContent=bytes?bytes.toLocaleString()+' bytes received':''
 }
 bar.hidden=!!s.Confirm
}
function macUtilityBusy(key,on){
 const modal=$(key==='backup'?'backups':'stats')
 if(on&&!modal.hasAttribute('data-working')){
  modal.scrollTop=0
  macProgress(key,{Stage:'Connecting'})
 }
 modal.toggleAttribute('data-working',on)
}
function macBackupActions(item,controls,choose,notice){
 const restore=document.createElement('button')
 restore.textContent='Restore'
 restore.setAttribute('aria-label','Restore '+item.Name)
 restore.disabled=!!item.Unverified
 restore.onclick=()=>choose(item,'Restore')
 const menu=document.createElement('select')
 menu.setAttribute('aria-label','More actions for '+item.Name)
 menu.title='Rename, export or delete'
 menu.add(new Option('•••','',true,true))
 menu.options[0].disabled=true
 for(const action of ['Rename','Export…','Delete…'])menu.add(new Option(action,action.replace('…','')))
 menu.onchange=async()=>{
  const action=menu.value
  menu.selectedIndex=0
  if(action!=='Export'){choose(item,action);return}
  try{notice(await api('macExport',0,{id:item.ID}))}catch(e){notice(e.message,true)}
 }
 controls.append(restore,menu)
}
;(()=>{
 const settings=$('settings')
 settings.removeAttribute('aria-controls')
 settings.title='Settings (⌘,)'
 settings.setAttribute('aria-label','Settings')
 const tools=document.createElement('div')
 tools.id='cameraTools'
 tools.append($('statsLaunch'),$('backupLaunch'))
 $('intro').after(tools)
 $('quickStart').parentElement.classList.add('macConnect')
 const tips=document.createElement('details')
 tips.id='connectionTips'
 tips.innerHTML='<summary>Connection tips</summary><p><b>Bluetooth</b> · For first pairing, turn on the X-E5, hold its Bluetooth button and choose Pairing. Confirm matching codes on both devices. Disconnect XApp first.</p><p><b>Wi-Fi</b> · If your Mac stays on another network, use Join manually and choose the camera network. Stay connected if macOS reports no internet.</p><p><b>RAW photos</b> · Frameport requests RAF transfer over Bluetooth before starting Wi-Fi.</p><p><b>Troubleshooting</b> · Keep the camera nearby, close camera menus and check Bluetooth access in System Settings → Privacy &amp; Security.</p>'
 $('setup').querySelector(':scope > p').remove()
 $('note').insertAdjacentHTML('afterend','<p hidden id="pairingTip">Close XApp and any camera menus. For first pairing, turn on the X-E5 and hold its Bluetooth button to choose Pairing.</p>')
 tools.after(tips)
 tips.querySelector('p').after($('quickWarning'))
 $('statsMessage').insertAdjacentHTML('beforebegin','<section id="statsWork"><b id="statsStage"></b><p id="statsNote" role="status"></p><progress id="statsBar" max="1" aria-label="Camera stats transfer"></progress><div id="statsAmount"></div></section>')
 for(const key of ['stats','backup']){
  const work=$(key+'Work'),stop=$(key+'Stop')
  work.insertAdjacentHTML('afterbegin','<small id="'+key+'Link" class="macLink"></small>')
  stop.textContent='Cancel'
  work.append(stop)
 }
 $('backupFolder').insertAdjacentHTML('beforebegin','<button id="importBackup" class="link">Import…</button>')
})()
