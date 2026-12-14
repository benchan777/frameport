let nextFrame=0
const pendingFrames=new Map()
function nativeAction(q){
 return new Promise((resolve,reject)=>{
  const id=++nextFrame
  pendingFrames.set(id,{resolve,reject})
  try{Native.request(id,JSON.stringify(q))}
  catch(e){pendingFrames.delete(id);reject(e)}
 })
}
function resolveFrame(id,raw){
 const pending=pendingFrames.get(id)
 if(!pending)return
 pendingFrames.delete(id)
 try{pending.resolve(JSON.parse(raw))}catch(e){pending.reject(e)}
}
function wireTile(tile,i){
 let timer,held=false,start=0
 const clear=()=>{clearTimeout(timer);start=0}
 const selectRange=()=>{
  if(!held&&tile.isConnected&&!tile.disabled){held=true;choosePhoto(i,true)}
 }
 tile.oncontextmenu=e=>e.preventDefault()
 tile.onpointerdown=e=>{
  clear();held=false
  if(!e.isPrimary||e.pointerType==='mouse')return
  start=performance.now()
  timer=setTimeout(selectRange,440)
 }
 tile.onpointercancel=clear
 tile.onpointerup=()=>{
  if(start&&performance.now()-start>=440)selectRange()
  clear()
 }
 tile.onclick=e=>{if(!held)choosePhoto(i,e.shiftKey);held=false}
}
function phoneBack(){
 const modal=document.querySelector('dialog[open]')
 if(!modal)return false
 const close=modal.querySelector('#statsClose,#backupClose,#closeSettings')
 if(close&&!close.disabled)close.click()
 return true
}
document.addEventListener('DOMContentLoaded',()=>{
 for(const id of ['next','prev']){
  $(id).addEventListener('click',()=>$('gallery').scrollIntoView({block:'start'}))
 }
 new MutationObserver(()=>Native.appearance(document.documentElement.dataset.theme==='dark')).observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']})
 let previous=false
 const update=()=>{
  const active=!$('stop').hidden||!$('gallery').hidden||$('readStats').disabled||!$('backupWork').hidden
  if(previous!==active){Native.awake(active);previous=active}
 }
 new MutationObserver(update).observe(document.body,{attributes:true,subtree:true,attributeFilter:['disabled','hidden']})
 update()
})

// Android owns the saved network. Never forget it, turn off Wi-Fi, or
// change the default route for other apps. Only the opt-in path opens Settings.
let otherWifi=0
function showWifiChoice(){
 const idle=!photoSessionActive()
 const fast=$('preferFast').checked
 $('speedChoice').hidden=!idle||otherWifi<1
 $('fastConnect').hidden=fast
 if($('saveWifi').checked){
  $('speedHint').textContent=(fast?'':'Tap Fast connect. ')+'Approve the X-E5 in Android’s Save dialog. If asked, stay connected without internet.'
  return
 }
 $('speedHint').textContent=fast
  ? 'Bluetooth will connect while Wi-Fi settings are open. Disconnect the current network, leave Wi-Fi on and return.'
  : 'For faster imports, tap Fast connect, disconnect your current network and return. Leave Wi-Fi on.'
}
function wifiChecked(count){
 otherWifi=count
 showWifiChoice()
}
function prepareCamera(fast){
 if(photoSessionActive())return
 $('msg').textContent=''
 $('speedChoice').hidden=true
 beginConnection(true,fast).catch(fail)
}
document.addEventListener('DOMContentLoaded',()=>{
 const save=$('saveWifi')
 if(Native.canSaveWifi?.()){
  $('saveWifiRow').hidden=false
  save.checked=Native.useSaveWifi()
  save.onchange=()=>{Native.saveWifiChoice(save.checked);showWifiChoice()}
 }
 const toggle=$('preferFast')
 toggle.checked=Native.preferFast?.()===true
 toggle.onchange=()=>{Native.saveFast(toggle.checked);showWifiChoice()}
 $('quickStart').onclick=()=>prepareCamera(toggle.checked)
 $('fastConnect').onclick=()=>prepareCamera(true)
 const refresh=()=>{
  showWifiChoice()
  if(!document.hidden&&!photoSessionActive())Native.checkWifi?.()
 }
 new MutationObserver(refresh).observe($('stop'),{attributes:true,attributeFilter:['hidden']})
 document.addEventListener('visibilitychange',refresh)
 refresh()
})
