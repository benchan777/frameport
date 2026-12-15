// Reuse the shared form controls and their handlers in the Android navigation stack.
document.addEventListener('DOMContentLoaded',()=>{
 const d=$('preferences'),home=$('settingsHome'),location=$('locationPrefs'),logs=$('diagnosticPage')
 const bar=$('settingsTitle').parentElement,back=$('closeSettings')
 const icon=name=>{
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
  svg.setAttribute('class','prefIcon')
  svg.setAttribute('aria-hidden','true')
  const use=document.createElementNS(svg.namespaceURI,'use')
  use.setAttribute('href','#pref-'+name)
  svg.append(use)
  return svg
 }
 bar.id='prefBar'
 bar.prepend(back)
 back.replaceChildren(icon('arrow_back'))
 back.setAttribute('aria-label','Back')
 $('appearanceGroup').prepend($('appearanceLabel'),$('themeOptions'))
 $('cameraGroup').append($('connectionPrefs'))
 $('prefsTitle').textContent='Camera connection'
 $('storageGroup').append($('previewSettings'))
 $('previewSettings').classList.add('prefItem')
 $('previewSettings').prepend(icon('thumbnail_bar'))
 $('clearThumbs').textContent='Clear cache'
 $('buildVersion').textContent='Version '+document.querySelector('header strong small').textContent+' · Android'
 $('aboutApp').querySelector('summary').prepend(icon('info'))
 $('wallpaperRow').prepend(icon('palette'))
 $('hapticRow').prepend(icon('vibration'))
 const haptics=$('haptics')
 haptics.checked=Native.hapticsEnabled?.()??true
 haptics.onchange=()=>{
  Native.setHaptics?.(haptics.checked)
  if(haptics.checked)feedback('on')
 }
 for(const [id,name] of [['locationLink','location_on'],['folderLink','folder'],['diagnosticLink','bug_report']]){
  $(id).prepend(icon(name))
  $(id).append(icon('chevron_right'))
 }
 const logging=$('diagnosticLogging').closest('label')
 logging.querySelector('b').textContent='Record diagnostics'
 logging.querySelector('small').textContent='Check for sleep or standby after disconnecting.'
 $('logGroup').append(logging)
 $('wakeGroup').append($('wakeDetails'))
 logs.append($('geoLogs'))
 $('backupDebug').querySelector('summary').textContent='Backup & Restore diagnostics'
 $('cameraLogs').append($('backupDebug'),$('statsDetails'))
 // Discard both in-memory views after a successful opt-out.
 const loggingSwitch=$('diagnosticLogging'),saveLogging=loggingSwitch.onchange
 loggingSwitch.onchange=async()=>{
  await saveLogging()
  if(!loggingSwitch.checked){
   for(const id of ['backupDebug','statsDetails']){
    const item=$(id)
    item.open=false;item.hidden=true
    item.querySelector('pre').textContent=''
   }
  }
 }
 for(const [id,name] of [['originalWifi','wifi'],['restore','link_off'],['autoGallery','photo_library'],['diagnosticLogging','bug_report']]){
  const label=$(id).closest('label')
  label.classList.add('prefItem')
  label.prepend(icon(name))
 }
 $('originalWifiRow').querySelector('small').textContent='Use only camera Wi-Fi for faster transfers.'
 $('autoGallery').closest('label').querySelector('small').textContent='Load previews once connected.'
 $('restore').closest('label').querySelector('small').textContent='Release the separate network on disconnect. Android manages saved networks.'
 location.classList.add('prefPage')
 $('geoTitle').textContent='Update frequency'
 location.prepend(location.querySelector('.geoCard'))
 location.insertBefore(location.querySelector('p'),$('geoTitle'))
 const syncFolder=()=>{
  $('folderName').textContent=$('dest').textContent||'Choose folder'
  $('folderLink').disabled=$('choose').disabled
 }
 new MutationObserver(syncFolder).observe($('dest'),{childList:true,subtree:true})
 new MutationObserver(syncFolder).observe($('choose'),{attributes:true,attributeFilter:['disabled']})
 $('folderLink').onclick=async()=>{
  try{await destination('choose')}catch(e){$('settingsError').textContent=e.message}
 }
 function palette(){
  const colors=Native.accentPalette?.().split(',')
  if(!colors||colors.length!==3)return
  $('wallpaperRow').hidden=false
  $('wallpaper').checked=colors[2]==='true'
  const root=document.documentElement
  root.style.setProperty('--wallLight','#'+colors[0])
  root.style.setProperty('--wallDark','#'+colors[1])
  root.classList.toggle('wallpaper',$('wallpaper').checked)
 }
 $('wallpaper').onchange=()=>{
  const on=$('wallpaper').checked
  Native.wallpaperAccent(on)
  document.documentElement.classList.toggle('wallpaper',on)
 }
 palette()
 document.addEventListener('visibilitychange',()=>{if(!document.hidden)palette()})
 let direct=false,scroll=0,returnTo
 function page(target){
  if(!home.hidden&&target!==home){scroll=d.scrollTop;returnTo=document.activeElement}
  for(const part of [home,location,logs])part.hidden=part!==target
  if(target!==logs)$('wakeDetails').open=false
  $('settingsTitle').textContent=target===location?'Location sharing':target===logs?'Diagnostics':'Settings'
  $('logSummary').textContent=($('diagnosticLogging').checked?'Logging on':'Logging off')+' · Bluetooth interval test'
  const blocked=photoSessionActive()||$('geoSwitch').checked
  $('intervalStart').disabled=blocked
  $('wakeNotice').hidden=!blocked
  $('settingsError').textContent=''
  syncFolder()
  d.scrollTop=target===home?scroll:0
  if(d.open)(target===home&&returnTo?returnTo:back).focus({preventScroll:true})
 }
 const open=window.openSettings
 function show(fromHome){
  direct=fromHome
  scroll=0;returnTo=null
  page(direct?location:home)
  open()
  d.scrollTop=0
  back.focus({preventScroll:true})
 }
 window.openSettings=()=>show(false)
 $('settings').onclick=window.openSettings
 $('geoGear').onclick=()=>show(true)
 $('locationLink').onclick=()=>page(location)
 $('diagnosticLink').onclick=()=>page(logs)
 back.onclick=()=>{if(direct||!home.hidden)d.close();else page(home)}
 d.addEventListener('cancel',e=>{e.preventDefault();back.click()})
 d.addEventListener('close',()=>{$('wakeDetails').open=false})
 page(home)
})
