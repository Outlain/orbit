// The preview uses one clock for the overview, the ribbon and the detail sheets.
let observedTrack, pendingTip=false
function disconnectTrack(){
  observedTrack?.disconnect()
  pendingTip=false
}
function syncReplay(){
  const button=$('#replay')
  button.disabled=paused
  button.title=paused?'Resume the simulation in the globe controls to replay':'Replay the newest item without changing the chain'
}
function ageText(s){
  if(s<1)return 'just now'
  if(s<60)return s+'s ago'
  if(s<3600)return Math.floor(s/60)+'m ago'
  return Math.floor(s/3600)+'h ago'
}
function refreshAges(n){
  document.querySelectorAll('.block-age').forEach(el=>{
    const label=el.hasAttribute('data-time')
      ?hosted.live.age(el.dataset.time):ageText(n.age+(n.height-Number(el.dataset.height))*n.interval)
    if(el.textContent!==label)el.textContent=label
  })
}
// Each simulated height keeps a stable mosaic, size and transaction count.
function tilePattern(kind,height){
  let seed=(height+kind*12345)>>>0
  const random=()=>{seed=(Math.imul(seed,1664525)+1013904223)>>>0;return seed/4294967296}
  for(let i=0;i<4;i++)random()
  return random
}
function blockData(n,height){
  const random=tilePattern(n.i,height)
  const tx=[Math.floor(2200+random()*2700),Math.floor(24+random()*140),Math.floor(48+random()*220)][n.i]
  const size=n.i===0?(1.12+random()*.73).toFixed(2)+' MB':n.i===1?Math.round(3+tx*(1.6+random()*.5))+' KB':tx+' tx'
  return {tx,size,random}
}
function tiles(random){
  const grid=Array.from({length:20},()=>new Array(20).fill(false))
  const paths=['','','','','','']
  for(let y=0;y<20;y++){
    for(let x=0;x<20;x++){
      if(grid[y][x])continue
      let width=Math.min(1+Math.floor(Math.pow(random(),5)*4),20-x,20-y)
      while(width>1&&grid.slice(y,y+width).some(row=>row.slice(x,x+width).some(Boolean)))width--
      for(let i=y;i<y+width;i++)grid[i].fill(true,x,x+width)
      let d=width*10-1.1
      paths[Math.floor(random()**1.65*paths.length)]+='M'+(x*10)+' '+(y*10)+'h'+d+'v'+d+'h-'+d+'z'
    }
  }
  const picture='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 200">'+paths.map((p,i)=>'<path opacity="'+[.5,.27,.1,.08,.18,.28][i]+'" fill="'+(i>2?'white':'black')+'" d="'+p+'"/>').join('')+'</svg>'
  return 'url("data:image/svg+xml,'+encodeURIComponent(picture)+'")'
}
function blockCard(n,height,report){
  const el=document.createElement('button'),ledger=n.ticker==='XRP',word=ledger?'Ledger':'Block'
  const {size,random,tx}=report
    ?{size:hosted.live.blockLabel(report),random:tilePattern(n.kind,height)}
    :blockData(n,height)
  if(report)el.dataset.hash=report.hash
  el.className='block-card'
  el.dataset.height=height
  el.setAttribute('aria-label',word+' '+fmt(height)+' details')
  el.style.setProperty('--tiles',tiles(random))
  for(let i=1;i<=4;i++){
    el.style.setProperty('--light'+i,Math.floor(random()*90+5)+'% '+Math.floor(random()*57+6)+'%')
  }
  const title='<span class="block-height">'+fmt(height)+'</span>'
  el.innerHTML='<span class="block-cube" aria-hidden="true">'+
    '<span class="block-side"></span><span class="block-top"></span>'+
    '<span class="block-face">'+title+'<span class="block-meta">'+(size?size+' · ':'')+'<span class="block-age" data-height="'+height+'"></span></span></span>'+
    '<span class="block-back"><span class="block-state busy">Validating…</span>'+
    '<span class="block-state done">'+icon('M5 12l4 4L20 5')+'Validated</span>'+
    '<span class="block-caption">'+title+'<span class="block-meta">New '+word.toLowerCase()+'</span></span></span></span>'
  if(report){
    el.querySelector('.block-age').dataset.time=report.time||''
    el.querySelector('.busy').textContent='Received'
    el.querySelector('.done').lastChild.textContent=ledger?'Validated':'On chain'
    el.onclick=()=>hosted.live.blockDetails(n,report)
    return el
  }
  el.onclick=()=>{
    const age=n.age+(n.height-height)*n.interval
    openPanel(n.name+' '+word.toLowerCase(),line(ledger?'Ledger index':'Block height',fmt(height))+
      line('Transactions',fmt(tx))+(ledger?'':line('Block size',size))+
      line('Age',ageText(age))+line('Status','Validated')+
      (ledger?'':line('Confirmations',fmt(n.height-height+1)))+
      '<p>Simulated mainnet data. Replaying validation shows the same '+word.toLowerCase()+' again.</p>')
  }
  return el
}
function validateTip(n,insert){
  const track=$('.block-track')
  if(!track||view!==n.i||n.waiting)return
  const el=track.firstElementChild
  track.classList.remove('insert')
  el.classList.remove('validating')
  void el.offsetWidth
  if(insert)track.classList.add('insert')
  el.classList.add('validating')
}
// A small sideways nudge while scrolling the page should still follow the newest block.
function atTip(track){
  return track.scrollLeft<=track.firstElementChild.offsetWidth*.2
}
function nextBlock(n){
  const track=$('.block-track')
  if(!track)return
  if(track.firstElementChild.classList.contains('validating')){
    pendingTip=true
    return
  }
  pendingTip=false
  const wasAtTip=atTip(track)
  const oldScroll=track.scrollLeft
  const step=track.children[1].offsetLeft-track.children[0].offsetLeft
  track.classList.remove('insert')
  track.prepend(blockCard(n,n.height))
  if(wasAtTip){
    if(track.children.length>12)track.lastElementChild.remove()
    track.scrollLeft=0
    validateTip(n,true)
  }else{
    // Keep the same item under the reader's finger when a ledger arrives.
    if(track.children.length>24)track.lastElementChild.remove()
    track.scrollLeft=oldScroll+step
  }
  refreshAges(n)
}
function showBlocks(n){
  const ledger=n.ticker==='XRP'
  $('.cards').innerHTML='<div id="blocks"><div class="block-track" role="group" aria-label="'+(ledger?'Latest ledgers':'Latest blocks')+', newest first"></div></div>'
  const track=$('.block-track')
  track.style.setProperty('--duration',ledger?'2.95s':'4.4s')
  if(liveMode){
    for(const block of n.recent)track.append(blockCard(n,block.height,block))
  }else{
    for(let i=0;i<12;i++)track.append(blockCard(n,n.height-i))
  }
  refreshAges(n)
  syncReplay()
  track.addEventListener('animationend',e=>{
    if(!['confirm','confirm-still'].includes(e.animationName))return
    e.target.closest('.block-card').classList.remove('validating')
    track.classList.remove('insert')
    if(pendingTip&&view===n.i&&track.isConnected)nextBlock(n)
  })
  function replay(){
    observedTrack?.disconnect()
    track.scrollLeft=0
    if(pendingTip){
      track.firstElementChild.classList.remove('validating')
      nextBlock(n)
    }else validateTip(n,false)
  }
  $('#replay').onclick=replay
  // Let mobile visitors see the first validation once the row enters view.
  if(!liveMode&&typeof IntersectionObserver==='function'){
    observedTrack=new IntersectionObserver(entries=>{
      if(!track.isConnected||!entries.some(e=>e.isIntersecting&&e.intersectionRatio>=.48))return
      observedTrack.disconnect()
      if(atTip(track)&&!track.firstElementChild.classList.contains('validating'))replay()
    },{threshold:[.48]})
    observedTrack.observe(track)
  }else if(!liveMode)replay()
  let hold,dragged=false
  track.onpointerdown=e=>{
    dragged=false
    if(e.pointerType==='mouse'&&e.button===0)hold={x:e.clientX,left:track.scrollLeft}
  }
  track.onpointermove=e=>{
    if(!hold||!e.buttons)return
    if(!dragged&&Math.abs(e.clientX-hold.x)<5)return
    dragged=true
    track.setPointerCapture(e.pointerId)
    track.classList.add('dragging')
    track.scrollLeft=hold.left+hold.x-e.clientX
  }
  track.onpointerup=track.onpointercancel=()=>{
    hold=null
    track.classList.remove('dragging')
  }
  track.addEventListener('click',e=>{if(dragged&&e.detail){e.stopPropagation();dragged=false}},true)
  track.onscroll=()=>track.classList.toggle('at-end',track.scrollWidth-track.clientWidth-track.scrollLeft<6)
}
