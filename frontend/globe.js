const canvas=$('canvas'),ctx=canvas.getContext('2d'),tau=Math.PI*2,rad=Math.PI/180,rand=Math.random
const dotDuration=1030
let w,h,r,cx,cy,drag=null
const stars=Array.from({length:150},()=>[rand(),rand(),rand()])
// Equal surface spacing, including at the poles. Project only the visible
// hemisphere at draw time. One set of points serves every view and color.
const dots=[]
landBands.forEach((edges,i)=>{
  const b=(90-(i+.5)*180/landBands.length)*rad
  const cos=Math.cos(b),sin=Math.sin(b)
  const pitch=1440/Math.max(1,Math.round(2*landBands.length*cos))
  const offset=i%2 ? .25 : .75
  for(let j=0;j<edges.length;j+=2){
    const start=Math.ceil(edges[j]/pitch-offset)
    for(let k=start;(k+offset)*pitch<edges[j+1];k++){
      const a=((k+offset)*pitch/4-180)*rad
      dots.push(cos*Math.sin(a),sin,cos*Math.cos(a))
    }
  }
})
const markerButtons=document.querySelectorAll('.private-marker')
const originCaption=$('#origin-caption')
// Native phone pixels, with mild supersampling on low-density monitors.
// Limit the total surface, including at large window sizes and browser zoom.
function surfaceScale(width,height,density){
  return Math.min(3,Math.max(1.5,density),Math.sqrt(3200000/(width*height)))
}
function resize(){
  const width=canvas.clientWidth,height=canvas.clientHeight
  if(!width||!height)return
  const scale=surfaceScale(width,height,window.devicePixelRatio||1)
  const pixelsX=Math.round(width*scale),pixelsY=Math.round(height*scale)
  if(w===width&&h===height&&canvas.width===pixelsX&&canvas.height===pixelsY)return
  w=width;h=height
  canvas.width=pixelsX;canvas.height=pixelsY
  ctx.setTransform(pixelsX/w,0,0,pixelsY/h,0,0)
  draw()
}
// These are visual anchors in open water, never coordinates for individual peers.
function placeMarkers(ocean,single){
  const flat=routePrefs.projection==='map'
  const right=flat?w-Math.min(34,Math.max(25,w*.06)):w-Math.min(68,Math.max(32,w*.083))
  const points=ocean
    ?(flat?[project(-130,-25),project(78,-34)]:[project(-43,27),project(-21,-7)])
    :[[right,flat?h*.27:single?Math.max(66,h*.16):h*.14],[right,h*(flat?.62:.72)]]
  markerButtons.forEach((button,i)=>{
    if(button.hidden)return
    const [x,y,z]=points[i]
    let scale=1,tilt=0
    if(ocean){
      if(flat)scale=Math.min(1.2,Math.max(.69,worldMap.width/720))
      else{
        // Shrink into the horizon; do not draw a route to the far side.
        scale=Math.min(1.45,Math.max(.75,r/212),(r-Math.hypot(x-cx,y-cy))/38)
        tilt=(cx-x)*(routePrefs.markers==='boats'?.16:.42)/r
      }
    }
    if(z<=0||scale<.3){
      button.style.visibility='hidden'
      points[i]=null
      return
    }
    button.style.visibility='visible'
    button.style.transform=`translate(${x}px,${y}px) translate(-50%,-50%) rotate(${tilt}rad) scale(${scale})`
    if(ocean)points[i]=[x+15*scale*Math.sin(tilt),y-15*scale*Math.cos(tilt)]
  })
  return points
}
function circle(x,y,s,color,c=ctx){c.fillStyle=color;c.beginPath();c.arc(x,y,s,0,tau);c.fill()}
function glow(x,y,s,col){let g=ctx.createRadialGradient(x,y,0,x,y,s);g.addColorStop(0,col);g.addColorStop(1,col.slice(0,7)+'00');circle(x,y,s,g)}
function projectOrigins(){
  const homes=new Map()
  function add(n,city,family){
    if(!homes.has(city)){
      const point=liveMode?hosted.live.point(city):vpnCities[city]
      let [a,b,z]=project(point[0],point[1])
      if(z<0){
        const angle=Math.atan2(b-cy,a-cx)
        a=cx+Math.cos(angle)*r;b=cy+Math.sin(angle)*r
      }
      homes.set(city,{city:liveMode?point[2]:city,a,b,far:z<0,origins:[]})
    }
    homes.get(city).origins.push({n,family})
  }
  for(const n of active){
    if(liveMode&&n.waiting)continue
    const v4=vpnFor(n,0),v6=vpnFor(n,1)
    if(!v4)continue
    if(v4===v6)add(n,v4,n.origin.family<0?n.origin.source:'')
    else{
      add(n,v4,'IPv4')
      add(n,v6,'IPv6')
    }
  }
  return homes
}
function originTag(origins){
  const {n,family}=origins[0]
  if(origins.length===active.length&&origins.every(o=>o.family===family))return family
  if(origins.length===1)return n.ticker+(family?' '+family:'')
  if(liveMode&&origins.length>3)return origins.length+' origins'
  return origins.map(o=>o.n.ticker+(o.family?' '+(o.family.startsWith('IP')?o.family.slice(2):o.family):'')).join('/')
}
// Try the space above and below each pin, sliding to the edge of nearby labels or islands.
function labelSpot(a,b,width,used){
  let best=Infinity,spot
  for(const offset of [-23,23,-51,51,-79,79,-107,107,-135,135]){
    const y=Math.max(15,Math.min(h-15,b+offset))
    const obstacles=used.filter(([,v,,dy])=>Math.abs(y-v)<dy+14)
    const lefts=[a-width/2]
    for(const [u,,dx] of obstacles)lefts.push(u-dx-width-4,u+dx+4)
    for(const left of lefts){
      const x=Math.max(4,Math.min(w-width-4,left))
      const overlaps=obstacles.filter(([u,,dx])=>x<u+dx+3&&x+width>u-dx-3).length
      const score=overlaps*1000+Math.abs(y-b)+Math.abs(x+width/2-a)
      if(score<best-.5){best=score;spot=[x,y]}
    }
    if(best<=Math.abs(offset))break
  }
  return spot
}
function drawOrigins(homes,markers){
  const c=ctx,flat=routePrefs.projection==='map',used=[]
  // Keep the center clear on the single-origin globe. Separate origins
  // retain their own callouts so each route still identifies its source.
  const caption=view>=0&&!flat&&homes.size===1
  const home=caption?homes.values().next().value:null
  const tag=home?originTag(home.origins):''
  const text=home?(tag?tag+' · '+home.city:home.city+(liveMode?'':' VPN'))+(home.far?' · far side':''):''
  if(originCaption.textContent!==text)originCaption.textContent=text
  if(flat)for(const {x,y} of hits)used.push([x,y,4,3])
  for(const {a,b} of homes.values()){
    glow(a,b,18,'#ffffff9c');circle(a,b,6.5,'#ffffff40');circle(a,b,3.8,'#fff')
    used.push([a,b,9,8])
  }
  if(caption)return
  markers.forEach((point,i)=>{
    if(point&&!markerButtons[i].hidden)used.push([point[0],point[1]+8,36,34])
  })
  if(view<0){
    const tools=w<430?120:154
    used.push([w-tools,h-25,tools,25])
  }
  if(view>=0){
    used.push([85,21,85,21],[w-65,24,65,22],[130,h-31,130,32])
  }
  c.font=w<510?'530 12px Inter,sans-serif':'520 13px Inter,sans-serif'
  c.lineWidth=1
  for(const {city,a,b,far,origins} of homes.values()){
    if(flat&&(a<0||a>w||b<0||b>h))continue
    const tag=originTag(origins)
    const color=tag&&origins.length===1?origins[0].n.color:'#ffffff'
    const label=liveMode&&city.length>23?city.slice(0,22)+'…':city
    const title=(tag?' · '+label:liveMode?label:label+' VPN')+(far?' · far side':'')
    const width=c.measureText(tag+title).width+18
    const [x,y]=labelSpot(a,b,width,used)
    used.push([x+width/2,y,width/2,12])
    if(Math.abs(y-b)>27||a<x||a>x+width){
      c.beginPath();c.moveTo(a,b);c.lineTo(Math.max(x+8,Math.min(x+width-8,a)),y)
      c.lineWidth=1;c.strokeStyle=color+'80';c.stroke()
    }
    c.beginPath();c.roundRect(x,y-12,width,24,8)
    c.fillStyle='#0d0e18ef';c.fill()
    c.strokeStyle=color+'4d';c.stroke()
    c.fillStyle=color;c.fillText(tag,x+9,y+4)
    c.fillStyle='#fff';c.fillText(title,x+9+c.measureText(tag).width,y+4)
  }
}
function project(x,y){
  if(routePrefs.projection==='map')return worldMap.project(x,y)
  let a=(x-lon)*rad,b=y*rad,l=lat*rad,z=Math.cos(b)*Math.cos(a);return [cx+r*Math.cos(b)*Math.sin(a),cy-r*(Math.sin(b)*Math.cos(l)-z*Math.sin(l)),z*Math.cos(l)+Math.sin(b)*Math.sin(l)]}
function drawGrid(c,accent){
  // Break curves at the horizon instead of drawing across the hidden side.
  function curve(x,y,dx,dy,count){
    let visible=false
    for(let i=0;i<=count;i++){
      const [a,b,z]=project(x+dx*i,y+dy*i)
      if(z>0){
        if(visible)c.lineTo(a,b)
        else c.moveTo(a,b)
      }
      visible=z>0
    }
  }
  c.beginPath()
  for(let x=0;x<360;x+=30)curve(x,-90,0,3,60)
  for(let y=-60;y<=60;y+=30)curve(0,y,3,0,120)
  c.lineWidth=.65;c.strokeStyle=accent+'19';c.stroke()
}
function drawAtmosphere(c,accent){
  // A narrow rim, a dimmer night side and a wide atmospheric falloff
  // leave the brighter route and traffic colors clear of the terrain.
  const halo=c.createRadialGradient(cx,cy,r*.99,cx,cy,r*1.31)
  halo.addColorStop(0,accent+'61')
  halo.addColorStop(.09,accent+'34')
  halo.addColorStop(.43,accent+'13')
  halo.addColorStop(1,accent+'00')
  circle(cx,cy,r*1.31,halo,c)
  circle(cx,cy,r,'#05060d',c)
  const light=c.createRadialGradient(cx-r*.27,cy-r*.43,0,cx,cy,r)
  light.addColorStop(0,accent+'1c')
  light.addColorStop(.78,accent+'05')
  light.addColorStop(.955,accent+'11')
  light.addColorStop(.995,accent+'48')
  light.addColorStop(1,accent+'90')
  circle(cx,cy,r,light,c)
  c.strokeStyle=accent+'83';c.lineWidth=.78;c.stroke()
}
function drawSky(c){
  c.clearRect(0,0,w,h)
  for(const [x,y,t] of stars){
    c.globalAlpha=t*.46
    circle(x*w,y*h,t*.74,'#e9eaff',c)
  }
  c.globalAlpha=1
}
// Keep the background when rotating. Rasterize tiny antialiased dots in
// one pass instead of submitting thousands of separate arcs every frame.
let globeLayer
function drawGlobe(c,accent){
  const width=canvas.width,height=canvas.height
  const key=[width,height,w,h,cx,cy,r,accent].join(':')
  if(globeLayer?.key!==key){
    const sky=globeLayer?.sky||document.createElement('canvas')
    if(sky.width!==width||sky.height!==height){sky.width=width;sky.height=height}
    const skyCtx=sky.getContext('2d')
    skyCtx.setTransform(c.getTransform())
    drawSky(skyCtx)
    drawAtmosphere(skyCtx,accent)
    const old=globeLayer?.frame
    const frame=old?.width===width&&old.height===height?old:c.createImageData(width,height)
    globeLayer={key,sky,frame}
  }
  const {sky,frame}=globeLayer
  if(globeLayer.lon!==lon||globeLayer.lat!==lat){
    paintLand(frame,accent)
    globeLayer.lon=lon;globeLayer.lat=lat
  }
  // Copy the transparent land layer at native pixel resolution, then
  // place the cached lighting underneath without reading canvas pixels.
  c.putImageData(frame,0,0)
  c.globalCompositeOperation='destination-over'
  c.drawImage(sky,0,0,w,h)
  c.globalCompositeOperation='source-over'
  drawGrid(c,accent)
}
function paintLand({width,height,data},accent){
  const sx=width/w,sy=height/h
  data.fill(0)
  const rgb=parseInt(accent.slice(1),16),red=rgb>>16,green=(rgb>>8)&255,blue=rgb&255
  const s=Math.sin(lon*rad),co=Math.cos(lon*rad),t=Math.sin(lat*rad),u=Math.cos(lat*rad)
  const size=Math.max(.46,r*.00355)*sx
  for(let i=0;i<dots.length;i+=3){
    const x=dots[i],y=dots[i+1],z=dots[i+2]
    const d=z*co+x*s,depth=d*u+y*t
    if(depth<=0)continue
    const px=x*co-z*s,py=d*t-y*u
    const a=(cx+r*px)*sx-.5,b=(cy+r*py)*sy-.5
    const radius=size*(.45+.55*depth)+.5
    const light=84+depth*102-26*px-38*py
    // Pixel centers in the outer one-pixel band get fractional coverage.
    const left=Math.max(0,Math.ceil(a-radius)),right=Math.min(width-1,a+radius)
    const bottom=Math.min(height-1,b+radius)
    for(let j=Math.max(0,Math.ceil(b-radius));j<=bottom;j++){
      const dy=j-b
      for(let k=left;k<=right;k++){
        const dx=k-a,alpha=light*Math.min(1,radius-Math.sqrt(dx*dx+dy*dy))
        const index=(j*width+k)*4
        if(alpha<=data[index+3])continue
        data[index]=red;data[index+1]=green;data[index+2]=blue;data[index+3]=alpha
      }
    }
  }
}
function draw(){
if(!w||!h)return
const c=ctx,compact=w<510,accent=nodes[view]?.color||routePrefs.globe,single=view>=0
const flat=routePrefs.projection==='map',ocean=routePrefs.markers!=='satellites'
const hasSatellites=!ocean&&shown.some(p=>p.k===2||p.k===3)
cx=w*(hasSatellites ? .455 : .5)
cy=h*(single ? (compact ? .536 : .496) : .463)
const heightLimit=single ? h*(compact ? .451 : .46) : (h-45)*.465
r=Math.min(cx-8,heightLimit)*zoom
if(flat){
  globeLayer=null
  drawSky(c)
  worldMap.draw(c,accent,single,hasSatellites)
}else drawGlobe(c,accent)
const homes=projectOrigins()
hits=[]
const shared=!single&&routePrefs.mode==='single'
const markers=placeMarkers(ocean,single),links=new Map(),placed=new Map()
// Shared destinations need distinct paths even for two nodes of one coin.
// Bound the spread so a crowded route stays near its actual endpoint.
function lane(key,color){
  if(!placed.has(key))placed.set(key,new Map())
  const routes=placed.get(key)
  if(!routes.has(color))routes.set(color,routes.size)
  return routes.get(color)
}
function route(p,i){
  p.path=null
  if(p.k===4)return
  const network=p.k===2||p.k===3
  const color=shared?routePrefs.color:p.n.color
  const city=vpnFor(p.n,p.network),home=homes.get(city)
  if(!home)return
  const {a,b}=home
  const key=network?p.k+color+city:liveMode?city+color+p.x+','+p.y:null
  if(key&&links.has(key)){p.path=links.get(key);return}
  let x,y,bend
  if(network){
    // A shared line color must not merge routes from different VPNs.
    const point=markers[p.k-2]
    if(!point)return
    x=point[0];y=point[1]
    const rank=shared||single?0:lane('private'+p.k+city,color)
    const offset=[0,16,-16,32,-32,8,-8,24,-24][rank%9]
    const span=flat?Math.min(52,worldMap.height*.13):ocean?Math.min(44,r*.22):Math.min(42,w*.06)
    bend=(p.k===2?-span:span)+offset
  }else{
    const point=project(p.x,p.y)
    if(point[2]<0)return
    x=point[0];y=point[1]
    if(!single){
      // A country lookup can put many peers at the same point. Offset only
      // distinct routes to avoid drifting far away from the real location.
      const rank=lane(x+','+y,color)
      if(rank){
        const radius=Math.min(18,Math.sqrt(rank)*(compact?5:7))
        const angle=(rank-1)*2.4 // Golden angle, in radians.
        x+=Math.cos(angle)*radius
        y+=Math.sin(angle)*radius
      }
    }
    bend=-Math.min(88,Math.hypot(x-a,y-b)*.37)-i%3*4
  }
  let q=(x+a)/2,ty=(y+b)/2
  if(flat){
    // Bend each route without losing long northern paths above the canvas.
    const length=Math.hypot(x-a,y-b)
    q+=(y-b)*(network?(p.k===2?.12:-.12):.14)
    const lift=network?bend:-Math.min(worldMap.height*.22,length*.39)-i%3*4
    ty=Math.max(single?35:5,Math.min(h-22,ty+lift))
  }else if(network&&ocean){
    // Keep the curve inside Earth even when the VPN sits on the horizon.
    const dx=q+bend-cx,dy=ty-r*.08-cy
    const scale=Math.min(1,r/Math.hypot(dx,dy))
    q=cx+dx*scale;ty=cy+dy*scale
  }else{
    if(!network)q+=(y-b)*.16
    ty+=bend
  }
  p.path=[x,y,q,ty,color,a,b]
  c.beginPath();c.moveTo(a,b);c.quadraticCurveTo(q,ty,x,y)
  const dashed=network&&routePrefs.privateLines!=='solid'
  c.strokeStyle=color+(dashed||single?'bd':shared?'ab':'9c')
  c.lineWidth=compact ? .88 : 1.05
  if(dashed)c.setLineDash([6,5])
  c.stroke()
  if(dashed)c.setLineDash([])
  if(key)links.set(key,p.path)
  if(network)return
  glow(x,y,single?11:8,color+'9e')
  if(p.countryOnly){
    const size=compact?6:7
    c.save();c.translate(x,y);c.rotate(Math.PI/4)
    c.fillStyle=color;c.fillRect(-size/2,-size/2,size,size);c.restore()
  }else{
    circle(x,y,compact?3.65:4.4,color+'39')
    circle(x,y,compact?1.95:2.45,color)
  }
  hits.push({x,y,p})
}
shown.forEach(route)
for(const {p,start,tx,bytes} of pulses){
  if(!p.path)continue
  const [x,y,q,l,color,a,b]=p.path,t=(dotClock-start)/dotDuration,k=tx?t:1-t,f=1-k
  const X=f*f*a+2*f*k*q+k*k*x,Y=f*f*b+2*f*k*l+k*k*y
  const radius=routePrefs.dotSize==='fixed'?2.2:1.6+Math.min(2.5,bytes/50000)
  glow(X,Y,6,color+'55');circle(X,Y,radius,color)
}
drawOrigins(homes,markers)
}
const switcher=$('.projection-switch')
switcher.innerHTML=projectionNames.map((name,i)=>
  `<button aria-label="${name}" title="${name}">${projectionIcons[i]}</button>`).join('')
function syncProjection(){
  const flat=routePrefs.projection==='map'
  document.body.classList.toggle('flat',flat)
  Array.from(switcher.children).forEach((button,i)=>{
    button.setAttribute('aria-pressed',String(projections[i]===routePrefs.projection))
    button.onclick=()=>{setProjection(projections[i]);saveDisplayPrefs()}
  })
  const title=flat?'Map controls':'Globe controls'
  menu.title=title;menu.setAttribute('aria-label',title)
  canvas.setAttribute('aria-label',(liveMode?'Live':'Simulated')+(flat?' peer traffic on a world map. Zoom in to pan or select a marker.':' peer traffic. Drag to rotate or select a marker.'))
  controls()
}
function setProjection(value){
  routePrefs.projection=value
  clearPreview('view')
  drag=null
  showTools(false)
  syncProjection()
  draw()
}
function controls(){
  const flat=routePrefs.projection==='map'
  const labels=['Zoom in','Zoom out','Reset view',spin?'Stop rotation':'Rotate globe',paused?'Play simulation':'Pause simulation']
  const paths=['M12 5v14M5 12h14','M5 12h14','M12 2v5m0 10v5M2 12h5m10 0h5M20 12a8 8 0 1 0-16 0 8 8 0 1 0 16 0','M20 10a8 8 0 1 0-1 6M20 4v6h-6',paused?'M6 4l13 8-13 8Z':'M9 5v14m6-14v14']
  const tools=$('.tools')
  tools.replaceChildren()
  paths.forEach((path,i)=>{
    if((i===3&&flat)||(i===4&&liveMode))return
    const button=document.createElement('button')
    button.className='icon'
    button.title=labels[i]
    button.setAttribute('aria-label',labels[i])
    button.innerHTML=icon(path)
    if(i===3&&spin)button.style.color='var(--accent)'
    if(flat)button.disabled=(i===1&&worldMap.zoom===1)||(i===0&&worldMap.zoom===3)
    button.onclick=()=>{
      if(i<2){
        if(flat)worldMap.zoom=Math.min(3,Math.max(1,worldMap.zoom+(i===0?.5:-.5)))
        else zoom=Math.max(.65,Math.min(1.6,zoom+(i===0?.15:-.15)))
      }
      if(i===2){
        if(flat)worldMap.reset()
        else{zoom=1;lon=spinOrigin=-34;lat=27;spinPhase=0}
      }
      if(i===3)setRotation(!spin)
      if(i===4)paused=!paused
      document.body.classList.toggle('paused',paused);syncReplay()
      $('#demo').textContent=paused?'Paused':'Simulation'
      controls();draw()
    }
    tools.append(button)
  })
  canvas.classList.toggle('zoomed',flat&&worldMap.zoom>1)
}
syncProjection()
canvas.onpointerdown=e=>{
  canvas.setPointerCapture(e.pointerId)
  drag=[e.clientX,e.clientY,lon,lat,worldMap.panX,worldMap.panY]
}
canvas.onpointermove=e=>{
  if(!drag)return
  let dx=e.clientX-drag[0],dy=e.clientY-drag[1]
  if(Math.hypot(dx,dy)<=4)return
  if(routePrefs.projection==='map'){
    worldMap.panX=drag[4]+dx;worldMap.panY=drag[5]+dy
  }else{
    spin=false;spinPhase=0;lon=spinOrigin=drag[2]-dx*65/r;lat=Math.max(-75,Math.min(75,drag[3]+dy*65/r))
  }
  draw()
}
canvas.onpointercancel=()=>{drag=null;controls()}
canvas.onpointerup=e=>{
  if(drag&&Math.hypot(e.clientX-drag[0],e.clientY-drag[1])<6){
    const rect=canvas.getBoundingClientRect()
    const dist=h=>Math.hypot(h.x-e.clientX+rect.left,h.y-e.clientY+rect.top)
    const hit=hits.sort((a,b)=>dist(a)-dist(b))[0]
    if(hit&&dist(hit)<15)peer(hit.p)
  }
  drag=null;controls()
}
let prev=0,dotClock=0,spinPhase=0,spinOrigin=lon
new ResizeObserver(resize).observe(canvas)
window.addEventListener('resize',resize)
resize()
document.addEventListener('visibilitychange',()=>{prev=0})
function frame(now){
  requestAnimationFrame(frame)
  if(document.hidden||now-prev<32)return
  const dt=prev?Math.min(500,now-prev):0
  prev=now
  if(!paused){
    clock+=dt
    // Only travel time changes. Existing dots keep their position and traffic keeps its cadence.
    dotClock+=dt*routePrefs.dotSpeed
    if(spin&&!drag&&routePrefs.projection==='globe'){
      const step=dt*routePrefs.spinSpeed/26000
      if(routePrefs.spinMode==='continuous'){
        // Moving the camera west makes the surface turn east. Resume a swing here.
        lon=(lon+step*(routePrefs.spinDirection==='west'?21:-21))%360
        spinOrigin=lon
        spinPhase=0
      }else{
        spinPhase+=step
        lon=spinOrigin+Math.sin(spinPhase)*21
      }
    }
    if(!liveMode){
      const polling=clock>=sampler.nextPoll
      sampler.advance(clock,shown,rate,rand,(p,tx,bytes,at)=>{
        const start=dotClock-(clock-at)*routePrefs.dotSpeed
        pulses.push({start,p,tx,bytes})
      })
      if(polling)totals()
    }
    pulses=pulses.filter(p=>dotClock-p.start<dotDuration)
  }
  draw()
}
requestAnimationFrame(frame)
