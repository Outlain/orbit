// The management dialog is loaded only on authenticated pages.
;(()=>{
  const box=document.createElement('dialog')
  box.id='orbit-manager'
  box.setAttribute('aria-labelledby','manager-title')
  document.body.append(box)
  const q=selector=>box.querySelector(selector)
  const safe=value=>String(value??'').replace(/[<>"'&]/g,c=>'&#'+c.charCodeAt(0)+';')
  const when=stamp=>stamp?new Date(stamp).toLocaleString():'No reports yet'
  const volume=bytes=>{
    if(bytes==null)return '—'
    const i=Math.min(4,Math.floor(Math.log2(Math.max(1,bytes))/10))
    return (bytes/1024**i).toLocaleString(undefined,{maximumFractionDigits:1})+' '+['B','KiB','MiB','GiB','TiB'][i]
  }
  let generation=0, tab='Nodes', currentID='', hours=24
  function fail(err){
    if(q('#manage-error'))q('#manage-error').textContent=err.message||'Cannot reach Orbit. Try again.'
  }
  async function api(path,body){
    const options=body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{}
    const res=await fetch('/api/'+path,options)
    if(res.status===401){location.reload();throw Error('Sign in again.')}
    if(!res.ok)throw Error(await res.text())
    return res.json()
  }
  function shell(){
    box.innerHTML='<div class="row"><h2 id="manager-title">Manage Orbit</h2><button class="icon" aria-label="Close management" id="manage-close">✕</button></div>'+
      '<div class="manager-tabs">'+['Nodes','History','Backups'].map(name=>'<button aria-pressed="'+(name===tab)+'">'+name+'</button>').join('')+'</div>'+
      '<section id="manage-body"><p>Loading…</p></section><div id="manage-error" role="alert"></div>'
    q('#manage-close').onclick=()=>box.close()
    box.querySelectorAll('.manager-tabs button').forEach(button=>button.onclick=()=>{tab=button.textContent;load()})
  }
  async function load(){
    const active=++generation
    shell()
    if(tab==='Backups'){backups();return}
    try{
      const data=await api('nodes')
      if(active!==generation)return
      if(tab==='Nodes')registrations(data)
      else await historyView(data.nodes,active)
      if(data.storage_error)fail(Error('History write failed. Check the volume and available space.'))
    }catch(err){if(active===generation)fail(err)}
  }
  function registrations({nodes,geo}){
    const form='<form id="pairing"><h3>Pair a collector</h3><div class="manager-inputs"><label>Node name<input name="name" required maxlength="48" placeholder="Bitcoin one" autocomplete="off"></label>'+
      '<label>Network<select name="coin"><option value="BTC">Bitcoin</option><option value="XMR">Monero</option><option value="XRP">XRP Ledger</option></select></label></div>'+
      '<button class="primary">Create pairing code</button></form><section id="invite" hidden></section>'
    q('#manage-body').innerHTML='<div class="row"><h3>Collectors · '+nodes.length+'</h3><button id="manage-refresh">Refresh</button></div>'+
      (nodes.length?nodes.map((n,i)=>{
        const state=n.state!=='active'?n.state:n.online?'online':n.connected?'node unavailable':'disconnected'
        return '<article><div class="row"><strong>'+safe(n.name)+' <small>'+safe(n.coin)+'</small></strong><span class="'+(n.online?'ok':'muted')+'">'+safe(state)+'</span></div>'+
          '<small>Last reading · '+safe(when(n.last_seen))+'</small><small>Certificate expires · '+safe(when(n.expires))+'</small>'+
          (n.state==='revoked'?'':'<label class="row">Polling<select class="node-poll" data-i="'+i+'">'+[0,100,250,500,1000,2000].map(ms=>'<option value="'+ms+'"'+(n.poll_ms===ms?' selected':'')+'>'+(ms?ms+' ms':'Use live settings')+'</option>').join('')+'</select></label>'+
          '<div class="row"><small>'+(n.connected&&n.effective_ms?'Current · '+n.effective_ms+' ms':'No active sample')+'</small><div class="flex">'+
          '<button data-i="'+i+'" data-action="'+(n.state==='active'?'pause':'resume')+'">'+(n.state==='active'?'Pause':'Resume')+'</button>'+
          '<button data-i="'+i+'" data-action="revoke">Revoke</button></div></div>')+'</article>'
      }).join(''):'<p>Connect an agent on each node VM. The dashboard will open in live mode after the first pairing.</p>')+
      form+'<p class="geo-note">'+(geo?'Local location database loaded.':'No local location database. Direct peers without a location stay in Connections. Mount a City or Country MMDB file to place them on the map.')+'</p>'
    q('#manage-refresh').onclick=load
    async function action(el,action,poll_ms){
      const n=nodes[Number(el.dataset.i)]
      if(action==='revoke'&&!confirm('Revoke access for '+n.name+'? Reconnecting will require a new pairing code.'))return
      el.disabled=true
      try{await api('node',{id:n.id,action,poll_ms});load()}catch(err){fail(err);el.disabled=false}
    }
    box.querySelectorAll('[data-action]').forEach(b=>b.onclick=()=>action(b,b.dataset.action))
    box.querySelectorAll('.node-poll').forEach(b=>b.onchange=()=>action(b,'poll',Number(b.value)))
    q('#pairing').onsubmit=async e=>{
      e.preventDefault()
      const form=e.currentTarget,output=q('#invite')
      form.querySelector('button').disabled=true
      try{
        const data=await api('invite',Object.fromEntries(new FormData(form)))
        form.hidden=true
        output.hidden=false
        output.innerHTML='<h3>Single-use pairing code</h3><code id="pair-code">'+safe(data.code)+'</code>'+
          '<small>Expires '+safe(when(data.expires))+'</small><p>On the node VM, verify this collector CA fingerprint before entering the code. Keep both out of public reports.</p>'+
          '<code id="pair-pin">'+safe(data.fingerprint)+'</code><button class="primary">Done</button>'
        output.querySelector('button').onclick=load
        output.scrollIntoView({block:'nearest'})
      }catch(err){form.querySelector('button').disabled=false;fail(err)}
    }
  }

  async function historyView(nodes,active){
    if(!nodes.length){q('#manage-body').innerHTML='<h3>30-day history</h3><p>Pair a collector to start recording one summary per minute. Simulated activity is excluded.</p>';return}
    if(!nodes.find(n=>n.id===currentID))currentID=nodes[0].id
    q('#manage-body').innerHTML='<div class="manager-inputs"><label>Collector<select id="hist-node">'+nodes.map(n=>'<option value="'+safe(n.id)+'">'+safe(n.name)+'</option>').join('')+'</select></label>'+
      '<label>Period<select id="hist-time"><option value="1">Last hour</option><option value="24">24 hours</option><option value="168">7 days</option><option value="720">30 days</option></select></label></div><div id="trend"><p>Reading history…</p></div>'
    q('#hist-node').value=currentID;q('#hist-time').value=hours
    q('#hist-node').onchange=e=>{currentID=e.target.value;load()}
    q('#hist-time').onchange=e=>{hours=Number(e.target.value);load()}
    const {samples,bucket_seconds:step}=await api('history?id='+encodeURIComponent(currentID)+'&hours='+hours)
    if(active!==generation)return
    if(!samples.length){q('#trend').innerHTML='<p>No completed samples for this period. Orbit saves the first summary at the next minute boundary after a successful reading.</p>';return}
    const latest=samples.at(-1),start=Math.floor(Date.now()/1000/step)*step-hours*3600
    const sum=key=>samples.reduce((a,p)=>p[key]==null?a:(a||0)+p[key],null)
    let peak=1
    for(const p of samples)if(p.seconds>0)peak=Math.max(peak,p.rx/p.seconds,p.tx/p.seconds)
    const chart=['rx','tx'].map((key,i)=>{
      let path='',prior=null
      for(const p of samples){
        if(!p.seconds||p[key]==null){prior=null;continue}
        const x=6+548*(p.time-start)/(hours*3600),y=141-125*p[key]/p.seconds/peak
        path+=(p.time-prior===step?'L':'M')+x+' '+y+'h.1'
        prior=p.time
      }
      return '<path stroke="'+(i?'#62dcb7':'#ba9bff')+'" d="'+path+'"/>'
    }).join('')
    const fact=(label,value)=>'<div class="row"><span>'+label+'</span><strong>'+safe(value??'—')+'</strong></div>'
    q('#trend').innerHTML='<div class="row totals"><div>Received<strong>'+volume(sum('rx'))+'</strong></div><div>Sent<strong>'+volume(sum('tx'))+'</strong></div></div>'+
      '<small>Peak '+volume(peak===1&&sum('rx')==null?null:peak)+'/s</small><svg class="trend-plot" viewBox="0 0 560 150" role="img" aria-label="Receive and send rates in the selected period"><path stroke="#ffffff16" d="M6 16H554M6 78H554M6 141H554"/>'+chart+'</svg>'+
      '<div class="row"><small>'+hours+' hours ago</small><small>Now</small></div><p>Gaps mean missing measurements. Observed peer totals can omit traffic from connections that already closed.</p>'+
      '<article><h3>Last reading</h3><small>'+safe(when(latest.time*1000))+' · '+step/60+' min bucket</small>'+
      fact('Chain',latest.state)+fact('Height',latest.height)+fact('Peers',latest.peers)+fact('IPv4 / IPv6',latest.v4+' / '+latest.v6)+fact('Tor / I2P',latest.tor+' / '+latest.i2p)+
      fact('Pool transactions',latest.pool)+fact('XMRig H/s',latest.hashrate)+fact('Traffic source',latest.source||'Unavailable')+'</article>'
  }

  function backups(){
    q('#manage-body').innerHTML='<div class="row"><h3>Encrypted backup</h3><button id="archive-switch">Restore instead</button></div>'+
      '<p id="archive-note"></p><form id="archive-form"><label>Current dashboard key<input type="password" name="key" autocomplete="off" required></label>'+
      '<label>Backup passphrase<input type="password" autocomplete="new-password" name="passphrase" minlength="16" required placeholder="At least 16 characters"></label>'+
      '<label id="include"><input type="checkbox" name="history" checked> Include 30-day history</label>'+
      '<label hidden id="restore-file">Encrypted archive<input type="file" name="archive" accept=".age"></label>'+
      '<button class="primary" type="submit">Download encrypted backup</button></form>'
    const form=q('#archive-form'),toggle=q('#archive-switch'),submit=form.querySelector('button')
    let restoring=false
    function update(){
      toggle.textContent=restoring?'Create instead':'Restore instead'
      q('#include').hidden=restoring
      q('#restore-file').hidden=!restoring
      form.elements.archive.required=restoring
      submit.textContent=restoring?'Restore on this dashboard':'Download encrypted backup'
      q('#archive-note').textContent=restoring?'Use a fresh volume. Restored collectors stay paused until you review them. This server keeps its current dashboard key and browser certificate.':'Includes both settings profiles, paired identities and the private collector signing key. Keep the passphrase separate. Lost passphrases cannot be recovered.'
    }
    toggle.onclick=()=>{restoring=!restoring;update()}
    update()
    form.onsubmit=async e=>{
      e.preventDefault()
      const message=q('#manage-error'),data=new FormData(form)
      if(!restoring)data.delete('archive')
      toggle.disabled=submit.disabled=true
      submit.textContent=restoring?'Restoring…':'Encrypting…'
      message.textContent=''
      try{
        const res=await fetch('/api/'+(restoring?'restore':'backup'),{method:'POST',body:data})
        if(!res.ok)throw Error(await res.text())
        if(restoring){location.href='/';return}
        const link=document.createElement('a')
        link.href=URL.createObjectURL(await res.blob())
        link.download='orbit-'+new Date().toISOString().slice(0,10)+'.age'
        link.click()
        setTimeout(()=>URL.revokeObjectURL(link.href),30000)
        form.reset()
        q('#archive-note').textContent='Backup created. Check your downloads and store the passphrase separately.'
      }catch(err){message.textContent=err.message}
      finally{toggle.disabled=submit.disabled=false;updateButton()}
      function updateButton(){submit.textContent=restoring?'Restore on this dashboard':'Download encrypted backup'}
    }
  }
  box.addEventListener('close',()=>{generation++;box.replaceChildren()})
  $('#manage').onclick=()=>{tab='Nodes';load();box.showModal()}
})()
