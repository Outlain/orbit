const hosted=JSON.parse(document.getElementById('orbit-config')?.textContent||'null')
const liveMode=hosted?.mode==='live'
const $=s=>document.querySelector(s),icon=d=>'<svg viewBox="0 0 24 24"><path d="'+d+'"/></svg>',fmt=x=>x.toLocaleString('en-US'),coin=i=>'<span class="coin" style="--coin:'+nodes[i].color+'"><svg viewBox="0 0 32 32">'+['<text x="16" y="24" transform="rotate(12 16 16)" text-anchor="middle" font-family="sans-serif" font-weight="bold" font-size="23" fill="white">₿</text>','<path fill="white" d="M2 22h3V9l11 11L27 9v13h3l-2 3h-5v-7l-7 7-7-7v7H4Z"/>','<path stroke="white" stroke-width="2.8" d="M6 9l7 6q3 2 6 0l7-6M6 23l7-6q3-2 6 0l7 6"/>'][nodes[i].kind]+'</svg></span>';
// Keep the palette available even before pairing or when a coin has no instances.
const coinPrefs=[['Bitcoin','BTC','#ff9c41'],['Monero','XMR','#ac83ff'],['XRP','XRP','#5fadff']]
  .map(([name,ticker,color],i)=>({name,ticker,color,i,kind:i}))
const nodes=liveMode?[]:coinPrefs.map(profile=>({...profile,profile}))
if(!liveMode){
  const examples=[[978412,'1.04 TB','Bitcoin Core',600,'18d 7h',349],[3821750,'238 GB','monerod',120,'12d 3h',78],[109145453,'74 GB','xrpld',4,'6d 21h',1]]
  nodes.forEach((n,i)=>{
    const [height,size,software,interval,up,age]=examples[i]
    Object.assign(n,{height,size,software,interval,up,age})
  })
}
if(hosted){
  document.body.classList.add('hosted')
  document.body.classList.toggle('live',liveMode)
  $('#manage').hidden=false
  const link=$('#mode-switch')
  link.hidden=false
  link.href=liveMode?'/?simulation=1':'/live'
  link.textContent=liveMode?'Simulation':'Live'
  link.title=liveMode?'Open the simulator':'Open the live dashboard'
}
if(liveMode){
  $('#demo').textContent='Live'
  $('#demo').title='View current reports'
  $('#demo').removeAttribute('aria-controls')
  $('#replay').hidden=true
}else{
  $('#demo').textContent='Simulation'
  $('#note').textContent=nodes.length+' nodes'
}
let view=-1,paused=false,spin=!matchMedia('(prefers-reduced-motion: reduce)').matches,zoom=1,lon=-34,lat=27,clock=0,shown=[],pulses=[],active=[],hits=[],mining=true,rate=1,detail=null
const kinds=['IPv4','IPv6','Tor','I2P','Unlocated'],colors=['#a78aff','#5aaafa','#e798fc','#45d7c1','#838599'],cities=[['London',-0.1,51.5],['Lisbon',-9,39],['Miami',-80,26],['São Paulo',-47,-23],['Montreal',-74,45],['Dallas',-97,33],['Lagos',3,6],['Nairobi',37,-1],['Frankfurt',9,50],['Reykjavík',-22,64],['Bogotá',-74,5],['Stockholm',18,59],['Cape Town',18,-34],['Dakar',-17,15],['Chicago',-88,42],['Paris',2,49],['Tokyo',140,36],['Sydney',151,-34],['Toronto',-79,44],['Oslo',11,60],['Madrid',-4,40],['Mexico City',-99,19],['Vancouver',-123,49],['Cairo',31,30],['Warsaw',21,52],['Santiago',-71,-33],['Berlin',13,52],['Helsinki',25,60],['New York',-74,41],['Buenos Aires',-58,-35],['San Francisco',-122,38],['Rome',12,42],['Singapore',104,1],['Accra',0,6],['Vienna',16,48],['Kingston',-77,18]]
const countryNames=new Intl.DisplayNames(['en'],{type:'region'})
function locate(network,city,country){
  // Private networks never get a geographical estimate, even if a relay has one.
  if(network===2||network===3)return {k:network}
  const [name,x,y]=city||[]
  if(name&&Number.isFinite(x)&&Number.isFinite(y)&&Math.abs(x)<=180&&Math.abs(y)<=90)
    return {k:network,name,x,y}
  const code=country?.trim().toUpperCase()
  if(code&&Object.hasOwn(countryCenters,code)){
    const [x,y]=countryCenters[code]
    return {k:network,name:countryNames.of(code),x,y,countryOnly:true}
  }
  return {k:4}
}
// The demo includes a country-only and a completely unlocated peer on each node.
const privateNetworks=[[2,3,2,2,3],[3,2,3,2],[]]
const peers=nodes.flatMap((n,i)=>Array.from({length:[28,19,12][i]},(_,j)=>{
  const privateCount=privateNetworks[i].length
  const network=privateNetworks[i][j]??(j%3?0:1)
  const city=j>privateCount+1?cities[(j*5+i*8)%cities.length]:null
  const country=j===privateCount+1?['BR','CA','ES'][i]:null
  const location=locate(network,city,country)
  const name=location.name||kinds[location.k]+' · '+(j+1)
  return {n,j,network,...location,name,rx:0,tx:0,origin:j%4?'Outbound':'Inbound',id:n.ticker+'-'+(j+1)}
}))
const modal=$('dialog'),openPanel=(name,html)=>{detail=null;$('dialog h2').textContent=name;$('#content').innerHTML=html;if(!modal.open)modal.showModal()},line=(a,b)=>'<div class="line row"><span>'+a+'</span><span>'+b+'</span></div>',amount=v=>v>1048576?(v/1048576).toFixed(2)+' MiB':(v/1024).toFixed(1)+' KiB'
$('#close').onclick=()=>modal.close()
modal.onclick=e=>{if(e.target===modal)modal.close()}
function peer(p){
  if(liveMode)return hosted.live?.peer(p)
  const location=p.k===4?'Unlocated':p.k>=2?'Private route':p.countryOnly?'Country only · approximate':'City'
  const note=p.k===4?'No city or country match was available, so this peer stays off the map.':
    p.k>=2?'The '+kinds[p.k]+' line is symbolic. Its position tells you neither the peer’s location nor whether it uses IPv4 or IPv6.':
    p.countryOnly?'The marker represents '+p.name+' as a whole. The city is unknown.':'Locations are illustrative.'
  openPanel(p.name,line('Connection',p.id)+line('Initiated',p.origin)+line('Network',kinds[p.network])+
    line('Peer location',location)+line('Map origin','<span id="peer-origin"></span>')+(p.network>=2?line('Underlying IP version','Unknown'):'')+line('Received','<b id="rx"></b>')+line('Sent','<b id="tx"></b>')+
    '<p>'+note+' Totals are measured since the simulation started.</p><button class="pill" id="back">All peers</button>')
  detail=p
  updatePeerOrigin()
  totals()
  $('#back').onclick=()=>list()
}
function updatePeerOrigin(){
  const {n,network}=detail
  const city=vpnFor(n,network)
  let reason=n.origin.source
  if(vpn.split&&n.origin.mismatch&&network<2)reason=kinds[network]
  if(network>=2&&n.origin.family>=0)
    reason=vpn.split&&vpn.privateVia!=='auto'&&n.origin.mismatch?'Map preference':'Priority'
  $('#peer-origin').textContent=city?city+' · '+reason:'Unlocated'
}
function totals(){if(detail){$('#rx').textContent=amount(detail.rx);$('#tx').textContent=amount(detail.tx)}}
function list(k=-1){
  if(liveMode)return hosted.live?.list(k)
  openPanel('Connections','<div class="row"><select aria-label="Network" id="filter">'+
    ['All networks',...kinds,'Country only'].map((s,i)=>'<option '+(i===k+1?'selected':'')+'>'+s+'</option>').join('')+
    '</select><small>Connection origin</small></div><p></p><div id="list"></div>')
  const f=$('#filter')
  f.onchange=()=>{
    const group=f.selectedIndex-1
    const arr=shown.filter(p=>group===kinds.length?p.countryOnly:group<0||p.k===group)
    $('#content p').textContent=arr.length+(arr.length===1?' connection':' connections')
    $('#list').innerHTML=arr.map(p=>'<button class="line row peer-row"><span>'+p.name+
      '<small>'+p.id+' · '+kinds[p.network]+(vpn.split?' · <span data-peer="'+p.id+'">'+(vpnFor(p.n,p.network)||'Unlocated')+'</span>':'')+(p.countryOnly?' · Country only':'')+'</small></span>'+p.origin+'</button>').join('')
    if(!arr.length)$('#list').innerHTML='<p>No active connections in this group.</p>'
    $('#list').scrollTop=0
    document.querySelectorAll('#list button').forEach((b,i)=>b.onclick=()=>peer(arr[i]))
  }
  f.onchange()
}
function updateMarkers(){
  $('#markers').dataset.style=routePrefs.markers
  document.querySelectorAll('.private-marker').forEach((button,i)=>{
    const count=shown.filter(p=>p.k===i+2).length
    button.hidden=!count
    button.querySelector('b').textContent=count
    button.setAttribute('aria-label','View '+kinds[i+2]+' connections ('+count+')')
    button.title=button.getAttribute('aria-label')
    button.onclick=()=>list(i+2)
  })
}
$('.ring').onclick=$('#peers').onclick=()=>list()
$('#settings').innerHTML=icon('M3 6h4m4 0h10M3 18h10m4 0h4M9 4a2 2 0 1 0 .01 4A2 2 0 1 0 9 4M15 16a2 2 0 1 0 .01 4A2 2 0 1 0 15 16')
$('#insights').insertAdjacentHTML('afterbegin',icon('M4 19V9m8 10V4m8 15v-6'))
$('#peers').insertAdjacentHTML('afterbegin',icon('M5 8a3 3 0 1 0 6 0 3 3 0 1 0-6 0M2 20q0-6 6-6t6 6M16 5q6 3 0 6m1 3q5 1 5 6'))
// Display compact presets while keeping the original motion rates in storage.
const spinSpeeds=[[.25,.05],[.5,.25],[1,1],[2,4],[3,16],[4,32]]
const dotSpeeds=spinSpeeds.map(([label])=>label)
const vpnCities={
  Amsterdam:[4.9,52.36,'Netherlands'], 'Cape Town':[18.42,-33.93,'South Africa'],
  Frankfurt:[8.68,50.11,'Germany'], London:[-.13,51.51,'UK'], Miami:[-80,26,'USA'],
  'São Paulo':[-46.63,-23.55,'Brazil'], Singapore:[103.82,1.35,'Singapore'],
  Sydney:[151.21,-33.87,'Australia'], Tokyo:[139.69,35.68,'Japan'], Toronto:[-79.38,43.65,'Canada']
}
const vpnDefaults={shared:'Amsterdam',BTC:'Miami',XMR:'Amsterdam',XRP:'São Paulo',shared6:'',BTC6:'',XMR6:'',XRP6:'',sharedBackup:'London',BTCBackup:'London',XMRBackup:'London',XRPBackup:'London'}
if(liveMode)for(const key of Object.keys(vpnDefaults))if(key.endsWith('Backup'))vpnDefaults[key]=''
const projections=['globe','map'],markerStyles=['satellites','islands','boats']
const routePrefs={groupBy:'none',nodeColors:{},groups:{},hiddenNodes:{},projection:'globe',mode:'node',color:'#b69aff',globe:'#af8eff',spinSpeed:1,spinMode:'swing',spinDirection:'east',dotSize:'volume',dotSpeed:1,pollMs:250,markers:'satellites',privateLines:'dashed'}
routePrefs.vpn={vpnMode:'shared',split:false,preferred:0,privateVia:'auto',delay:60,remember:true,...vpnDefaults}
const colorKey='orbit.route-colors.v1'
const isHex=value=>typeof value==='string'&&/^#[0-9a-f]{6}$/i.test(value)
try{
  const saved=hosted?hosted.settings:JSON.parse(localStorage.getItem(colorKey))
  if(['none','coin','location','custom'].includes(saved?.groupBy))routePrefs.groupBy=saved.groupBy
  for(const key of ['nodeColors','groups','hiddenNodes']){
    for(const [id,value] of Object.entries(saved?.[key]||{})){
      if(liveMode?!/^[a-f0-9]{24}$/.test(id):!coinPrefs.some(n=>n.ticker===id))continue
      const valid=key==='nodeColors'?value===''||isHex(value):
        key==='hiddenNodes'?typeof value==='boolean':typeof value==='string'&&value.length<=40
      if(valid)routePrefs[key][id]=value
    }
  }
  if([.3,1,2].includes(saved?.rate))rate=saved.rate
  if(typeof saved?.mining==='boolean')mining=saved.mining
  if(saved?.vpn?.vpnMode==='separate')routePrefs.vpn.vpnMode='separate'
  if(saved?.vpn?.split===true)routePrefs.vpn.split=true
  if(saved?.vpn?.preferred===1)routePrefs.vpn.preferred=1
  if(saved?.vpn?.remember===false)routePrefs.vpn.remember=false
  if([0,10,30,60,120].includes(saved?.vpn?.delay))routePrefs.vpn.delay=saved.vpn.delay
  // The old IPv4 default becomes automatic. Keep deliberate overrides.
  if(saved?.vpn?.privateVia==='6'||(saved?.vpn?.privateVia==='4'&&(hosted||'preferred' in saved.vpn)))routePrefs.vpn.privateVia=saved.vpn.privateVia
  for(const key of Object.keys(vpnDefaults)){
    const city=saved?.vpn?.[key]
    if(typeof city==='string'&&(Object.hasOwn(vpnCities,city)||(!city&&key.endsWith('Backup'))))routePrefs.vpn[key]=city
  }
  if(Number.isFinite(saved?.spinSpeed)&&saved.spinSpeed>0){
    // Match old presets by proportional distance, keeping 1× and both extremes.
    const distance=rate=>Math.abs(Math.log(rate/saved.spinSpeed))
    routePrefs.spinSpeed=spinSpeeds.map(([,rate])=>rate).reduce((a,b)=>distance(b)<distance(a)?b:a)
  }
  if(saved?.spinMode==='continuous')routePrefs.spinMode='continuous'
  if(saved?.spinDirection==='west')routePrefs.spinDirection='west'
  if(typeof saved?.autoRotate==='boolean')spin=routePrefs.autoRotate=saved.autoRotate
  if(saved?.mode==='single')routePrefs.mode='single'
  if(saved?.dotSize==='fixed')routePrefs.dotSize='fixed'
  if(pollChoices.includes(saved?.pollMs))routePrefs.pollMs=saved.pollMs
  if(dotSpeeds.includes(saved?.dotSpeed))routePrefs.dotSpeed=saved.dotSpeed
  if(markerStyles.includes(saved?.markers))routePrefs.markers=saved.markers
  if(projections.includes(saved?.projection))routePrefs.projection=saved.projection
  if(saved?.privateLines==='solid')routePrefs.privateLines='solid'
  for(const key of ['globe','color'])if(isHex(saved?.[key]))routePrefs[key]=saved[key]
  for(const node of coinPrefs){
    const color=saved?.palette?.[node.ticker]
    if(isHex(color))node.color=color
  }
}catch{} // Keep session-only controls when browser storage is unavailable.
// URL previews are temporary. Avoid saving them when editing unrelated controls.
const baseView={projection:routePrefs.projection,markers:routePrefs.markers}
const params=new URLSearchParams(liveMode?'':location.search),preview=params.get('markers')
if(markerStyles.includes(preview))routePrefs.markers=preview
if(projections.includes(params.get('view')))routePrefs.projection=params.get('view')
// Opening the demo link leaves saved locations untouched until a VPN control is changed.
const pollPreview=Number(params.get('poll'))
const sampler=new TrafficSampler(pollChoices.includes(pollPreview)?pollPreview:routePrefs.pollMs)
const demo=params.get('vpn')
const vpn=demo==='demo'||demo==='dual'
  ?{...routePrefs.vpn,...vpnDefaults,shared:routePrefs.vpn.shared,vpnMode:'separate',split:demo==='dual',privateVia:'auto'}
  :routePrefs.vpn
if(demo==='dual')Object.assign(vpn,{BTC6:'Amsterdam',XMR:'São Paulo',XRP:'Cape Town'})
function clearPreview(key){
  if(!params.has(key))return
  params.delete(key)
  history.replaceState(null,'',location.pathname+(params.size?'?'+params:'')+location.hash)
}
function displayPrefs(){
  const palette=Object.fromEntries(coinPrefs.map(n=>[n.ticker,n.color]))
  const settings={...routePrefs,palette,rate,mining}
  // Keep the previous snapshot independent of the mutable per-node objects.
  for(const key of ['vpn','nodeColors','groups','hiddenNodes'])settings[key]={...routePrefs[key]}
  if(params.has('view'))settings.projection=baseView.projection
  if(params.has('markers'))settings.markers=baseView.markers
  return settings
}
function saveDisplayPrefs(){
  const settings=displayPrefs()
  if(hosted){hosted.save?.(settings);return}
  try{localStorage.setItem(colorKey,JSON.stringify(settings))}catch{}
}
function setRotation(enabled){
  spin=routePrefs.autoRotate=enabled
  saveDisplayPrefs()
}
function colorRow(label,id,hex){
  return `<div class="color-row row">
    <label for="${id}">${label}</label>
    <div class="flex">
      <input class="hex" id="${hex}" aria-label="${label} hex code" autocomplete="off" spellcheck="false" maxlength="7">
      <input id="${id}" type="color">
    </div>
  </div>`
}
const projectionIcons=[
  '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9.5"/><ellipse cx="12" cy="12" rx="4.4" ry="9.5"/><path d="M3 12h18M4.5 6.5Q12 10 19.5 6.5M4.5 17.5Q12 14 19.5 17.5"/></svg>',
  icon('M2 5l7-2.5 6 2.5 7-2.5V19l-7 2.5L9 19l-7 2.5ZM9 2.5V19M15 5v16.5')
]
const projectionNames=['Globe','Flat map']
function lineSettings(){
  return `<fieldset class="line-options">
    <legend>Network view</legend>
    <div class="line-modes">
      ${projections.map((value,i)=>`<label><input type="radio" name="projection" value="${value}"><span>${projectionIcons[i]}${projectionNames[i]}</span></label>`).join('')}
    </div>
  </fieldset>
  <fieldset class="line-options">
    <legend>Tor and I2P markers</legend>
    <div class="line-modes marker-styles">
      <label><input type="radio" name="markers" value="satellites">
        <span>${icon('M8 10l6 6 3-3-6-6zM4 14l-2 2 6 6 4-4-6-6zM14 4l2-2 6 6-4 4-6-6zM4 3a5 5 0 0 0 5 5M3 8a4 4 0 0 0 2 2')}Satellites</span></label>
      <label><input type="radio" name="markers" value="islands">
        <span>${icon('M3 14l3-5 3 1 4-6 3 4 2 1 3 5H3ZM2 18q2-2 5 0t5 0 5 0 5 0')}Islands</span></label>
      <label><input type="radio" name="markers" value="boats">
        <span>${icon('M2 13h20l-4 5H6zM6 13V9h11l2 4M9 9V5h5v4M11 5V2M3 21q2-1.5 4.5 0t4.5 0 4.5 0 4.5 0')}Boats</span></label>
    </div>
  </fieldset>
  ${pollSettings()}${locationSettings()}
  ${colorRow('Overview globe and map color','globe-color','globe-hex')}
  <fieldset class="line-options" id="rotation-options">
    <legend>Globe rotation</legend>
    <div class="line-modes">
      <label><input type="radio" name="spinMode" value="swing"><span>Back and forth</span></label>
      <label><input type="radio" name="spinMode" value="continuous"><span>Continuous</span></label>
    </div>
    <div class="color-row row" id="direction-row" hidden>
      <label for="rotation-direction">Direction</label>
      <select id="rotation-direction">
        <option value="east">Eastward (right)</option>
        <option value="west">Westward (left)</option>
      </select>
    </div>
    <div class="color-row row">
      <label for="rotation-speed">Rotation speed</label>
      <select id="rotation-speed">
        <option value="0">Off</option>
        ${spinSpeeds.map(([label,rate])=>`<option value="${rate}">${label}×${label===1?' (default)':''}</option>`).join('')}
      </select>
    </div>
  </fieldset>
  <fieldset class="line-options">
    <legend>Overview lines</legend>
    <div class="line-modes">
      <label><input type="radio" name="mode" value="node">
        <span><i class="preview-lines" id="by-node"></i>By node</span></label>
      <label><input type="radio" name="mode" value="single">
        <span><i class="preview-lines" id="one-color"></i>One color</span></label>
    </div>
    ${colorRow('Line color','shared-color','hex-color')}
  </fieldset>
  <fieldset class="line-options">
    <legend>Moving dots</legend>
    <div class="line-modes">
      <label><input type="radio" name="dotSize" value="fixed">
        <span><i class="preview-dots"></i>Fixed size</span></label>
      <label title="Larger dots show more data sent or received"><input type="radio" name="dotSize" value="volume">
        <span><i class="preview-dots varying"></i>By data volume</span></label>
    </div>
    <div class="color-row row">
      <label for="dot-speed">Dot speed</label>
      <select id="dot-speed">
        ${dotSpeeds.map(speed=>`<option value="${speed}">${speed}×${speed===1?' (default)':''}</option>`).join('')}
      </select>
    </div>
  </fieldset>
  <fieldset class="line-options">
    <legend>Tor and I2P lines</legend>
    <div class="line-modes">
      <label><input type="radio" name="privateLines" value="dashed">
        <span>${icon('M1 12h4m5 0h4m5 0h4')}Dashed</span></label>
      <label><input type="radio" name="privateLines" value="solid">
        <span>${icon('M1 12h22')}Solid</span></label>
    </div>
  </fieldset>`
}
function bindColor(key,pickerId,hexId,apply){
  const picker=$(pickerId),hex=$(hexId)
  function refresh(){
    picker.value=routePrefs[key]
    hex.value=routePrefs[key].toUpperCase()
  }
  function set(color){
    routePrefs[key]=color
    apply(color)
    saveDisplayPrefs()
  }
  picker.oninput=()=>{set(picker.value);refresh()}
  hex.oninput=()=>{
    const value=hex.value.replace(/^#?/,'#')
    if(isHex(value)){picker.value=value;set(value)}
  }
  hex.onblur=refresh
  hex.onkeydown=e=>{if(e.key==='Enter')hex.blur()}
  refresh()
}
function bindLineSettings(){
  const direction=$('#rotation-direction')
  direction.value=routePrefs.spinDirection
  direction.onchange=()=>{
    routePrefs.spinDirection=direction.value
    saveDisplayPrefs()
  }
  const rotation=$('#rotation-speed')
  rotation.value=spin?routePrefs.spinSpeed:0
  rotation.onchange=()=>{
    const speed=Number(rotation.value)
    if(speed)routePrefs.spinSpeed=speed
    setRotation(speed>0)
    controls()
  }
  const dotSpeed=$('#dot-speed')
  dotSpeed.value=routePrefs.dotSpeed
  dotSpeed.onchange=()=>{
    routePrefs.dotSpeed=Number(dotSpeed.value)
    saveDisplayPrefs()
  }
  function refresh(){
    $('#shared-vpn').hidden=vpn.vpnMode!=='shared'
    $('#node-vpns').hidden=vpn.vpnMode==='shared'
    $('#rotation-options').hidden=routePrefs.projection==='map'
    $('#compare-polls').textContent=routePrefs.projection==='map'?'Compare on map':'Compare on globe'
    $('#direction-row').hidden=routePrefs.spinMode!=='continuous'
    $('#shared-color').closest('.color-row').hidden=routePrefs.mode!=='single'
    $('#by-node').style.setProperty('--preview',coinPrefs.map(n=>n.color+' '+n.i*33.333+'% '+(n.i+1)*33.333+'%').join(','))
    $('#one-color').style.color=routePrefs.color
  }
  bindLocations()
  bindPolls(modal)
  $('#compare-polls').onclick=()=>{
    modal.close()
    const strip=$('#poll-preview')
    strip.hidden=false
    strip.scrollIntoView({block:'nearest'})
  }
  document.querySelectorAll('.line-modes input').forEach(el=>{
    const key=el.name
    if(key==='vpnMode'){
      el.checked=el.value===vpn.vpnMode
      el.onchange=()=>{saveLocation(key,el.value);refresh()}
      return
    }
    el.checked=el.value===routePrefs[key]
    el.onchange=()=>{
      routePrefs[key]=el.value
      if(key==='projection')setProjection(el.value)
      if(key==='markers'){
        updateMarkers()
        clearPreview('markers')
      }
      refresh()
      saveDisplayPrefs()
    }
  })
  bindColor('color','#shared-color','#hex-color',refresh)
  bindColor('globe','#globe-color','#globe-hex',color=>{
    if(view<0)document.body.style.setProperty('--globe',color)
  })
  document.querySelectorAll('.node-color').forEach((el,i)=>{
    el.oninput=()=>{coinPrefs[i].color=el.value;refresh();saveDisplayPrefs();render()}
  })
  refresh()
}
$('#settings').onclick=()=>{
  openPanel('Display settings',(hosted?'<div class="row access"><span>Shared settings · <small id="sync-status" role="status"></small></span><form action="/logout" method="post"><button type="submit">Sign out</button></form></div>':'')+(liveMode?'<p>Live dashboard · These preferences are separate from the simulator. Per-node polling overrides are in Manage.</p>':'<p>Simulation only. Orbit does not read your IP or connect to a VPN.</p>')+
    lineSettings()+
    (liveMode?'':line('Traffic activity','<select aria-label="Traffic activity" id="speed"><option value="0.3">Quiet</option><option value="1">Normal</option><option value="2">Busy</option></select>'))+
    line('Show Monero mining','<input aria-label="Show Monero mining" type="checkbox" id="mine">')+
    coinPrefs.map(n=>line(n.name+' color','<input type="color" class="node-color" aria-label="'+n.name+' color" value="'+n.color+'">')).join('')+
    '<p>Select a Tor or I2P marker to see its peers. These markers are symbolic and do not reveal locations. Diamonds mark country estimates. Unlocated peers appear only in Connections.</p>')
  if(hosted)$('#sync-status').textContent=hosted.status||'Connecting…'
  bindLineSettings()
  $('#mine').checked=mining
  $('#mine').onchange=e=>{mining=e.target.checked;saveDisplayPrefs();render()}
  if(liveMode)return
  $('#speed').value=rate
  $('#speed').onchange=e=>{rate=Number(e.target.value);$('#preview-rate').value=rate;saveDisplayPrefs()}
}
function insights(){
  if(liveMode)return hosted.live?.insights()
  const inspected=view<0?nodes:active;const historical=peers.filter(p=>inspected.includes(p.n));openPanel('Insights',line('Received',amount(historical.reduce((s,p)=>s+p.rx,0)))+line('Sent',amount(historical.reduce((s,p)=>s+p.tx,0)))+'<p>Traffic totals since demo start</p>'+inspected.map(n=>'<h3 style="color:'+n.color+';margin:20px 0 10px">'+n.name+'</h3>'+line('Software',n.software)+line('Uptime',n.up)+[line('Mempool','18,724 transactions')+line('Fee estimate','6 sat/vB'),line('Transaction pool','137 transactions')+(mining?line('XMRig · Solo','1.18 kH/s')+line('P2Pool','Inactive'):''),line('Ledger history','24 hours')+line('Trusted validators','35')+line('Quorum','28')][n.i]).join(''))}
$('#insights').onclick=insights
function strip(n){return '<div class="strip">'+Array.from({length:12},(_,i)=>'<span class="block" style="opacity:'+(.36+.64*i/11)+'"></span>').join('')+'<span class="block pending" title="Awaiting next update"></span></div>'}
const pages=liveMode?[]:['#bitcoin','#monero','#xrp']
function changePage(i){
  if(i===view)return
  view=i
  history.pushState(null,'',pages[view]||'#all')
  render()
  window.scrollTo(0,0)
}
window.addEventListener('hashchange',()=>{view=pages.indexOf(location.hash.toLowerCase());render()})
const menu=$('#globe-options')
function showTools(visible){
  menu.setAttribute('aria-expanded',String(visible))
  $('.tools').classList.toggle('expanded',visible)
}
menu.onclick=()=>showTools(menu.getAttribute('aria-expanded')!=='true')
document.addEventListener('pointerdown',e=>{if(!e.target.closest('#globe-options,.tools'))showTools(false)})
document.addEventListener('keydown',e=>{if(e.key==='Escape')showTools(false)})
$('#miner').onclick=$('#node-insights').onclick=insights
$('#node-insights').innerHTML=icon('M4 19V9m8 10V4m8 15v-6')+'<span>Insights</span>'
const miningIcon=icon('M3 19l10-11 3 3L5 22zM6 4q12-3 15 12Q14 7 6 4Z')
if(!liveMode)$('#miner').innerHTML=miningIcon+'1.18 kH/s'
function displayNode(n){
  $('#identity').innerHTML=coin(n.i)+'<div><h1>'+n.name+' Node</h1><small>'+n.software+' · Mainnet</small></div>'
  $('#miner').hidden=n.i!==1||!mining
  $('#uptime').textContent=n.up
  $('#storage').innerHTML=(n.i===2?'Ledger data':'Blockchain')+' <span>· &nbsp;'+n.size+'</span>'
  showBlocks(n)
}
function render(){
if(liveMode)return hosted.live?.render()
renderRoster()
pulses=[];let n=nodes[view],all=!n
$('#test-target').value=view
$('#test-target').disabled=!all
refreshTest()
disconnectTrack()
showTools(false)
document.body.classList.toggle('individual',!all)
document.title=all?'Orbit • Node monitor':n.name+' Node • Orbit'
document.body.style.setProperty('--accent',n?.color||'#b69aff')
document.body.style.setProperty('--globe',n?.color||routePrefs.globe)
$('#kicker').textContent=all?'Network overview':n.software+' · Mainnet'
$('.title h1').textContent=all?'All nodes':n.name+' node'
$('.section h2').textContent=all?'Node activity':view===2?'Latest Ledgers':'Latest Blocks'
if(n){displayNode(n);refreshConnections();return}
$('#identity').innerHTML=''
drawSimulationCards()
refreshConnections()
}
function drawSimulationCards(){
  activityCards(n=>'<button class="card" data-index="'+n.i+'" style="--coin:'+n.color+'"><div class="row"><div class="flex">'+coin(n.i)+'<div><strong>'+n.name+'</strong><small>'+n.software+'</small></div></div><span class="ok"></span></div><div class="data"><div><small>'+(n.i===2?'Ledger':'Block height')+'</small><b id="h'+n.i+'">'+fmt(n.height)+'</b></div><div><small>Peers</small><b class="peer-count"></b></div><div><small>Storage</small><b>'+n.size+'</b></div></div><div id="s'+n.i+'">'+strip(n)+'</div></button>')
}
function drawBreakdown(total,all,unreported=0){
  updateMarkers()
  const labels=[...kinds,'No details'],parts=[],keys=[]
  let angle=0
  labels.forEach((name,i)=>{
    const count=i===kinds.length?unreported:shown.filter(p=>p.k===i).length
    if(!count)return
    const end=angle+count/(shown.length+unreported)*360
    const gap=Math.min(2,(end-angle)*.18)
    const color=!all&&i<4
      ?['var(--accent)','color-mix(in srgb,var(--accent) 64%,white)',
        'color-mix(in srgb,var(--accent) 70%,#080812)','color-mix(in srgb,var(--accent) 46%,#080812)'][i]
      :colors[i]||'#657089'
    parts.push(color+' '+angle+'deg '+(end-gap)+'deg','#11121d '+(end-gap)+'deg '+end+'deg')
    keys.push('<button data-k="'+i+'"><i class="dot" style="--c:'+color+'"></i>'+name+'<b>'+fmt(count)+'</b></button>')
    angle=end
  })
  $('.ring').style.background=parts.length?'conic-gradient('+parts+')':'#282938'
  $('.ring').innerHTML='<span><b>'+total+'</b>'+(all?'Connections':'Peers')+'</span>'
  $('.key').innerHTML=keys.join('')
  document.querySelectorAll('.key button').forEach(b=>b.onclick=()=>+b.dataset.k===kinds.length?insights():list(+b.dataset.k))
}
function refreshConnections(){
const all=view<0
shown=peers.filter(p=>active.includes(p.n)&&connected(p))
// Settle removed connections without replaying their last bytes on a later reconnect.
for(const [p,delta] of sampler.pending){
  if(shown.includes(p))continue
  p.rx+=delta.rx
  p.tx+=delta.tx
  sampler.pending.delete(p)
}
pulses=pulses.filter(({p})=>connected(p))
drawBreakdown(shown.length,all)
if(!all){
  const n=nodes[view]
  const mode=n.trial.peers
  const status=mode==='all'?'Synchronized':peerModes[mode][0]
  $('.sync').innerHTML=status+' <span>'+(n.waiting?'· Last height':mode==='all'?'100%':'· Synced')+'</span>'
  $('#replay').hidden=n.waiting
  if(n.waiting){
    pendingTip=false
    $('.block-track .validating')?.classList.remove('validating')
  }
  return
}
const synced=nodes.filter(n=>!n.waiting).length
$('#health').textContent=synced+' of 3 nodes synced'
$('#health').classList.toggle('is-down',synced!==3)
document.querySelectorAll('.card').forEach(el=>{
  const i=+el.dataset.index
  const down=nodes[i].waiting
  el.classList.toggle('is-down',down)
  const mode=nodes[i].trial.peers
  el.querySelector('.ok').textContent=mode==='all'?'Synced':peerModes[mode][0]
  el.querySelector('.peer-count').textContent=peers.filter(p=>p.n===nodes[i]&&connected(p)).length
})
$('.stats').innerHTML=[['Total storage','1.35 TB'],['Inbound',shown.filter(p=>p.origin==='Inbound').length],['Outbound',shown.filter(p=>p.origin==='Outbound').length]].map(([a,b])=>'<div><small>'+a+'</small><b>'+b+'</b></div>').join('')
}
if(!liveMode)setInterval(()=>{
  if(paused)return
  tickLocations()
  if(document.hidden)return
  for(const n of nodes){
    if(n.waiting)continue
    if(++n.age>=n.interval){
      n.age=0
      n.height++
      if(view<0){
        $('#h'+n.i).textContent=fmt(n.height)
        $('#s'+n.i).innerHTML=strip(n)
      }else if(view===n.i)nextBlock(n)
    }
    if(view===n.i)refreshAges(n)
  }
},1000)
initPolls()
if(!liveMode){
  initLocations()
  view=pages.indexOf(location.hash.toLowerCase())
  render()
}
