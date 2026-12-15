// AppKit owns the Mac windows. Reuse gallery actions and their existing guards.
;(()=>{
 const port=window.webkit?.messageHandlers?.frameportSettings
 if(!port)return
 const send=data=>port.postMessage(JSON.stringify(data))
 const system=matchMedia('(prefers-color-scheme: dark)')
 let theme=document.documentElement.dataset.auto?'auto':document.documentElement.dataset.theme
 function updateTheme(){applyTheme(theme==='auto'?(system.matches?'dark':'light'):theme)}
 system.addEventListener('change',updateTheme)
 updateTheme()
 window.openSettings=$('settings').onclick=()=>send({open:true})
 $('intervalPanel').hidden=true
 $('wakeDetails').querySelector('summary').textContent='Bluetooth wake diagnostics'
 let pane='',working=false,notice='',interval={},timer,query=0
 function render(){
  $('wakeDetails').hidden=!$('diagnosticLogging').checked
  if(!pane)return
  send({pane,theme,working,notice,folder:$('dest').textContent,cache:$('thumbUsage').textContent,
   gallery:$('autoGallery').checked,restore:$('restore').checked,logs:$('diagnosticLogging').checked,
   busy:$('choose').disabled,blocked:photoSessionActive()||$('backups').open||$('stats').open,
   running:!!interval.Running,copy:!!interval.Count,result:(interval.Result||'')+(interval.Running?' · '+interval.Count+' reports':'')})
 }
 for(const id of ['dest','choose','thumbUsage','stop','leave','stats','backups']){
  new MutationObserver(render).observe($(id),{attributes:true,attributeFilter:['disabled','hidden','open'],childList:true})
 }
 async function status(){
  const seq=++query
  clearTimeout(timer)
  if(pane!=='Advanced')return
  try{
   const v=await api('intervalStatus')
   if(seq!==query)return
   interval=v
   if(v.Running)timer=setTimeout(status,1000)
  }catch(e){if(seq===query)notice=e.message}
  render()
 }
 window.macPreferences=async op=>{
  if(['General','Storage','Advanced',''].includes(op)){
   pane=op;window.macStorageVisible=pane==='Storage';notice='';render();status()
   if(pane==='Storage')showThumbUsage()
   return
  }
  if(working||!pane)return
  if(/^(viewLog|copyLog)[0-5]$/.test(op)){
   if(pane!=='Advanced'||!$('diagnosticLogging').checked)return
   const reportIndex=Number(op.slice(-1)),command=op.slice(0,-1)
   const sources=[()=>api('wakeReport'),()=>$('joinLog').textContent,()=>api('macGallery'),
    ()=>api('macPhoto'),()=>$('statsLog').textContent,()=>$('backupLog').textContent]
   working=true;notice='';render()
   let report=''
   try{report=await sources[reportIndex]()||'';if(!report)notice='No log recorded yet for this activity.'}
   catch(e){notice=e.message}
   finally{working=false;render()}
   if(pane==='Advanced'&&report&&$('diagnosticLogging').checked)send({pane,command,reportIndex,report})
   return
  }
  working=true;notice='';render()
  try{
   if(['light','dark','auto'].includes(op)){
    await api('appearance',0,{theme:op});theme=op;updateTheme()
   }else if(['autoGallery','restore','diagnosticLogging'].includes(op)){
    const input=$(op)
    input.checked=!input.checked
    await input.onchange()
    notice=$('settingsError').textContent
    if(op==='diagnosticLogging'){pollDiagnostics();updateConnectionCopy()}
   }else if(op==='choose'&&!$('choose').disabled)await destination('choose')
   else if(op==='show')await api('show')
   else if(op==='clearThumbs'){
    await $('clearThumbs').onclick()
    notice=$('thumbStatus').textContent
   }else if(op==='measure'){
    if(!interval.Running&&photoSessionActive())throw Error('Disconnect the gallery first.')
    ++query;clearTimeout(timer)
    interval=await api(interval.Running?'wakeCancel':'wakeMeasure')
    status()
   }else if(op==='copyInterval'){
    await api('copyInterval');notice='Interval log copied.'
   }
  }catch(e){notice=e.message}
  finally{working=false;render()}
 }
 render()
 send({pane:'ready'})
})()
