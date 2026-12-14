
// The meter only reads the local interface. It never pings the X-E5.
let meterTimer, meterExpiry
function stopMeter(){
 clearInterval(meterTimer)
 clearTimeout(meterExpiry)
 $('wifiMeter').hidden=true
 $('wifiDBM').textContent=''
}
function startMeter(g){
 stopMeter()
 let pending=false
 const meter=$('wifiMeter')
 async function sample(){
  if(pending||gallery!==g||g.offline)return
  pending=true
  const start=performance.now()
  const result=await api('wifiSignal').catch(()=>null)
  pending=false
  if(gallery!==g||g.offline)return
  clearTimeout(meterExpiry)
  const d=result?.dbm
  if(!Number.isInteger(d)||d>=0||d<=-127||performance.now()-start>4000){
   meter.hidden=true
   return
  }
  const bars=d>=-55?4:d>=-67?3:d>=-75?2:1
  const quality=['','Weak','Fair','Good','Excellent'][bars]
  meter.querySelectorAll('rect').forEach((bar,i)=>bar.style.opacity=i<bars?'1':'.22')
  $('wifiDBM').textContent=quality+' · −'+Math.abs(d)+' dBm'
  meter.setAttribute('aria-label','Camera Wi-Fi signal, '+quality+', '+d+' dBm')
  meter.title='Camera Wi-Fi · '+(result.details||d+' dBm')
  meter.hidden=false
  meterExpiry=setTimeout(()=>meter.hidden=true,5000)
 }
 sample()
 meterTimer=setInterval(sample,2000)
}
