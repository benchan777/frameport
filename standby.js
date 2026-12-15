let btBusy=false,btExpiry,measureSeq=0
function clearBLE(){
 clearTimeout(btExpiry)
 $('btMeter').hidden=$('startupOrigin').hidden=true
}
async function updateBLE(){
 if(btBusy||document.hidden||ending||(!gallery&&$('stop').hidden)||gallery?.offline)return
 const run=session
 btBusy=true
 try{
  const v=await api('wakeSignal')
  if(run!==session||ending||gallery?.offline)return
  const origin=$('startupOrigin')
  origin.textContent=v.Origin==='already on'?'Camera was already on':v.Origin==='sleep'?'Woke from sleep':v.Origin?'Woke from standby':''
  origin.title=v.Origin==='implicit'?'Inferred from Bluetooth reconnection and remote mode with the switch off.':''
  origin.hidden=!v.Origin
  const d=v.DBM,m=$('btMeter')
  m.hidden=!(Number.isInteger(d)&&d<0&&d>=-127)
  if(m.hidden)return
  const bars=d>=-55?4:d>=-67?3:d>=-80?2:1
  m.querySelectorAll('rect').forEach((b,i)=>b.style.opacity=i<bars?'1':'.2')
  $('btDBM').textContent='Bluetooth −'+Math.abs(d)+' dBm'
  m.title='Bluetooth signal · '+['','Weak','Fair','Good','Excellent'][bars]
  clearTimeout(btExpiry)
  btExpiry=setTimeout(()=>m.hidden=true,8200)
 }finally{btBusy=false}
}
setInterval(()=>updateBLE().catch(()=>{}),1600)
async function refreshIntervals(action='intervalStatus'){
 const seq=++measureSeq
 const v=await api(action)
 if(seq!==measureSeq)return
 $('intervalStart').hidden=v.Running
 $('intervalStart').disabled=photoSessionActive()
 $('intervalStop').hidden=!v.Running
 if(!$('diagnosticLogging').checked){
  clearInterval(diagnosticTimer)
  if(v.Running&&$('wakeDetails').open)diagnosticTimer=setInterval(refreshDiagnostics,1200)
 }
 $('intervalCopy').hidden=v.Running||!v.Count
 $('intervalResult').textContent=v.Result+(v.Running?' · '+v.Count+' reports':'')
}
on('intervalStart',()=>refreshIntervals('wakeMeasure'))
on('intervalStop',()=>refreshIntervals('wakeCancel'))
on('intervalCopy',async()=>{
 await api('copyInterval')
 $('intervalCopy').textContent='Copied'
 setTimeout(()=>$('intervalCopy').textContent='Copy interval log',1800)
})
function refreshDiagnostics(event){
 if(!$('wakeDetails').open||$('setup').hidden||document.hidden)return
 refreshWake().catch(fail)
 if(event||!$('intervalStop').hidden)refreshIntervals().catch(fail)
}
let diagnosticTimer
function pollDiagnostics(){
 clearInterval(diagnosticTimer)
 if(!$('wakeDetails').open)return
 refreshDiagnostics(true)
 if($('diagnosticLogging').checked||!$('intervalStop').hidden)diagnosticTimer=setInterval(refreshDiagnostics,1200)
}
$('diagnosticLogging').addEventListener('change',pollDiagnostics)
$('wakeDetails').ontoggle=pollDiagnostics

// Keep a one-tap snapshot available even when connection setup stalls.
const copyConnection=$('copyConnection')
function updateConnectionCopy(){
 copyConnection.hidden=$('stop').hidden||!$('diagnosticLogging').checked
 if(copyConnection.hidden)copyConnection.textContent='Copy Bluetooth log'
}
new MutationObserver(updateConnectionCopy).observe($('stop'),{attributes:true,attributeFilter:['hidden']})
$('diagnosticLogging').addEventListener('change',updateConnectionCopy)
updateConnectionCopy()
copyConnection.onclick=async()=>{
 const run=session
 copyConnection.disabled=true
 try{
  const ok=await api('copyWake')
  if(run===session)copyConnection.textContent=ok?'Copied':'No log yet'
 }catch{if(run===session)copyConnection.textContent='Try copying again'}
 finally{
  copyConnection.disabled=false
  setTimeout(()=>{if(run===session)copyConnection.textContent='Copy Bluetooth log'},1800)
 }
}
