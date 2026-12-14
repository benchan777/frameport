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

// Updates are pushed by the service. Only refresh the elapsed text while visible.
document.addEventListener('DOMContentLoaded',()=>{
 const mode=$('geoAuto'),fixed=$('geoFixed'),seconds=$('geoSeconds'),bg=$('geoBg'),action=$('geoAction')
 let state={},timer
 const send=op=>Native.geo(op,mode.getAttribute('aria-pressed')==='true'?0:Number(seconds.value),bg.checked,!!$('diagnosticLogging')?.checked,$('geoTest').checked)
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
  $('geoMode').textContent=(state.fixed?'Fixed':'Adaptive')+' · '+interval
  $('geoAccuracyLabel').textContent=state.testing?'Last sample':'Last accuracy'
  $('geoAccuracy').textContent=state.testing?(state.landmark||'—'):state.last?'±'+state.accuracy+' m':'—'
  $('geoTime').textContent=state.last?(elapsed<60?elapsed+' s':Math.floor(elapsed/60)+' min')+' ago':'Waiting for first fix'
  $('geoDetail').textContent=state.testing?'Alternating Paris and London · '+interval:state.last?'Every '+interval+' · ±'+state.accuracy+' m · Last sent '+(elapsed<60?elapsed+' s':Math.floor(elapsed/60)+' min')+' ago':'No location sent yet'
 }
 function tick(){
  clearInterval(timer)
  if(state.active&&!document.hidden){age();timer=setInterval(age,1000)}
 }
 function testHint(){
  const test=$('geoTest').checked
  $('geoTestHint').textContent=test?'Test photos will be geotagged in Paris and London. Adaptive uses 30 s in this mode. The X-E5 may keep the last sample after you stop.':'Use sample coordinates instead of your phone’s GPS for one session.'
  if(!state.active&&!state.pending)action.textContent=test?'Start test sharing':'Start sharing'
 }
 $('geoTest').onchange=testHint
 $('geoNext').onclick=$('geoNextPrefs').onclick=()=>send('next')
 window.showGeo=s=>{
  if(s.active||s.pending)$('geoTest').checked=!!s.testing
  else if(state.active||state.pending||s.message!==state.message)$('geoTest').checked=false
  state=s
  $('geoLogs').hidden=!s.report
  $('geoLog').textContent=s.report||''
  choice(!s.fixed)
  if(s.fixed)seconds.value=String(s.fixed)
  bg.checked=s.background
  $('geoBgHelp').textContent=bg.checked?'Keep sharing when the screen locks or you switch apps. Stop from the notification or Frameport.':'Sharing stops when you leave Frameport or lock the screen.'
  bg.disabled=s.pending||s.active&&!s.background
  if(s.active&&s.background)$('geoBgHelp').textContent='Turning this off ends the current session immediately.'
  $('geoHelp').textContent=(s.background?'Sharing continues with the screen locked.':'Keep Frameport visible to share.')+' Stop sharing to import photos or use other camera features.'
  for(const control of [mode,fixed,seconds])control.disabled=s.active||s.pending
  action.disabled=s.pending
  action.textContent=s.pending?'Waiting for permission…':s.active?'Stop sharing':'Start sharing'
  $('geoTest').disabled=s.active||s.pending
  $('geoHeading').textContent=s.testing?'Test locations':'Location sharing'
  $('geoNext').hidden=$('geoNextPrefs').hidden=!(s.active&&s.testing&&s.landmark&&s.message.startsWith('Test ·'))
  if(s.testing)$('geoHelp').textContent='Test coordinates alternate between the Eiffel Tower (Paris) and Big Ben (London). Stop and send a real GPS fix before taking personal photos.'
  testHint()
  $('geoState').textContent=s.message
  $('geoDetail').hidden=!s.active
  $('geoBanner').hidden=!s.active
  $('geoBrief').textContent=s.message
  document.body.classList.toggle('sharing-location',s.active)
  tick()
 }
 $('geoCopy').onclick=()=>{send('copy');$('geoCopy').textContent='Copied';setTimeout(()=>$('geoCopy').textContent='Copy diagnostics',1800)}
 mode.onclick=()=>{choice(true);send('save')}
 fixed.onclick=()=>{choice(false);send('save')}
 seconds.onchange=()=>send('save')
 bg.onchange=()=>send(state.active?'disableBackground':'save')
 action.onclick=()=>send(state.active?'stop':'start')
 $('geoStop').onclick=()=>send('stop')
 document.addEventListener('visibilitychange',tick)
 new MutationObserver(tick).observe($('preferences'),{attributes:true,attributeFilter:['open']})
 if(typeof Native.geo==='function')send('status')
})
