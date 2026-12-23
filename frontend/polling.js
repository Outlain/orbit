// The simulated node accumulates traffic continuously. Only a poll releases dots.
const pollChoices=[100,250,500,1000,2000]
class TrafficSampler {
  constructor(interval){
    this.interval=interval
    this.nextPoll=interval
    this.nextEvent=0
    this.pending=new Map()
  }
  record(p,tx,bytes){
    if(!this.pending.has(p))this.pending.set(p,{rx:0,tx:0})
    this.pending.get(p)[tx?'tx':'rx']+=bytes
  }
  publish(emit){
    for(const [p,{rx,tx}] of this.pending){
      p.rx+=rx
      p.tx+=tx
      if(rx)emit(p,false,rx)
      if(tx)emit(p,true,tx)
    }
    this.pending.clear()
  }
  changeInterval(ms,now){
    // Preserve totals and dots already in flight. Start a fresh window with no catch-up burst.
    this.publish(()=>{})
    this.interval=ms
    this.nextPoll=now+ms
  }
  advance(now,peers,rate,random,emit){
    // Use exact window boundaries even if the display skips a frame.
    while(this.nextEvent<=now||this.nextPoll<=now){
      if(this.nextEvent<this.nextPoll){
        if(peers.length){
          const p=peers[Math.floor(random()*peers.length)]
          this.record(p,random()<.45,1+Math.floor(60000*random()))
        }
        this.nextEvent+=(40+random()*90)/rate
      }else{
        this.publish((p,tx,bytes)=>emit(p,tx,bytes,this.nextPoll))
        this.nextPoll+=this.interval
      }
    }
  }
}

function pollControls(name){
  return '<div class="poll-options" role="group" aria-label="Polling interval">'+pollChoices.map(ms=>
    '<label><input type="radio" name="'+name+'" value="'+ms+'"><span>'+
      (ms<1000?ms+' ms':ms/1000+' s')+'</span></label>').join('')+'</div>'
}
function pollSettings(){
  return `<div class="poll-settings">
    <div class="row"><strong>Traffic polling</strong><button id="compare-polls">Compare on globe</button></div>
    ${pollControls('settings-poll')}
    <p>Each poll groups bytes by peer and direction. A peer can send and receive in the same poll. The default is 250 ms.</p>
  </div>`
}
function bindPolls(container){
  container.querySelectorAll('.poll-options input').forEach(input=>{
    input.onchange=()=>{
      routePrefs.pollMs=Number(input.value)
      clearPreview('poll')
      sampler.changeInterval(routePrefs.pollMs,clock)
      saveDisplayPrefs()
      refreshPolls()
    }
  })
  refreshPolls()
}
function refreshPolls(){
  const ms=sampler.interval
  document.querySelectorAll('.poll-options input').forEach(input=>input.checked=Number(input.value)===ms)
  $('#poll-frequency').textContent=ms===2000?'1 poll every 2 s':ms===1000?'1 poll per second':1000/ms+' polls per second'
}
function initPolls(){
  const strip=$('#poll-preview')
  strip.innerHTML=`<div class="poll-title"><strong>Traffic polling</strong><small id="poll-frequency"></small></div>
    ${pollControls('preview-poll')}
    <select id="preview-rate" aria-label="Simulated traffic">
      <option value="0.3">Quiet traffic</option><option value="1" selected>Normal traffic</option><option value="2">Busy traffic</option>
    </select>
    <button id="hide-polls" aria-label="Hide polling comparison">${icon('M6 6l12 12M6 18L18 6')}</button>`
  $('#preview-rate').hidden=liveMode
  $('#preview-rate').value=rate
  $('#preview-rate').onchange=e=>{rate=Number(e.target.value);saveDisplayPrefs()}
  $('#hide-polls').onclick=()=>{
    strip.hidden=true
    if(params.has('poll')){
      clearPreview('poll')
      if(routePrefs.pollMs!==sampler.interval)sampler.changeInterval(routePrefs.pollMs,clock)
    }
  }
  bindPolls(strip)
  strip.hidden=!(params.get('poll')==='compare'||pollChoices.includes(Number(params.get('poll'))))
}
