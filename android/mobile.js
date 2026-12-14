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
 // Keep the document still even when a dialog is too short to scroll.
 const syncScrollLock=()=>document.documentElement.classList.toggle('modal-open',!!document.querySelector('dialog[open]'))
 const dialogObserver=new MutationObserver(syncScrollLock)
 for(const dialog of document.querySelectorAll('dialog'))dialogObserver.observe(dialog,{attributes:true,attributeFilter:['open']})
 syncScrollLock()
 for(const id of ['next','prev']){
  $(id).addEventListener('click',()=>$('gallery').scrollIntoView({block:'start'}))
 }
 new MutationObserver(()=>Native.appearance(document.documentElement.dataset.theme==='dark')).observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']})
 let previous=false
 const update=()=>{
  const active=!$('intervalStop').hidden||!$('stop').hidden||!$('gallery').hidden||$('readStats').disabled||!$('backupWork').hidden
  if(previous!==active){Native.awake(active);previous=active}
 }
 new MutationObserver(update).observe(document.body,{attributes:true,subtree:true,attributeFilter:['disabled','hidden']})
 update()
})

// The native join checks the same preference on every request, including
// retries. The manual settings shortcut stays available with the old method.
let otherWifi=0
function androidSave(){
 return !$('originalWifiRow').hidden&&$('originalWifi').checked
}
function showWifiChoice(){
 const save=androidSave()
 $('speedChoice').hidden=photoSessionActive()||(!save&&otherWifi<1)
 $('fastConnect').hidden=save
 $('speedHint').textContent=save
  ? 'Android Save remembers your X-E5. If the Wi-Fi panel opens, select the camera and stay connected without internet.'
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
 $('chooseWifi').onclick=()=>Native.openWifiSettings()
 const toggle=$('originalWifi')
 if(Native.canSaveWifi?.()){
  $('originalWifiRow').hidden=false
  toggle.checked=!Native.useOriginalWifi()
  toggle.onchange=()=>{Native.chooseOriginalWifi(!toggle.checked);showWifiChoice()}
 }
 $('quickStart').onclick=()=>prepareCamera(androidSave())
 $('fastConnect').onclick=()=>prepareCamera(true)
 const refresh=()=>{
  showWifiChoice()
  if(!document.hidden&&!photoSessionActive())Native.checkWifi?.()
 }
 new MutationObserver(refresh).observe($('stop'),{attributes:true,attributeFilter:['hidden']})
 document.addEventListener('visibilitychange',refresh)
 refresh()
})
