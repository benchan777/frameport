// Reuse the gallery controller's buttons so selection, radio and transfer
// operations have one source of truth across the two Android layouts.
function galleryBack(){
 const sheet=document.querySelector('.photoSheet[open]')
 if(sheet){
  if(sheet.id==='importSheet'){
   if(!busy)$('dismissImport').click()
  }else sheet.close()
  return true
 }
 if(gallery&&!busy&&selected.size){$('clear').click();return true}
 return false
}
function renderPhotoBar(pending){
 if(!gallery||!$('photoBar'))return
 const active=selected.size>0
 $('gallery').classList.toggle('selecting',active)
 const count=active?selected.size+' selected':''
 if($('selectionCount').textContent!==count)$('selectionCount').textContent=count
 $('rangeHint').classList.toggle('quiet',!pending)
 $('photoPages').hidden=total<=size
 $('pages').textContent=total?(page+1)+' / '+Math.ceil(total/size):''
 $('count').textContent=total?total+(total===1?' item':' items'):'Camera gallery'
 $('select').disabled=busy||!total||!!gallery.offline||!$('grid').querySelector('[data-ok=yes]')
 $('photoMore').disabled=busy
 $('save').setAttribute('aria-label','Import '+selected.size+' selected')
}
document.addEventListener('DOMContentLoaded',()=>{
 const g=$('gallery'),bar=$('photoBar'),more=$('photoMore'),options=$('photoOptions')
 const scanNotice=()=>$('scanbar').classList.toggle('notice',!!gallery?.offline||$('scanning').textContent.startsWith('Scan paused'))
 new MutationObserver(scanNotice).observe($('scanning'),{childList:true})
 const paths={
  clear:'M6 6l12 12M18 6L6 18',rescan:'M20 5v6h-6M20 11a8 8 0 1 0-1 5',
  prev:'M15 6l-6 6 6 6',next:'M9 6l6 6-6 6',photoMore:'M12 5v.2M12 12v.2M12 19v.2',
  photoBT:'M6 6l12 12-6 4V2l6 4L6 18',photoWifi:'M2 8q10-8 20 0M5 12q7-6 14 0M8 16q4-4 8 0M12 20h.1',
  photoFolder:'M3 5h7l2 2h9v12H3Z',dateChip:'M4 6h16v15H4ZM8 3v5M16 3v5M4 11h16',
  up:'M6 15l6-6 6 6',down:'M6 9l6 6 6-6'
 }
 function icon(key){
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
  svg.setAttribute('viewBox','0 0 24 24')
  svg.setAttribute('aria-hidden','true')
  const path=document.createElementNS(svg.namespaceURI,'path')
  path.setAttribute('d',paths[key]);svg.append(path)
  return svg
 }
 for(const id of ['prev','next','rescan','clear','photoMore']){
  const button=$(id)
  if(id!=='photoMore')button.setAttribute('aria-label',id==='clear'?'Clear selection':button.textContent)
  button.replaceChildren(icon(id))
 }
 bar.prepend($('clear'))
 more.before($('select'),$('rescan'))
 $('dateChip').append(icon('dateChip'),$('shootingDate'),icon('down'))
 $('photoFilters').prepend($('count'))
 $('photoPages').append($('prev'),$('pages'),$('next'))
 $('photoFolder').prepend(icon('photoFolder'))
 $('photoFolder').append(icon('up'))
 $('photoDock').append($('save'))
 $('cameraSheet').querySelector('button').before($('rawGallery'))
 $('logSheet').append($('diag'))
 $('importSheet').append($('importPanel'))
 const folder=()=>{
  const path=$('dest').textContent.trim()
  $('photoFolderName').textContent=path.split('/').filter(Boolean).pop()||'Save folder'
  $('photoFolder').setAttribute('aria-label','Save location · '+path)
  $('folderPath').textContent=path
 }
 new MutationObserver(folder).observe($('dest'),{childList:true,subtree:true,characterData:true})
 folder()
 for(const id of ['photoBT','photoWifi'])$(id).append(icon(id),document.createElement('span'))
 function signals(){
  if(g.hidden)return
  const state=$('state').textContent.replace(' · Gallery connected',' connected')
  $('photoState').textContent=state
  $('photoStatus').classList.toggle('offline',!!gallery?.offline||/offline|disconnect/i.test(state))
  const details=[state]
  if(!$('startupOrigin').hidden)details.push($('startupOrigin').textContent)
  for(const [source,id,name] of [['bt','photoBT','Bluetooth'],['wifi','photoWifi','Wi-Fi']]){
   const meter=$(source+'Meter'),value=$(source+'DBM').textContent.match(/[−-]\d+ dBm/)?.[0]
   $(id).hidden=meter.hidden||!value
   if($(id).hidden)continue
   $(id).lastChild.textContent=value
   details.push(name+' '+value)
  }
  $('photoStatus').setAttribute('aria-label',details.join(', ')+'. Connection details')
  $('radioDetail').textContent=details.join('\n')
 }
 new MutationObserver(signals).observe($('cameraLink'),{subtree:true,childList:true,attributes:true,attributeFilter:['hidden']})
 new MutationObserver(()=>{signals();if(!g.hidden)window.scrollTo(0,0)}).observe(g,{attributes:true,attributeFilter:['hidden']})
 for(const sheet of document.querySelectorAll('.photoSheet')){
  sheet.oncancel=e=>{e.preventDefault();galleryBack()}
  if(sheet.id==='importSheet')continue
  const close=document.createElement('button')
  close.textContent='Close';close.className='closePhotoSheet'
  sheet.append(close)
  sheet.onclick=e=>{
   const b=e.target.closest('button')
   if(!b){
    if(e.target===sheet){
     const r=sheet.getBoundingClientRect()
     if(e.clientY<r.top||e.clientX<r.left||e.clientX>r.right)sheet.close()
    }
    return
   }
   if(!sheet.contains(b)||(!b.dataset.action&&b!==close))return
   sheet.close()
   const action=b.dataset.action
   if(action==='logs'){$('logSheet').showModal();$('diag').open=true}
   else if(action==='folder')$('folderSheet').showModal()
   else if(action)$(action).click()
  }
 }
 $('logSheet').onclose=()=>{$('diag').open=false}
 more.onclick=()=>{
  options.querySelector('[data-action=select]').hidden=!!selected.size||$('select').disabled
  options.querySelector('[data-action=logs]').hidden=!$('diagnosticLogging').checked
  options.showModal()
 }
 $('photoFolder').onclick=()=>$('folderSheet').showModal()
 $('photoStatus').onclick=()=>$('cameraSheet').showModal()
 const panel=$('importPanel'),sheet=$('importSheet')
 new MutationObserver(()=>{
  if(panel.hidden){sheet.close();return}
  if(!sheet.open){sheet.showModal();sheet.scrollTop=0}
  if(!$('dismissImport').hidden)$('dismissImport').focus({preventScroll:true})
 }).observe(panel,{attributes:true,subtree:true,attributeFilter:['hidden','data-result']})
})
