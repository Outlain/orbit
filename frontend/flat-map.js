// Use the globe's offline land samples for the flat view too. The meridians
// taper toward the poles, but all longitudes stay visible at the default zoom.
const worldMap={
  zoom:1,panX:0,panY:0,
  texture:document.createElement('canvas'),
  taper(f){return 1-.14*f*f-.14*f**4},
  project(lng,lat){
    const f=lat/90
    return [this.x+this.width*lng/360*this.taper(f),
            this.y-this.height*f*(1.08-.08*f*f)/2,1]
  },
  reset(){
    this.zoom=1
    this.panX=this.panY=0
  },
  draw(c,accent,single,satellites){
    const top=single?(w<510?46:52):10
    const bottom=single?(w<510?60:78):50
    const side=satellites?Math.min(62,w*.115):0
    const width=w-side-12,height=h-top-bottom
    const ratio=Math.min(2.22,Math.max(w<510?1.68:1.85,width/height))
    const base=Math.min(width,height*ratio)
    this.width=base*this.zoom
    this.height=this.width/ratio
    const mx=Math.max(0,(this.width-width)/2),my=Math.max(0,(this.height-height)/2)
    this.panX=Math.max(-mx,Math.min(mx,this.panX))
    this.panY=Math.max(-my,Math.min(my,this.panY))
    this.x=(w-side)/2+this.panX
    this.y=top+height/2+this.panY
    // The background is static. Repaint only when its geometry or color changes.
    const key=[canvas.width,canvas.height,w,h,accent,this.width,this.height,this.x,this.y].join(':')
    if(key!==this.key){
      this.key=key
      const layer=this.texture
      layer.width=canvas.width;layer.height=canvas.height
      const g=layer.getContext('2d')
      g.setTransform(c.getTransform())
      this.paint(g,accent)
    }
    c.drawImage(this.texture,0,0,w,h)
  },
  paint(g,accent){
    const {x,y,width,height}=this
    g.save()
    g.translate(x,y)
    g.scale(width,height)
    let light=g.createRadialGradient(0,-.05,0,0,0,.6)
    light.addColorStop(0,accent+'1d')
    light.addColorStop(1,accent+'00')
    g.fillStyle=light;g.fillRect(-.6,-.66,1.2,1.25)
    g.restore()
    g.lineWidth=.8;g.strokeStyle=accent+'20'
    g.beginPath()
    for(let lat=-60;lat<=60;lat+=30){
      const [a,b]=this.project(-180,lat)
      g.moveTo(a,b);g.lineTo(2*x-a,b)
    }
    for(let lng=-150;lng<=150;lng+=30){
      for(let lat=-87;lat<=87;lat+=3){
        const [a,b]=this.project(lng,lat)
        if(lat===-87)g.moveTo(a,b)
        else g.lineTo(a,b)
      }
    }
    g.stroke()
    // Sample the same coastline runs as the globe on a screen-aligned grid.
    const step=Math.max(1.5,width/315)
    g.fillStyle=accent
    let previous
    landBands.forEach((edges,i)=>{
      const lat=90-(i+.5)*180/landBands.length
      const line=Math.round((this.project(0,lat)[1]-y)/step)
      if(line===previous)return
      previous=line
      const pitch=width*this.taper(lat/90)/1440
      g.globalAlpha=(.64+.15*Math.cos((lat-17)*rad*2))*(lat< -60?.43:1)
      g.beginPath()
      for(let j=0;j<edges.length;j+=2){
        const left=(edges[j]-720)*pitch/step,right=(edges[j+1]-720)*pitch/step
        for(let col=Math.ceil(left);col<right;col++){
          const a=x+col*step,b=y+line*step
          g.moveTo(a+step*.29,b);g.arc(a,b,step*.29,0,tau)
        }
      }
      g.fill()
    })
    g.globalAlpha=1
  }
}
