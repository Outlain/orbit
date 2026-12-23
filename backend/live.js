// The server loads this script only on the authenticated live page. No demo
// samples are created here. A fresh stream always starts from a quiet baseline.
;(() => {
  if(!liveMode)return

  const escape=value=>String(value??'—').replace(/[&<>"']/g,c=>({
    '&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'
  })[c])
  const field=(label,value)=>line(label,escape(value))
  const number=value=>value==null?'—':fmt(value)
  const pretty=key=>key?.replaceAll('_',' ')
  const setText=(el,value)=>{if(el.textContent!==String(value))el.textContent=value}
  const age=time=>{
    const stamp=Date.parse(time)
    if(!Number.isFinite(stamp)||stamp<=0)return '—'
    return ageText(Math.max(0,Math.floor((Date.now()-stamp)/1000)))
  }
  function duration(seconds){
    if(seconds==null)return '—'
    if(seconds>=86400)return Math.floor(seconds/86400)+'d '+Math.floor(seconds%86400/3600)+'h'
    if(seconds>=3600)return Math.floor(seconds/3600)+'h '+Math.floor(seconds%3600/60)+'m'
    return seconds>=60?Math.floor(seconds/60)+'m':seconds+'s'
  }
  function scaled(value,units){
    if(value==null)return '—'
    let n=Number(value),i=0
    if(!Number.isFinite(n))return '—'
    while(n>=1000&&i<units.length-1){n/=1000;i++}
    return n.toLocaleString('en-US',{maximumFractionDigits:n>=100?0:2})+' '+units[i]
  }
  const bytes=value=>scaled(value,['B','kB','MB','GB','TB','PB'])
  const hashrate=value=>scaled(value,['H/s','kH/s','MH/s','GH/s','TH/s'])
  const states={synced:'Synced',syncing:'Syncing',waiting:'Waiting',unknown:'Unknown'}
  const scopes={blocks_undo:'Blocks and undo',database:'Database',data_dir:'Ledger data',unknown:'Storage'}
  const networks=['ipv4','ipv6','tor','i2p']
  const networkLabel=p=>kinds[p.network]||'Unknown'
  let stream,feed='Connecting',panelPeer,lastEvent=0,locationChange=false
  const byID=new Map()

  // Use different keys for cities sharing a name. Keep GPS data independent of
  // the menu's manually selected fallback presets. A country center is approximate.
  function position(kind,location){
    if(kind===2||kind===3)return {k:kind}
    if(!location||kind<0)return {k:4}
    const {lon:x,lat:y,city,country,precision}=location
    const coords=Number.isFinite(x)&&Number.isFinite(y)&&Math.abs(x)<=180&&Math.abs(y)<=90
    if(coords&&precision==='city'&&city)return {k:kind,x,y,name:city}
    if(/^[A-Z]{2}$/.test(country)){
      if(Object.hasOwn(countryCenters,country))return locate(kind,null,country)
      if(coords)return {k:kind,x,y,name:countryNames.of(country),countryOnly:true}
    }
    return {k:4}
  }
  function originKey(family){
    const pin=position(0,family?.location)
    if(pin.k===4)return ''
    return JSON.stringify([pin.x,pin.y,pin.name+(pin.countryOnly?' · approx.':'')])
  }
  function point(key){
    if(!key)return [null,null,'Unlocated']
    if(Object.hasOwn(vpnCities,key))return [...vpnCities[key].slice(0,2),key]
    return JSON.parse(key)
  }
  function origin(n){
    const src=n.snapshot?.origin
    const cities=[originKey(src?.ipv4),originKey(src?.ipv6)]
    const status=cities.map(c=>c?'up':'unknown')
    const fallback=baseLocations(n).fallback
    const prior=n.origin?.city
    n.origin=resolveOrigin({...vpn,cities,status,fallback},n.origin,Math.floor(Date.now()/1000))
    if(prior!==n.origin.city)locationChange=true
  }
  function origins(){for(const n of nodes)origin(n)}

  // Counters can exceed the exact integer range of Number. Convert only a
  // positive difference to Number for dot sizing. A reset establishes a baseline.
  function change(before,now){
    if(before==null||now==null||before===now)return 0
    const diff=BigInt(now)-BigInt(before)
    return diff>0n?Number(diff):0
  }
  function updatePeers(n,items,continuous){
    const prev=n.connections,next=new Map()
    for(const entry of items||[]){
      const network=networks.indexOf(entry.network)
      const old=continuous&&prev.get(entry.id)
      const p=old&&old.network===network?old:{n,network,id:entry.id}
      const rx=change(p.rx,entry.rx_bytes),tx=change(p.tx,entry.tx_bytes)
      const pin=position(network,entry.location)
      p.name=pin.name||kinds[pin.k]
      p.k=pin.k;p.x=pin.x;p.y=pin.y;p.countryOnly=pin.countryOnly
      p.rx=entry.rx_bytes;p.tx=entry.tx_bytes
      p.age=entry.age_s;p.latency=entry.latency_ms
      p.origin=entry.direction==='inbound'?'Inbound':entry.direction==='outbound'?'Outbound':'Unknown'
      next.set(p.id,p)
      if((view<0?nodeShown(n):view===n.i)&&p.k!==4&&vpnFor(n,network)){
        if(rx)pulses.push({p,tx:false,bytes:rx,start:dotClock})
        if(tx)pulses.push({p,tx:true,bytes:tx,start:dotClock})
      }
    }
    n.connections=next
  }
  function updateNode(n,row){
    const report=row.snapshot
    const online=!!(row.online&&report&&report.app.rpc_status!=='unreachable')
    const continuous=online&&!n.waiting&&report.session_id===n.snapshot?.session_id&&
      Date.parse(row.last_seen)-Date.parse(n.lastSeen)<22000
    const tip=report?.recent?.[0]
    n.animate=!!(continuous&&tip&&n.recent[0]&&n.recent[0].hash!==tip.hash)
    n.snapshot=report
    n.waiting=!online
    n.connected=row.connected
    n.paused=row.state==='paused'
    n.lastSeen=row.last_seen
    n.effective=row.effective_ms
    n.poll=row.poll_ms
    n.recent=report?.recent||[]
    n.peerCount=online?report.peers.total:null
    n.height=report?.chain.height
    n.software=report?.app.name||n.profile.name
    n.size=bytes(report?.chain.storage_bytes)
    origin(n)
    updatePeers(n,online?report.peers.items:[],continuous)
  }
  function status(n){
    if(n.paused)return 'Paused'
    if(!n.waiting)return states[n.snapshot.chain.state]||'Unknown'
    if(feed!=='Live')return feed
    return n.connected?'Awaiting node':'Offline'
  }
  function receive(rows,changedIDs,resetIDs){
    feed='Live'
    lastEvent=performance.now()
    const roster=rows.filter(row=>coinPrefs.some(c=>c.ticker===row.coin))
    const changed=roster.length!==nodes.length||roster.some(({id,name,coin},i)=>
      id!==nodes[i].id||name!==nodes[i].name||coin!==nodes[i].ticker)
    if(changed){
      const previous=new Map(byID)
      nodes.length=pages.length=0
      byID.clear()
      for(const row of roster){
        const profile=coinPrefs.find(c=>c.ticker===row.coin)
        const n=previous.get(row.id)||{id:row.id,connections:new Map(),recent:[],waiting:true}
        Object.assign(n,{name:row.name,profile,ticker:profile.ticker,kind:profile.kind,i:nodes.length})
        nodes.push(n)
        byID.set(row.id,n)
        pages.push('#node-'+encodeURIComponent(row.id).toLowerCase())
      }
      view=pages.indexOf(location.hash.toLowerCase())
      if(panelPeer&&!byID.has(panelPeer.n.id)){
        panelPeer=null
        if($('#live-peer'))modal.close()
      }
    }
    if(!changed&&changedIDs?.size===0)return
    for(const row of roster){
      if(!changed&&changedIDs&&!changedIDs.has(row.id))continue
      const n=byID.get(row.id)
      if(resetIDs?.has(row.id))n.waiting=true
      updateNode(n,row)
    }
    if(changed){
      render()
      refreshOrganizer()
    }else refresh(changedIDs)
  }
  function disconnect(message){
    feed=message
    pulses=[]
    for(const n of nodes){
      n.connections.clear()
      n.peerCount=null
      n.waiting=true
      n.animate=false
    }
    refresh()
  }
  function subscribe(){
    stream?.close()
    lastEvent=performance.now()
    if(document.hidden){disconnect('Paused');return}
    const events=stream=orbitFeed((rows,changedIDs,resetIDs)=>{
      if(events===stream&&!document.hidden)receive(rows,changedIDs,resetIDs)
    },()=>{
      if(events===stream)disconnect('Reconnecting')
    },()=>location.reload())
  }

  // Reuse the simulator's cube art and gesture handling. Only reported blocks
  // are shown. A chain replacement at the same height also changes the hash.
  function blockLabel(b){
    if(b.size_bytes!=null)return bytes(b.size_bytes)
    if(b.tx_count!=null)return number(b.tx_count)+' tx'
    return ''
  }
  function blockDetails(n,b){
    const ledger=n.ticker==='XRP'
    const data=field(ledger?'Ledger index':'Block height',number(b.height))+
      field('Transactions',number(b.tx_count))+field('Age',age(b.time))+
      (b.size_bytes!=null?field('Block size',bytes(b.size_bytes)):'')+
      (b.weight_bytes!=null?field('Block weight',bytes(b.weight_bytes)):'')+
      (b.weight_units!=null?field('Weight units',number(b.weight_units)):'')+
      field('Reported by',n.name)+
      '<p>Hash</p><code class="live-hash">'+escape(b.hash)+'</code>'+
      '<p>The animation marks the arrival of a report from this node.</p>'
    openPanel(ledger?'Validated ledger':'Block details',data)
  }
  function updateBlocks(n){
    const track=$('.block-track')
    const current=n.recent.map(b=>b.hash).join(',')
    if(current!==$('.cards').dataset.recent){
      const follow=!track||atTip(track)
      const old=track&&!follow&&[...track.children].find(el=>el.offsetLeft>=track.scrollLeft)
      const offset=old&&old.offsetLeft-track.scrollLeft
      $('.cards').dataset.recent=current
      if(n.recent.length){
        showBlocks(n)
        const next=$('.block-track')
        if(old){
          const same=[...next.children].find(el=>el.dataset.hash===old.dataset.hash)
          if(same)next.scrollLeft=same.offsetLeft-offset
        }else if(n.animate&&follow)validateTip(n,true)
      }else $('.cards').innerHTML='<p class="live-empty">No recent items reported.</p>'
    }
    $('#replay').hidden=!n.recent.length||n.waiting
    if(n.waiting)$('.validating')?.classList.remove('validating')
    n.animate=false
    refreshAges(n)
  }
  function updateIndividual(n){
    const report=n.snapshot
    const progress=report?.chain.progress
    setText($('#identity small'),[n.software,report?.network].filter(Boolean).join(' · '))
    setText($('.runtime'),n.waiting?'Last report · '+age(n.lastSeen):
      report.app.uptime_s==null?'Uptime unavailable':'Running for '+duration(report.app.uptime_s))
    $('.runtime').classList.toggle('is-down',n.waiting)
    setText($('#storage'),n.waiting?'Last height · '+number(n.height):
      (scopes[report.chain.storage_scope]||'Storage')+' · '+n.size)
    setText($('.sync'),status(n)+(n.waiting||progress==null?'':' · '+(progress*100).toFixed(2)+'%'))
    const m=report?.mining
    const src=m?.xmrig||m?.p2pool||m?.builtin
    const mine=$('#miner')
    mine.hidden=!mining||!src||n.waiting
    if(!mine.hidden){
      const speed=m.xmrig?.state==='active'?m.xmrig.hashrate_10s:
        m.p2pool?.state==='active'?m.p2pool.hashrate_15m:m.builtin?.active?m.builtin.hashrate_hs:null
      setText(mine,speed==null?'Mining':hashrate(speed))
    }
    updateBlocks(n)
  }
  function updateCard(card,n){
    setText(card.querySelector('small'),n.waiting?'Last report · '+age(n.lastSeen):n.software)
    setText(card.querySelector('.ok'),status(n))
    card.classList.toggle('is-down',n.waiting)
    const fields=card.querySelectorAll('.data b')
    setText(fields[0],number(n.height))
    setText(fields[1],number(n.peerCount))
    setText(fields[2],n.size)
    const strip=card.querySelector('.strip')
    const key=n.recent.map(b=>b.hash).join(',')
    if(strip.dataset.key!==key){
      strip.dataset.key=key
      strip.innerHTML=n.recent.map((b,i)=>'<span class="block" style="opacity:'+(1-i*.055)+'" title="'+number(b.height)+'"></span>').reverse().join('')
      if(!n.recent.length)strip.textContent='No recent items'
    }
    n.animate=false
  }
  function updateOverview(changedIDs){
    const reporting=nodes.filter(n=>!n.waiting)
    const total=reporting.reduce((sum,n)=>sum+Number(n.snapshot.chain.storage_bytes),0)
    const complete=reporting.length&&reporting.every(n=>n.snapshot.chain.storage_bytes!=null)
    const limited=active.some(n=>!n.waiting&&n.snapshot.peers.detail!=='complete')||shown.some(p=>p.origin==='Unknown')
    const stats=[complete?bytes(total):'—',...['Inbound','Outbound'].map(direction=>{
      const count=shown.filter(p=>p.origin===direction).length
      if(!active.some(n=>!n.waiting)||(!count&&limited))return '—'
      return (limited?'≥ ':'')+number(count)
    })]
    $('.stats').querySelectorAll('b').forEach((el,i)=>setText(el,stats[i]))
    setText($('#health'),feed!=='Live'?feed+'…':!nodes.length?'Ready to pair':
      reporting.length+' of '+nodes.length+' nodes reporting')
    $('#health').classList.toggle('is-down',feed!=='Live'||reporting.length!==nodes.length)
    if(locationChange&&routePrefs.groupBy==='location'&&nodes.some(n=>n.cardGroup!==nodeLocation(n))){
      drawLiveCards()
      changedIDs=null
    }
    for(const n of nodes){
      if(!changedIDs||changedIDs.has(n.id))updateCard(n.card,n)
    }
    if(!nodes.length){
      const empty=$('.live-empty')
      empty.hidden=feed!=='Live'
      if(!empty.hidden)empty.querySelector('button').onclick=()=>$('#manage').click()
    }
  }
  function refresh(changedIDs){
    shown=active.flatMap(n=>[...n.connections.values()])
    pulses=pulses.filter(({p})=>p.n.connections.get(p.id)===p).slice(-2000)
    const reporting=active.filter(n=>!n.waiting)
    const missingRows=reporting.reduce((sum,n)=>sum+Math.max(0,(n.peerCount??0)-n.connections.size),0)
    const listed=shown.length+missingRows
    const partial=!reporting.length||reporting.some(n=>n.peerCount==null)
    const ringCount=partial?(listed?number(listed)+'+':'—'):number(listed)
    const breakdown=[ringCount,missingRows,...kinds.map((_,i)=>shown.filter(p=>p.k===i).length)].join(',')
    if($('.ring').dataset.breakdown!==breakdown){
      $('.ring').dataset.breakdown=breakdown
      drawBreakdown(ringCount,view<0,missingRows)
    }
    const note=$('#location-note')
    const missing=active.filter(n=>!n.waiting&&n.peerCount&&!n.origin.city).length
    const limited=!missingRows&&reporting.some(n=>n.snapshot.peers.detail!=='complete')
    const unlocated=shown.length&&shown.every(p=>p.k===4)
    note.hidden=!missing&&!limited&&!unlocated
    if(!note.hidden){
      setText(note,missing?'Missing origin for '+missing+(missing===1?' node':' nodes')+' · Choose a fallback in Settings':
        limited?'Limited peer details · View reports':'No peer locations · View connections')
      note.onclick=missing?()=>$('#settings').click():limited?insights:()=>list()
    }
    if(view<0)updateOverview(changedIDs)
    else updateIndividual(nodes[view])
    if(locationChange){
      locationChange=false
      refreshOrganizer()
    }
  }
  function render(){
    renderRoster()
    const n=nodes[view]
    pulses=[]
    disconnectTrack()
    showTools(false)
    document.body.classList.toggle('individual',!!n)
    document.title=(n?n.name:'All nodes')+' · Live • Orbit'
    document.body.style.setProperty('--accent',n?.color||'#b69aff')
    document.body.style.setProperty('--globe',n?.color||routePrefs.globe)
    $('#kicker').textContent='Live network'
    $('.title h1').textContent='All nodes'
    $('#note').textContent=nodes.length+(nodes.length===1?' node':' nodes')
    $('.section h2').textContent=n?(n.ticker==='XRP'?'Latest ledgers':'Latest blocks'):'Node activity'
    $('#identity').innerHTML=n?coin(n.i)+'<div><h1>'+escape(n.name)+'</h1><small></small></div>':''
    $('.stats').innerHTML=['Storage','Inbound','Outbound'].map(s=>'<div><small>'+s+'</small><b></b></div>').join('')
    delete $('.ring').dataset.breakdown
    delete $('.cards').dataset.recent
    $('.cards').replaceChildren()
    if(!n)drawLiveCards()
    refresh()
  }
  function drawLiveCards(){
    if(!nodes.length){
      $('.cards').innerHTML='<div class="live-empty panel"><strong>Connect your first node</strong><p>Pair a collector to see its real peers and blocks here.</p><button class="pill">Manage nodes</button></div>'
      return
    }
    activityCards(node=>'<button class="card" data-index="'+node.i+'" style="--coin:'+node.color+'">'+
        '<div class="row"><div class="flex">'+coin(node.i)+'<div><strong>'+escape(node.name)+'</strong><small></small></div></div>'+
        '<span class="ok"></span></div><div class="data">'+[node.ticker==='XRP'?'Ledger':'Height','Peers','Storage']
          .map(k=>'<div><small>'+k+'</small><b></b></div>').join('')+'</div><div class="strip"></div></button>')
    document.querySelectorAll('.cards .card').forEach(card=>{
      const n=nodes[card.dataset.index]
      n.card=card
      n.cardGroup=nodeLocation(n)
    })
  }
  function peerValues(p){
    const connected=byID.get(p.n.id)===p.n&&p.n.connections.get(p.id)===p
    const location=p.k===4?'Unlocated':p.k>=2?'Private route':p.countryOnly?'Country estimate':'City estimate'
    return field('Node',p.n.name)+field('Connection',connected?'Active':'Closed or unavailable')+
      field('Network',networkLabel(p))+field('Initiated',p.origin)+field('Peer location',location)+
      field('Map origin',point(vpnFor(p.n,p.network))[2])+
      field('Received',bytes(p.rx))+field('Sent',bytes(p.tx))+field('Age',duration(p.age))+
      field('Latency',p.latency==null?'—':number(p.latency)+' ms')+
      '<p>'+(p.k===4?'No location is available for this connection.':
        p.k>=2?'Private markers are symbolic. The route does not identify a destination or IP family.':
        'Peer locations are approximate.')+' Totals reflect this connection’s last reported byte counters.</p>'
  }
  function peer(p){
    panelPeer=p
    openPanel(p.name,'<div id="live-peer">'+peerValues(p)+'</div><button class="pill" id="back">All peers</button>')
    $('#back').onclick=()=>list()
  }
  function peerList(){
    const group=$('#live-filter').selectedIndex-1
    const arr=shown.filter(p=>group===kinds.length?p.countryOnly:group<0||p.k===group)
    const unavailable=active.some(n=>n.waiting||n.snapshot?.peers.detail!=='complete')
    $('#live-count').textContent=number(arr.length)+' listed'+(unavailable?' · details limited':'')
    const container=$('#list')
    const key=JSON.stringify(arr.map(p=>[p.n.id,p.n.snapshot.session_id,p.id,p.name,p.origin,p.network]))
    if(container.dataset.list===key)return
    container.dataset.list=key
    const scroll=container.scrollTop
    container.innerHTML=arr.map(p=>'<button class="line row peer-row"><span>'+escape(p.name)+
      '<small>'+escape(p.n.name)+' · '+networkLabel(p)+(p.countryOnly?' · Country only':'')+'</small></span>'+
      '<span>'+p.origin+'</span></button>').join('')||'<p>No connections reported in this group.</p>'
    container.scrollTop=scroll
    container.querySelectorAll('button').forEach((el,i)=>el.onclick=()=>{
      const p=arr[i]
      peer(p.n.connections.get(p.id)||p)
    })
  }
  function list(k=-1){
    openPanel('Connections','<div class="row"><select aria-label="Network" id="live-filter">'+
      ['All networks',...kinds,'Country only'].map((s,i)=>'<option '+(i===k+1?'selected':'')+'>'+s+'</option>').join('')+
      '</select><small>Connection origin</small></div><p id="live-count"></p><div id="list"></div>')
    $('#live-filter').onchange=peerList
    peerList()
  }
  function miningFields(sources){
    if(!mining||!sources)return ''
    const {xmrig:x,p2pool:p,builtin:b}=sources
    let html=''
    if(x)html+='<h3>XMRig</h3>'+field('Status',x.state)+field('Mode',x.mode)+field('Version',x.version)+
      field('Uptime',duration(x.uptime_s))+field('10 seconds',hashrate(x.hashrate_10s))+
      field('1 minute',hashrate(x.hashrate_60s))+field('15 minutes',hashrate(x.hashrate_15m))+
      field('Accepted / rejected',number(x.accepted)+' / '+number(x.rejected))
    if(p)html+='<h3>P2Pool</h3>'+field('Status',p.state)+field('Last sample',age(p.sampled_at))+
      field('Miners',number(p.miners))+field('15 minutes',hashrate(p.hashrate_15m))+
      field('1 hour',hashrate(p.hashrate_1h))+field('24 hours',hashrate(p.hashrate_24h))+
      field('Found / failed shares',number(p.shares_found)+' / '+number(p.shares_failed))
    if(b)html+='<h3>Built-in mining</h3>'+field('Mining',b.active==null?'—':b.active?'Active':'Idle')+
      field('Hashrate',hashrate(b.hashrate_hs))+field('Threads',number(b.threads))
    return html
  }
  function coinFields(s){
    const m=s.metrics
    if(!m)return ''
    if(s.coin==='BTC')return field('Headers',number(m.headers))+field('Mempool transactions',number(m.mempool_txs))+
      field('Mempool virtual bytes',number(m.mempool_vbytes))+field('Mempool memory',bytes(m.mempool_memory_bytes))+
      field('Estimated fee',m.fee_sat_vb==null?'—':number(m.fee_sat_vb)+' sat/vB')+
      field('Fee target in blocks',number(m.fee_target_blocks))+field('Pruned',m.pruned==null?'—':m.pruned?'Yes':'No')
    if(s.coin==='XMR')return field('Chain length',number(m.chain_length))+field('Target length',number(m.target_length))+
      field('Transaction pool',number(m.pool_txs))+(m.untrusted?'<p>Reported through a bootstrap node.</p>':'')+miningFields(s.mining)
    return field('Server state',m.server_state)+field('Stored ledgers',m.complete_ledgers)+
      field('Trusted validators',number(m.trusted_validators))+field('Quorum',number(m.quorum))+
      field('Proposers',number(m.proposers))+field('Convergence',m.convergence_s==null?'—':number(m.convergence_s)+' s')+
      field('Base fee',m.base_fee_xrp==null?'—':m.base_fee_xrp+' XRP')
  }
  function reports(){
    return (view<0?nodes:active).map(n=>{
      const s=n.snapshot
      let html='<h3 style="color:'+n.color+'">'+escape(n.name)+'</h3>'+
        field('Status',status(n))+field('Last report',age(n.lastSeen))+
        field('Polling target',(n.poll||routePrefs.pollMs)+' ms')+
        field('Effective interval',n.waiting||!n.effective?'—':n.effective+' ms')
      if(!s)return html+'<p>Waiting for the first report.</p>'
      if(n.waiting)html+='<p>Last known values. The node is not currently reporting.</p>'
      html+=field('Software',[s.app.name,s.app.version].filter(Boolean).join(' '))+
        field('Network',s.network)+field('Uptime',duration(s.app.uptime_s))+
        field(n.ticker==='XRP'?'Validated ledger':'Block height',number(n.height))+
        field(scopes[s.chain.storage_scope]||'Storage',n.size)+
        field('Reported peers',number(s.peers.total))+field('Peer details',s.peers.detail)+
        field('Node received',bytes(s.traffic.rx_bytes))+field('Node sent',bytes(s.traffic.tx_bytes))+
        field('Origin',point(n.origin.city)[2]+' · '+n.origin.source)
      if(n.origin.mismatch)html+=field('IPv4 lookup',point(originKey(s.origin.ipv4))[2])+
        field('IPv6 lookup',point(originKey(s.origin.ipv6))[2])
      if(n.origin.remaining)html+=field('Confirming change',n.origin.remaining+' s')
      if(s.issues.length)html+='<p class="live-warning">'+s.issues.map(x=>escape(pretty(x))).join(' · ')+'</p>'
      return html+coinFields(s)
    }).join('')||'<p>No collectors are currently registered. Use Manage to pair one.</p>'
  }
  function insights(){
    openPanel('Live insights','<div id="live-reports">'+reports()+'</div>')
  }
  hosted.live={render,origins,point,age,peer,list,insights,blockLabel,blockDetails}
  $('#demo').onclick=insights
  render()
  subscribe()
  document.addEventListener('visibilitychange',subscribe)
  window.addEventListener('pagehide',()=>stream?.close())
  setInterval(()=>{
    if(document.hidden)return
    // The server sends a heartbeat every ten seconds. An open socket can
    // silently lose connectivity before the browser signals a network error.
    if(performance.now()-lastEvent>25000){
      disconnect('Reconnecting')
      subscribe()
    }
    origins()
    refresh()
    if(!modal.open)return
    if(panelPeer&&$('#live-peer'))$('#live-peer').innerHTML=peerValues(panelPeer)
    if($('#live-filter'))peerList()
    if($('#live-reports'))$('#live-reports').innerHTML=reports()
  },1000)
})()
