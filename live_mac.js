{
 const start=$('runLive'),copy=$('copyLive'),message=$('liveResult'),text=$('liveText'),panel=$('livePanel')
 const original={}; for(const id of ['quickHeading','connect','alternate'])original[id]=$(id).textContent
 function show(log,hint){
  liveProbe.finished=true
  text.textContent=(liveProbe.trace?liveProbe.trace+'\n\n':'')+log;copy.hidden=text.hidden=false;message.textContent=hint;panel.open=true
 }
 liveProbe={
  active:false,
  trace:'',
  status(r){
   if(!r.LiveLog||r.LiveLog===this.trace)return
   this.trace=r.LiveLog
   text.textContent=this.trace
   text.hidden=copy.hidden=false
   message.textContent=r.Network?'Camera Wi-Fi is ready.':r.CanStart&&launchSent?'Check the camera and retry, or copy the test log.':'Connection log'
  },
  render(running){
   start.disabled=running||ending||openingGallery
   $('beforeGallery').disabled=start.disabled
   if(!this.active)return
   $('quickHeading').textContent='Live-view battery test'
   $('galleryStep').textContent='Read battery information and disconnect'
   $('connect').textContent='Read battery information'
   $('alternate').textContent='Retry remote Wi-Fi'
  },
  reset(){
   if(!this.active)return
   this.active=false
   for(const [id,title] of Object.entries(original))$(id).textContent=title
   if(!this.finished)message.textContent=text.hidden?'Test stopped.':'Test stopped. Connection log retained.'
  },
  async stale(){
   show('No fresh remote launch. Camera Wi-Fi was already active.','End the Wi-Fi session on the X-E5, then try again.')
   await stop()
  },
  async read(){
   openingTried=openingGallery=true;++radioSequence;updateBackupView()
   $('setup').inert=true;phase(2)
   $('joinMessage').textContent=message.textContent='Reading live-view properties… Approve access on the camera if asked.'
   try{
    const x=await api('liveBattery',0,{token:readyEpoch})
    show(x.log,x.battery||(x.found?'Battery data returned. Compare with the camera display.':'No confirmed battery level. Copy the log for review.'))
   }catch(e){show(e.message,'Test interrupted.')}
   finally{
    openingGallery=false
    await stop()
    panel.scrollIntoView({block:'nearest'})
   }
  }
 }
 start.onclick=async()=>{
  if(gallery||ending||openingGallery||!$('stop').hidden||liveProbe.active)return
  $('beforeGallery').checked=false
  liveProbe.active=true;liveProbe.finished=false;liveProbe.trace=''
  text.textContent='';copy.hidden=text.hidden=true
  message.textContent='Follow the connection steps above.'
  $('msg').textContent=''
  await beginConnection(true)
  $('quickHeading').scrollIntoView({block:'nearest'})
 }
 copy.onclick=()=>{
  const selection=getSelection()
  selection.selectAllChildren(text)
  if(document.execCommand('copy')){selection.removeAllRanges();message.textContent='Test log copied'}
  else message.textContent='Press ⌘C to copy the selected log.'
 }
}
