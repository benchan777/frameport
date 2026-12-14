{
 const run=$('checkBattery'),copy=$('copyBattery'),message=$('batteryMessage'),text=$('batteryText')
 let owner=null,testing=false
 function syncBattery(){
  if(owner!==gallery){
   owner=gallery
   text.textContent=message.textContent=''
   copy.hidden=text.hidden=true
  }
  run.disabled=testing||busy||!gallery||gallery.offline||!total||scanning||openingGallery
 }
 new MutationObserver(syncBattery).observe($('gallery'),{attributes:true,attributeFilter:['hidden']})
 new MutationObserver(syncBattery).observe($('rescan'),{attributes:true,attributeFilter:['disabled']})
 syncBattery()
 run.onclick=async()=>{
  syncBattery()
  if(run.disabled)return
  const session=gallery
  testing=true;run.disabled=true;copy.hidden=text.hidden=true
  message.textContent='Checking the X-E5…'
  try{
   const result=await api('batteryTest')
   if(gallery!==session)return
   text.textContent=result.log
   copy.hidden=text.hidden=false
   message.textContent=result.offline?'Session ended. Copy the log before reconnecting.':result.received?'Check complete. Values are uncalibrated.':'No Wi-Fi readings returned.'
   logs().catch(()=>{})
  }catch(e){if(session===gallery)message.textContent=e.message}
  finally{testing=false;syncBattery()}
 }
 copy.onclick=()=>{
  const selection=getSelection()
  selection.selectAllChildren(text)
  if(document.execCommand('copy')){selection.removeAllRanges();message.textContent='Battery log copied'}
  else message.textContent='Press ⌘C to copy the selected log.'
 }
}
