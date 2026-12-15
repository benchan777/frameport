// Keep feedback tied to user actions and terminal outcomes, never to rendering.
function feedback(kind){
 if(document.hidden||document.getElementById('haptics')?.checked===false)return
 try{window.Native?.feedback?.(kind)}catch{} // Optional on older bridges.
}
let setupFailureReported=false
function setupFailed(){
 if(!setupFailureReported)feedback('failure')
 setupFailureReported=true
}
document.addEventListener('click',event=>{
 if(event.defaultPrevented)return
 const control=event.target.closest('button,summary')
 if(!control||control.disabled)return
 if(control.matches('summary,#expandStats,#prev,#next'))feedback('tick')
 else if(control.matches('#select,#clear'))feedback('bulk')
 else if(control.matches('#leave,#pair'))feedback('tap')
})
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
 if(!modal||modal.classList.contains("photoSheet"))return galleryBack()
 const close=modal.querySelector('#statsClose,#backupClose,#closeSettings')
 if(close&&!close.disabled)close.click()
 return true
}
document.addEventListener('DOMContentLoaded',()=>{
 // Keep the shared click handlers and dialog associations intact.
 const tools=document.createElement('div')
 tools.id='cameraTools'
 tools.setAttribute('role','group')
 tools.setAttribute('aria-label','Camera tools')
 tools.append($('statsLaunch'),$('backupLaunch'))
 $('geoBanner').after(tools)
 $('backupLaunch').querySelector('svg').innerHTML='<path d="M3 4h18v4H3zM5 8v12h14V8M10 12h4"/>'
 const settings=$('settings')
 settings.setAttribute('aria-label','Settings')
 settings.title='Settings'
 settings.replaceChildren(settings.querySelector('svg'))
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
 $('fastConnect').hidden=save||$('speedChoice').hidden
 $('speedHint').textContent=save
  ? 'Android saves your X-E5. If prompted, select its Wi-Fi and stay connected without internet.'
  : 'For Fast connect, leave Wi-Fi on, disconnect your current network and return.'
}
function wifiChecked(count){
 otherWifi=count
 showWifiChoice()
}
function prepareCamera(fast){
 if(photoSessionActive())return
 $('msg').textContent=''
 $('fastConnect').hidden=$('speedChoice').hidden=true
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

// Updates are pushed by the service. Only refresh the elapsed text while visible.
document.addEventListener('DOMContentLoaded',()=>{
 const mode=$('geoAuto'),fixed=$('geoFixed'),seconds=$('geoSeconds'),action=$('geoAction')
 let state={},timer,requestedSharing=null
 const send=op=>Native.geo(op,mode.getAttribute('aria-pressed')==='true'?0:Number(seconds.value),!!$('diagnosticLogging')?.checked)
 function choice(auto){
  mode.setAttribute('aria-pressed',String(auto))
  fixed.setAttribute('aria-pressed',String(!auto))
  $('geoPicker').hidden=auto
  $('geoExplain').hidden=!auto
 }
 function age(){
  if(!state.active)return
  const elapsed=Math.max(0,Math.floor((Date.now()-state.last)/1000))
  const interval=state.interval>=60?(state.interval/60)+' min':state.interval+' s'
  const detail=state.last?'Sent '+(elapsed<60?elapsed+' s':Math.floor(elapsed/60)+' min')+' ago · ±'+state.accuracy+' m · Every '+interval:'No location sent yet'
  $('geoDetail').textContent=$('geoLive').textContent=detail
 }
 function tick(){
  clearInterval(timer)
  if(state.active&&!document.hidden){age();if(state.last)timer=setInterval(age,1000)}
 }
 const toggle=$('geoSwitch')
 const startGeo=()=>{
  if(state.active||state.pending)return
  if(photoSessionActive()||$('stats').open||$('backups').open){
   Native.geo('busy',0,false)
   return
  }
  requestedSharing=true
  send('start')
 }
 window.releaseGeoForGallery=()=>send('gallery')
 const stopGeo=()=>{requestedSharing=false;send('stop')}
 toggle.onchange=()=>toggle.checked?startGeo():stopGeo()
 window.showGeo=s=>{
  if(requestedSharing!==null&&!s.pending){
   if(!!s.active===requestedSharing&&!!state.active!==requestedSharing)feedback(s.active?'on':'off')
   requestedSharing=null
  }
  state=s
  $('geoLogs').hidden=!s.report
  $('geoLog').textContent=s.report||''
  choice(!s.fixed)
  if(s.fixed)seconds.value=String(s.fixed)
  for(const control of [mode,fixed,seconds])control.disabled=s.active||s.pending
  action.disabled=s.pending
  action.textContent=s.pending?'Waiting for permission…':s.active?'Stop sharing':'Start sharing'
  toggle.checked=s.active
  toggle.disabled=s.pending
  const label=s.fixed?seconds.selectedOptions[0].textContent:'Adaptive'
  const summary='Off · '+label
  $('locationSummary').textContent=s.active?s.message:summary
  $('geoState').textContent=s.message
  $('geoDetail').hidden=$('geoLive').hidden=!s.active
  $('geoBrief').textContent=s.pending?'Waiting for permission…':s.active?s.message+' · '+label:
   (['Off','Sharing stopped','Sharing stopped for gallery'].includes(s.message)?summary:s.message)
  document.body.classList.toggle('sharing-location',s.active)
  tick()
 }
 $('geoCopy').onclick=()=>{send('copy');$('geoCopy').textContent='Copied';setTimeout(()=>$('geoCopy').textContent='Copy diagnostics',1800)}
 mode.onclick=()=>{choice(true);send('save')}
 fixed.onclick=()=>{choice(false);send('save')}
 seconds.onchange=()=>send('save')
 action.onclick=()=>state.active?stopGeo():startGeo()
 document.addEventListener('visibilitychange',tick)
 new MutationObserver(tick).observe($('preferences'),{attributes:true,attributeFilter:['open']})
 if(typeof Native.geo==='function')send('status')
})

// Both Bluetooth tools use the same stage and byte counters. Keep cancellation
// and the final restore decision under the existing session handlers.
document.addEventListener('DOMContentLoaded',()=>{
 const work=document.createElement('section')
 work.id='statsWork'
 work.innerHTML='<b id="statsStage"></b><p id="statsNote" role="status"></p><progress id="statsBar" max="1" aria-label="Camera stats transfer"></progress><div id="statsAmount"></div>'
 work.append($('statsStop'))
 $('statsMessage').before(work)
 $('backupManage').before($('backupNotice'))
 for(const key of ['backup','stats']){
  const panel=$(key+'Work')
  panel.classList.add('deviceWork')
  const badge=document.createElement('div')
  badge.className='deviceBadge'
  badge.innerHTML='<svg aria-hidden="true" viewBox="0 0 24 24"><path d="m6 6 12 12-6 5V1l6 5L6 18"/></svg>'
  panel.prepend(badge)
  $(key+'Stop').textContent='Cancel'
  $(key+'Stage').setAttribute('role','status')
 }
})
function setDeviceBusy(key,on){
 const modal=$(key==='backup'?'backups':'stats')
 if(on!==modal.hasAttribute('data-working')){
  modal.scrollTop=0
  modal.toggleAttribute('data-working',on)
  if(on)renderDeviceTask(key,{Stage:'Connecting'})
 }
}
function renderDeviceTask(key,s){
 const connecting=s.Stage==='Connecting',bar=$(key+'Bar')
 if(key==='stats'&&$('statsMessage').dataset.error!=='true')$('statsMessage').textContent=''
 const update=(id,text)=>{if($(id).textContent!==text)$(id).textContent=text}
 $(key+'Work').toggleAttribute('data-connecting',connecting)
 update(key+'Stage',connecting?'Connecting to X-E5':s.Stage+(s.Confirm&&s.Name?' · '+s.Name:''))
 update(key+'Note',connecting&&(!s.Message||s.Message.startsWith('Looking for'))?
  'Keep your camera nearby. Only confirm pairing codes if they match.':s.Message||'')
 const bytes=s.Bytes||0
 // The compressed download has no known length. Only uploads supply a total.
 update(key+'Amount',s.Total?Math.floor(100*bytes/s.Total)+'% · '+bytes.toLocaleString()+' / '+s.Total.toLocaleString()+' bytes':
  bytes?bytes.toLocaleString()+' bytes received':'')
 if(s.Total)bar.value=bytes/s.Total
 else bar.removeAttribute('value')
 bar.hidden=!!s.Confirm
}

// Keep the original idle labels, including the automatic-gallery preference.
function phoneSteps(n,detail,state){
 const map=$('roadmap')
 map.classList.toggle('running',n>=0)
 const completed=['Bluetooth connected','Camera Wi-Fi connected']
 const active=['Connecting over Bluetooth','Joining camera Wi-Fi','Opening gallery']
 const waiting=['Check Bluetooth','Join camera Wi-Fi','Open gallery']
 const failed=['Bluetooth connection failed','Check camera Wi-Fi','Couldn’t open gallery']
 Array.from(map.children).forEach((row,i)=>{
  let copy=row.querySelector('.stepCopy')
  if(!copy){
   copy=document.createElement('span')
   copy.className='stepCopy'
   const original=document.createElement('span')
   original.append(row.lastChild)
   const title=document.createElement('span'), status=document.createElement('small')
   status.setAttribute('role','status')
   copy.append(original,title,status)
   row.append(copy)
  }
  const [original,title,status]=copy.children
  const current=i===n
  const label=i<n?completed[i]:current?(state==='failed'?failed:state==='wait'?waiting:active)[i]:''
  original.hidden=!!label
  if(title.textContent!==label)title.textContent=label
  const message=current?(i===2&&state==='failed'?'Check the camera, then try Open gallery again.':detail||''):''
  if(status.textContent!==message)status.textContent=message
  if(current)row.setAttribute('aria-current','step')
  else row.removeAttribute('aria-current')
  row.dataset.mode=current?state:''
 })
}
