// Location lookup and connectivity are independent. A failed lookup can still carry traffic.
function resolveOrigin(config, previous, now){
  const {cities,status,preferred,split,remember,fallback,delay,privateVia}=config
  const found=cities.map((city,i)=>status[i]==='up'?city:'')
  const mismatch=!!(found[0]&&found[1]&&found[0]!==found[1])
  let family=found[preferred]?preferred:found.findIndex(Boolean)
  const target=found[family]||fallback
  let city=target
  let source=family<0?(city?'Fallback':'Unlocated'):['IPv4','IPv6'][family]
  let waiting='',since=now,remaining=0
  const last=previous?.family>=0
  // Fail over immediately. Confirm a change back while the current source still works.
  if(family<0&&remember&&(last||previous?.source==='Last known'))waiting='lost'
  else if(!split&&last&&found[previous.family]&&previous.preferred===preferred&&previous.city!==city)
    waiting=source+city
  if(waiting){
    if(previous.waiting===waiting)since=previous.since
    remaining=Math.max(0,delay-(now-since))
    if(remaining){
      city=previous.city
      source=family<0?'Last known':previous.source
      if(family>=0)family=previous.family
    }else waiting=''
  }
  // Private networks only have a visual attachment point. Never infer a transport family.
  const anchors=[city,city,city,city]
  if(split){
    anchors[0]=found[0]||city
    anchors[1]=found[1]||city
    if(privateVia!=='auto')anchors[2]=anchors[3]=anchors[privateVia==='6'?1:0]
  }
  return {city,target,source,anchors,status,mismatch,family,preferred,waiting,since,remaining}
}
