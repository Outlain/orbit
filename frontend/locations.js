// Presets are saved with the display. Changes on the test strip last only for this page.
function baseLocations(n){
  const key=vpn.vpnMode==='shared'?'shared':n.ticker
  return {cities:[vpn[key],vpn[key+'6']||vpn[key]],fallback:vpn[key+'Backup']}
}
function resetTest(n){
  n.trial={cities:['',''],peers:'all'}
  setReport(n,'all')
  n.origin=null
}
function resolveNode(n,skip=false){
  const {cities,fallback}=baseLocations(n)
  const actual=cities.map((city,i)=>n.trial.cities[i]||city)
  n.origin=resolveOrigin({...vpn,cities:actual,status:actual.map(city=>city==='missing'?'unknown':'up'),fallback,delay:skip?0:vpn.delay},n.origin,locationTime)
  n.origin.cities=actual
}
function vpnFor(n,network=0){
  return n.origin.anchors[network]
}
// These sample node reports are independent of both public IP lookups.
const peerModes={
  all:['All peers',[0,1,2,3]],direct:['IPv4 + IPv6',[0,1]],v4:['IPv4 only',[0]],v6:['IPv6 only',[1]],
  private:['Tor + I2P',[2,3]],tor:['Tor only',[2]],i2p:['I2P only',[3]],none:['No peers',[]]
}
function connected(p){
  return peerModes[p.n.trial.peers][1].includes(p.network)
}
function setReport(n,mode){
  n.trial.peers=mode
  const networks=peerModes[mode][1]
  // The Monero demo uses private connections for transaction relay only.
  n.waiting=mode==='none'||(n.ticker==='XMR'&&!networks.some(i=>i<2))
}
function cityOptions(countries=false){
  return Object.entries(vpnCities).map(([city,[,,country]])=>
    '<option value="'+city+'">'+city+(countries&&city!==country?', '+country:'')+'</option>').join('')
}
function vpnGroup(key,name){
  const row=(suffix,label,extra='')=>`<div class="color-row row">
    <label for="vpn-${key+suffix}">${label}</label>
    <select id="vpn-${key+suffix}" aria-label="${name} ${label}" data-vpn="${key+suffix}">${extra+cityOptions(true)}</select>
  </div>`
  return '<div class="vpn-pair">'+(key==='shared'?'':'<strong>'+name+'</strong>')+
    (liveMode?'':row('','IPv4')+row('6','IPv6','<option value="">Same as IPv4</option>'))+
    row('Backup','Fallback','<option value="">None · unlocated</option>')+'</div>'
}
function locationSettings(){
  return `<fieldset class="line-options vpn-options">
    <legend>${liveMode?'Node locations':'VPN locations'}</legend>
    ${liveMode?'<p>Orbit uses the collector’s reported location when available. Choose an optional fallback for nodes without a location.</p>':''}
    <button class="row" id="test-open" ${liveMode?'hidden':''}>${icon('M3 17l4-8 4 6 4-11 3 9h3')}Test locations &amp; peer activity</button>
    <label class="color-row row vpn-toggle">Show both IPv4 and IPv6 origins
      <input type="checkbox" id="split-ip" data-vpn="split">
    </label>
    <label class="color-row row">Priority<select data-vpn="preferred">
      <option value="0">IPv4 first</option><option value="1">IPv6 first</option>
    </select></label>
    <label class="color-row row split-only">Tor &amp; I2P lines<select id="private-via" data-vpn="privateVia">
      <option value="auto">Follow priority</option><option value="4">Prefer IPv4 marker</option><option value="6">Prefer IPv6 marker</option>
    </select></label>
    <p class="split-only">Tor and I2P use one marker for display. Their underlying IP version stays unknown.</p>
    <details class="failover">
      <summary>Fallback timing</summary>
      <label class="color-row row">Wait time<select data-vpn="delay">
        <option value="0">No wait</option><option value="10">10 seconds</option>
        <option value="30">30 seconds</option><option value="60">60 seconds</option>
        <option value="120">2 minutes</option>
      </select></label>
      <label class="color-row row vpn-toggle">Keep last location during wait<input type="checkbox" data-vpn="remember"></label>
      <p>If one lookup fails, Orbit uses the other location immediately. If both locations are lost, the last marker stays until the wait ends, then the fallback takes over. The same wait confirms a changed city in single view while the old source still works.</p>
    </details>
    <div class="line-modes">
      <label><input type="radio" name="vpnMode" value="shared"><span>Shared</span></label>
      <label><input type="radio" name="vpnMode" value="separate"><span>${liveMode?'Per coin':'Per node'}</span></label>
    </div>
    <div id="shared-vpn">${vpnGroup('shared','All nodes')}</div>
    <div id="node-vpns">${coinPrefs.map(n=>vpnGroup(n.ticker,n.name)).join('')}</div>
    <p ${liveMode?'hidden':''}>Locations only move the map pin. The node reports its own peer activity. To test Tor or I2P alone, select Bitcoin or Monero in Simulation.</p>
  </fieldset>`
}
function saveLocation(key,value){
  vpn[key]=value
  routePrefs.vpn=vpn
  clearPreview('vpn')
  saveDisplayPrefs()
  refreshOrigins([key])
}
function refreshOrigins(keys){
  if(liveMode)return hosted.live?.origins()
  for(const n of nodes){
    const prefix=vpn.vpnMode==='shared'?'shared':n.ticker
    if(keys.some(key=>key==='vpnMode'||key===prefix||key===prefix+'6')){
      n.trial.cities=['','']
      if(n.origin.family>=0)n.origin=null
    }
  }
  applyLocations()
}
function bindLocations(){
  $('#test-open').onclick=()=>{modal.close();showTest(true)}
  document.querySelectorAll('[data-vpn]').forEach(el=>{
    const key=el.dataset.vpn
    const check=el.type==='checkbox'
    if(check)el.checked=vpn[key]
    else el.value=vpn[key]
    el.onchange=()=>saveLocation(key,check?el.checked:typeof vpn[key]==='number'?Number(el.value):el.value)
  })
}
function testFamily(i){
  const name=i?'IPv6':'IPv4'
  return `<label class="test-family"><span>${name}</span>
    <select id="test-city-${i}" aria-label="${name} test location">
      <option value="" disabled>Mixed</option><option value="missing">No location</option>${cityOptions()}
    </select></label>`
}
const testLinks=['test','offline','missing','i2p']
function initLocations(){
  const testing=testLinks.includes(demo)
  for(const n of nodes){
    resetTest(n)
    if(demo==='test')n.trial.cities=['Miami','Amsterdam']
    if(demo==='missing'||demo==='offline'||(demo==='i2p'&&n.i===0))n.trial.cities=['missing','missing']
    if(demo==='offline')setReport(n,'none')
    if(demo==='i2p'&&n.i===0)setReport(n,'i2p')
    resolveNode(n)
  }
  $('#location-test').innerHTML=`<div class="test-controls">
    <div class="test-scope">
      <select id="test-target" aria-label="Test on"><option value="-1">All nodes</option>
      ${nodes.map(n=>'<option value="'+n.i+'">'+n.name+'</option>').join('')}</select>
      <label class="test-both"><input type="checkbox" id="test-split">Show both</label>
      <button id="test-reset" title="Restore saved cities and all simulated peers">Reset</button>
      <button id="test-hide" aria-label="Hide location test">${icon('M6 6l12 12M6 18L18 6')}</button>
    </div>
    ${testFamily(0)+testFamily(1)}
    <label class="test-family"><span>Node peers</span>
      <select id="test-peers" aria-label="Reported peers">
        <option value="" disabled>Mixed</option>
        ${Object.entries(peerModes).map(([key,[label]])=>'<option value="'+key+'">'+label+'</option>').join('')}
      </select></label>
  </div>
  <div class="test-result"><div id="test-summary" role="status"></div>
    <button id="skip-wait">Skip wait</button>
  </div>`
  $('#demo').onclick=()=>showTest($('#location-test').hidden)
  $('#location-note').onclick=()=>showTest(true)
  $('#test-hide').onclick=()=>showTest(false)
  $('#test-target').onchange=refreshTest
  $('#test-split').onchange=e=>saveLocation('split',e.target.checked)
  $('#test-reset').onclick=()=>{targets().forEach(resetTest);applyLocations()}
  $('#skip-wait').onclick=()=>applyLocations(targets())
  $('#test-peers').onchange=e=>{
    for(const n of targets())setReport(n,e.target.value)
    applyLocations()
  }
  for(const i of [0,1])$('#test-city-'+i).onchange=e=>{
    for(const n of targets())n.trial.cities[i]=e.target.value
    applyLocations()
  }
  $('#location-test').hidden=!testing
}
function targets(){
  const node=nodes[$('#test-target').value]
  return node?[node]:nodes
}
function showTest(open){
  $('#location-test').hidden=!open
  refreshTest()
}
function resultText(n,withPrivate){
  const {city,source,mismatch,remaining,target,anchors,status}=n.origin
  const parts=['<b>'+(city?city+' · ':'')+source+'</b>']
  if(mismatch)parts.push('<em>Different locations</em>')
  if(status.includes('unknown')){
    const which=status.every(s=>s==='unknown')?'Both lookups':status[0]==='unknown'?'IPv4 lookup':'IPv6 lookup'
    parts.push('<em>'+which+' failed</em>')
  }
  if(remaining)parts.push('<span>'+(target||'Unlocated')+' in '+remaining+'s</span>')
  const networks=peerModes[n.trial.peers][1]
  const names=networks.filter(i=>i>=2).map(i=>kinds[i]).join(' &amp; ')
  if(withPrivate&&names&&city)parts.push('<span>'+names+' drawn from '+anchors[2]+'</span>')
  if(!city&&networks.length)parts.push('<span>See traffic in Connections</span>')
  return parts.join('')
}
function refreshTest(){
  const closed=$('#location-test').hidden
  $('#demo').setAttribute('aria-expanded',String(!closed))
  const notices=active.filter(n=>n.origin.mismatch||n.origin.remaining||n.origin.status.includes('unknown')||n.trial.peers!=='all')
  const note=$('#location-note')
  note.hidden=!closed||!notices.length
  if(!note.hidden){
    const describe=n=>{
      const o=n.origin
      const label=o.mismatch?'Different IP locations':o.status.includes('unknown')?'Location lookup failed':o.remaining?'Checking location':''
      return [label,o.city,o.source,o.remaining?o.remaining+'s':'',n.trial.peers==='all'?'':peerModes[n.trial.peers][0]].filter(Boolean).join(' · ')
    }
    const label=describe(notices[0])
    note.textContent=notices.every(n=>describe(n)===label)?(active.length>notices.length?notices.map(n=>n.ticker).join(' / ')+' · ':'')+label:'Simulation active · '+notices.length+' nodes'
  }
  if(closed)return
  const group=targets()
  $('#test-split').checked=vpn.split
  const common=read=>group.every(n=>read(n)===read(group[0]))?read(group[0]):''
  for(const i of [0,1])$('#test-city-'+i).value=common(n=>n.origin.cities[i])
  const report=$('#test-peers')
  for(const opt of report.options){
    if(opt.value)opt.hidden=group.some(n=>n.i===2)&&peerModes[opt.value][1].every(i=>i>=2)&&opt.value!=='none'
  }
  report.value=common(n=>n.trial.peers)
  const same=group.every(n=>resultText(n,true)===resultText(group[0],true))
  $('#test-summary').innerHTML=(same?[group[0]]:group).map(n=>'<div>'+
    (same?'':'<strong style="color:'+n.color+'">'+n.ticker+'</strong>')+resultText(n,n.i!==2)+'</div>').join('')
  $('#skip-wait').hidden=!group.some(n=>n.origin.remaining)
}
function applyLocations(skip=[]){
  if(testLinks.includes(demo))clearPreview('vpn')
  for(const n of nodes)resolveNode(n,skip.includes(n))
  if(view<0&&routePrefs.groupBy==='location')drawSimulationCards()
  refreshConnections()
  refreshTest()
}
let locationTime=0
function tickLocations(){
  locationTime++
  if(!nodes.some(n=>n.origin.remaining))return
  let changed=false
  for(const n of nodes)if(n.origin.remaining){
    const previous=n.origin.city
    resolveNode(n)
    if(n.origin.city!==previous)changed=true
  }
  if(changed)refreshOrganizer()
  if(changed&&view<0&&routePrefs.groupBy==='location'){
    drawSimulationCards()
    refreshConnections()
  }
  refreshTest()
  if(!modal.open)return
  if(detail)updatePeerOrigin()
  if($('#list'))document.querySelectorAll('[data-peer]').forEach(el=>{
    const p=peers.find(p=>p.id===el.dataset.peer)
    el.textContent=vpnFor(p.n,p.network)||'Unlocated'
  })
}
