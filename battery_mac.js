{
 const icon=$('batteryGallery'),hint=$('batteryHint'),cells=icon.querySelectorAll('g rect')
 let sequence=0
 showBattery=r=>{
  if(!r){
   sequence=0;icon.hidden=true;hint.textContent=''
   icon.removeAttribute('aria-label')
   return
  }
  if(!Number.isInteger(r.Bars)||r.Bars<1||r.Bars>5||r.Sequence<=sequence)return
  sequence=r.Sequence
  cells.forEach((cell,i)=>cell.setAttribute('opacity',i<r.Bars?'1':'.15'))
  const source=r.Source==='Before gallery'||r.Source==='Session open'?'Connected':'Updated'
  hint.textContent='X-E5 battery · '+r.Bars+'/5 bars · '+source+' '+r.Time
  icon.setAttribute('aria-label',hint.textContent)
  icon.hidden=false
 }
}
