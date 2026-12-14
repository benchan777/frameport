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
let preparing=0,setupToken=0,otherWifi=0
function showWifiChoice(){
 const idle=!photoSessionActive()&&!preparing
 const fast=$('preferFast').checked
 $('speedChoice').hidden=!idle||otherWifi<1
 $('fastConnect').hidden=fast
 $('speedHint').textContent=fast
  ? 'Fast connect will open Wi-Fi settings. Disconnect the current network, leave Wi-Fi on and return to continue.'
  : 'Another Wi-Fi network is connected. For faster imports, use Fast connect to disconnect it, leave Wi-Fi on and return.'
}
function wifiChecked(count){
 otherWifi=count
 showWifiChoice()
}
function prepareCamera(fast){
 if(preparing||photoSessionActive())return
 preparing=++setupToken
 $('quickStart').disabled=$('stepMode').disabled=$('fastConnect').disabled=true
 $('msg').textContent=''
 try{Native.prepareWifi(preparing,fast)}
 catch(e){wifiPrepared(preparing,false)}
}
function wifiPrepared(token,ok){
 if(!preparing||preparing!==token)return
 preparing=0
 $('quickStart').disabled=$('stepMode').disabled=$('fastConnect').disabled=false
 if(photoSessionActive()||document.querySelector('dialog[open]'))return
 if(!ok){
  $('msg').textContent='Couldn’t open Wi-Fi settings. Disconnect the current network in Android, then tap Connect to X-E5.'
  return
 }
 $('speedChoice').hidden=true
 beginConnection(true).catch(fail)
}
document.addEventListener('DOMContentLoaded',()=>{
 const toggle=$('preferFast')
 toggle.checked=Native.preferFast?.()===true
 toggle.onchange=()=>{Native.saveFast(toggle.checked);showWifiChoice()}
 $('quickStart').onclick=()=>prepareCamera(toggle.checked)
 $('fastConnect').onclick=()=>prepareCamera(true)
 const refresh=()=>{
  showWifiChoice()
  if(!document.hidden&&!photoSessionActive()&&!preparing)Native.checkWifi?.()
 }
 new MutationObserver(refresh).observe($('stop'),{attributes:true,attributeFilter:['hidden']})
 document.addEventListener('visibilitychange',refresh)
 refresh()
})
