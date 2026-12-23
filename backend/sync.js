// Loaded only by the authenticated dashboard. The standalone frontend never
// contacts an API. The server sends complete snapshots, clients edit leaves.
;(() => {
  const api=hosted.mode==='live'?'/api/live':'/api'
  let previous=displayPrefs(), latest=hosted, pending={}
  let saving=false, connected=false, retry, delay=1000, expired=false
  const empty=obj=>Object.keys(obj).length===0
  function delta(from,to){
    const patch={}
    for(const [key,value] of Object.entries(to)){
      if(typeof value==='object'){
        const group=delta(from[key],value)
        if(!empty(group))patch[key]=group
      }else if(from[key]!==value)patch[key]=value
    }
    return patch
  }
  function queue(changes){
    for(const [key,value] of Object.entries(changes)){
      pending[key]=typeof value==='object'?{...pending[key],...value}:value
    }
  }
  function status(message){
    hosted.status=message||(saving||!empty(pending)?'Saving…':connected?'Synced':'Reconnecting…')
    const label=$('#sync-status')
    if(label){
      label.textContent=hosted.status
      $('.access button').disabled=saving||!empty(pending)
    }
  }
  function applyRemote(){
    if(saving||!empty(pending))return
    const changes=delta(previous,latest.settings)
    if(empty(changes))return
    const {palette,vpn:locations,rate:activity,mining:showMining,...prefs}=changes
    if(palette)for(const n of coinPrefs)if(palette[n.ticker])n.color=palette[n.ticker]
    if(activity!==undefined){
      rate=activity
      $('#preview-rate').value=rate
    }
    if(showMining!==undefined)mining=showMining
    for(const [key,param] of [['projection','view'],['markers','markers']]){
      if(key in prefs&&params.has(param)){
        baseView[key]=prefs[key]
        delete prefs[key]
      }
    }
    // A settings event can update a single node without changing its neighbors.
    for(const key of ['nodeColors','groups','hiddenNodes']){
      if(!prefs[key])continue
      Object.assign(routePrefs[key],prefs[key])
      delete prefs[key]
    }
    Object.assign(routePrefs,prefs)
    if('autoRotate' in prefs)spin=prefs.autoRotate
    if('pollMs' in prefs&&!pollChoices.includes(Number(params.get('poll')))){
      sampler.changeInterval(prefs.pollMs,clock)
      refreshPolls()
    }
    if(locations){
      Object.assign(routePrefs.vpn,locations)
      if(routePrefs.vpn===vpn)refreshOrigins(Object.keys(locations))
    }
    previous=displayPrefs()
    render()
    window.refreshOrganizer?.()
    syncProjection()
    draw()
    if(modal.open&&$('#sync-status')){
      const top=modal.scrollTop, focus=document.activeElement.id
      $('#settings').onclick()
      if(focus)document.getElementById(focus)?.focus({preventScroll:true})
      modal.scrollTop=top
    }
  }
  function receive(state){
    if(state.revision>latest.revision)latest=state
    applyRemote()
    status()
  }
  function signIn(){
    if(expired)return
    expired=true
    stream.close()
    clearTimeout(retry)
    location.reload()
  }
  async function flush(){
    if(saving||empty(pending)||expired)return
    clearTimeout(retry)
    saving=true
    const patch=pending
    pending={}
    status()
    try{
      const body=JSON.stringify(patch)
      const response=await fetch(api+'/settings',{
        method:'PATCH',headers:{'Content-Type':'application/json'},
        body,keepalive:new TextEncoder().encode(body).length<60000,signal:AbortSignal.timeout(12000)
      })
      if(response.status===401)return signIn()
      if(!response.ok)throw Error('Settings write failed')
      const state=await response.json()
      saving=false
      delay=1000
      receive(state)
      flush()
    }catch{
      saving=false
      const newer=pending
      pending=patch
      queue(newer)
      status('Unsaved · retrying')
      retry=setTimeout(flush,delay)
      delay=Math.min(30000,delay*2)
    }
  }
  hosted.save=settings=>{
    queue(delta(previous,settings))
    previous=settings
    flush()
  }
  const stream=new EventSource(api+'/events')
  stream.onmessage=event=>{
    connected=true
    receive(JSON.parse(event.data))
  }
  stream.addEventListener('expired',signIn)
  stream.onerror=async()=>{
    connected=false
    status()
    try{
      const response=await fetch(api+'/settings')
      if(response.status===401)return signIn()
      if(response.ok)receive(await response.json())
    }catch{} // EventSource retries transient connection errors.
  }
  window.addEventListener('online',flush)
  window.addEventListener('pageshow',event=>{if(event.persisted)location.reload()})
  status()
})()
