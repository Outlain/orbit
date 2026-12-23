// Keep display choices attached to stable node identities. Neither the order of
// the cards nor map visibility changes a collector's sampling or registration.
function nodeKey(n){return liveMode?n.id:n.ticker}
function nodeShown(n){return !routePrefs.hiddenNodes[nodeKey(n)]}
function nodeLocation(n){
  const key=n.origin?.city
  return key?(liveMode?hosted.live.point(key)[2]:key):'Unlocated'
}
function nodeGroup(n){
  switch(routePrefs.groupBy){
    case 'coin':return n.profile.name
    case 'location':return nodeLocation(n)
    case 'custom':return routePrefs.groups[nodeKey(n)]||'Ungrouped'
    default:return ''
  }
}
function nodeGroups(list){
  const groups=new Map()
  for(const n of list){
    const name=nodeGroup(n)
    if(!groups.has(name))groups.set(name,[])
    groups.get(name).push(n)
  }
  return groups
}
function escapeNode(value){
  return String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
}
function renderRoster(){
  const current=nodes[view],browse=$('#browse-nodes')
  active=current?[current]:nodes.filter(nodeShown)
  for(const n of nodes)n.color=routePrefs.nodeColors[nodeKey(n)]||n.profile.color
  const many=nodes.length>4
  $('#node-nav').classList.toggle('many-nodes',many)
  const tabs=many?(current?[current]:[]):nodes
  const bar=$('nav')
  bar.innerHTML='<button data-page="-1" class="'+(current?'':'active')+'">'+
    (liveMode?'':icon('M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z'))+'All nodes</button>'+
    tabs.map(n=>'<button data-page="'+n.i+'" class="'+(n===current?'active':'')+'">'+coin(n.i)+
      '<span>'+escapeNode(n.name)+'</span></button>').join('')
  bar.querySelectorAll('button').forEach(b=>b.onclick=()=>changePage(Number(b.dataset.page)))
  const selected=bar.querySelector('.active')
  if(bar.scrollWidth>bar.clientWidth){
    bar.scrollLeft+=selected.getBoundingClientRect().left-bar.getBoundingClientRect().left+
      (selected.offsetWidth-bar.clientWidth)/2
  }
  browse.hidden=!nodes.length
  browse.innerHTML=icon('M16 16l5 5M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0')+
    (many?'<span>Find node</span>':'')
  browse.onclick=openOrganizer
  const label=$('#visible-count')
  label.hidden=!!current||active.length===nodes.length
  label.textContent=active.length+' of '+nodes.length+' on map'+(active.length?'':' · Show all')
  label.onclick=active.length?openOrganizer:()=>toggleNodes(nodes,true)
}
function activityCards(template){
  const grid=$('.cards')
  grid.innerHTML=Array.from(nodeGroups(nodes),([name,items])=>
    (name?'<h3 class="group-title">'+escapeNode(name)+'<small>'+items.length+'</small></h3>':'')+
    items.map(template).join('')).join('')
  grid.querySelectorAll('.card').forEach(el=>{
    const n=nodes[el.dataset.index]
    if(!nodeShown(n)){
      el.classList.add('is-hidden')
      el.insertAdjacentHTML('beforeend','<small>Hidden on overview map</small>')
    }
    el.onclick=()=>changePage(n.i)
  })
}
function nodeSearchText(n){
  return [n.name,n.ticker,n.profile.name,nodeLocation(n),routePrefs.groups[nodeKey(n)]].join(' ').toLowerCase()
}
function openOrganizer(){
  openPanel('Browse nodes',
    '<div id="node-picker">'+
      '<input type="search" id="node-search" aria-label="Search nodes" placeholder="Search name, coin, group or location" autocomplete="off">'+
      '<div class="row sort-nodes"><label>Group by <select id="group-by">'+
        '<option value="none">None</option><option value="coin">Coin</option>'+
        '<option value="location">Location</option><option value="custom">Custom</option></select></label>'+
        '<button id="show-all">Show all</button></div>'+
      '<div id="node-results"></div>'+
      '<p>Use the eye to filter the overview map and peer counts. Monitoring stays on. Use the pencil to set a color or custom group.</p>'+
    '</div>')
  const search=$('#node-search')
  search.oninput=()=>{refreshOrganizer();$('#node-results').scrollTop=0}
  search.onkeydown=e=>{
    if(e.key!=='Enter'||e.isComposing)return
    e.preventDefault()
    $('#node-results .node-jump')?.click()
  }
  $('#group-by').onchange=e=>{
    routePrefs.groupBy=e.target.value
    saveOrganizer()
  }
  $('#show-all').onclick=()=>toggleNodes(nodes,true)
  refreshOrganizer()
  if(!matchMedia('(pointer:coarse)').matches)search.focus()
}
function toggleNodes(items,visible){
  for(const n of items)if(nodeShown(n)!==visible)routePrefs.hiddenNodes[nodeKey(n)]=!visible
  saveOrganizer()
}
function saveOrganizer(){
  saveDisplayPrefs()
  render()
  refreshOrganizer()
}
function refreshOrganizer(){
  const picker=$('#node-picker')
  if(!picker||!modal.open)return
  const list=$('#node-results'),search=$('#node-search').value.toLowerCase().trim()
  const prior=list.scrollTop, focus=document.activeElement, key=focus.closest('.node-row')?.dataset.id
  const editor=$('.node-editor')?.closest('.node-row')
  const entries=nodeGroups(nodes.filter(n=>nodeSearchText(n).includes(search)))
  $('#group-by').value=routePrefs.groupBy
  $('#show-all').disabled=nodes.every(nodeShown)
  const eye=icon('M2 12Q12 -3 22 12Q12 27 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0')
  const closed=icon('M3 3l18 18M2 12l4-5m3-2q7-2 13 7l-4 5m-3 2q-7 2-13-7')
  const pencil=icon('M4 16L17 3l4 4L8 20l-5 1ZM14 6l4 4')
  const content=document.createElement('template')
  content.innerHTML=Array.from(entries,([name,items])=>{
    const visible=items.every(nodeShown)
    const heading=name?'<div class="row picker-heading"><strong>'+escapeNode(name)+'</strong>'+
      '<button class="group-visibility">'+(visible?'Hide group':'Show group')+'</button></div>':''
    return heading+items.map(n=>{
      const id=nodeKey(n),label=escapeNode(n.name),visible=nodeShown(n)
      const description=[n.ticker,nodeLocation(n),routePrefs.groups[id]].filter(Boolean).join(' · ')
      return '<div class="node-row" data-id="'+escapeNode(id)+'" data-index="'+n.i+'">'+
        '<div class="flex"><button class="node-jump">'+coin(n.i)+'<span>'+label+
          '<small>'+escapeNode(description)+'</small></span></button>'+
        '<button class="visibility icon" aria-label="Show '+label+' on overview map" aria-pressed="'+visible+
          '" title="'+(visible?'Hide from map':'Show on map')+'">'+(visible?eye:closed)+'</button>'+
        '<button class="edit-node icon" aria-label="Edit '+label+'" title="Edit color and group" aria-expanded="false">'+pencil+
        '</button></div></div>'
    }).join('')
  }).join('')||'<p>'+(nodes.length?'No matching nodes.':'No nodes available.')+'</p>'
  // Keep the editor mounted during changes so a color picker or unfinished
  // group name survives updates from a different browser.
  const children=[...content.content.children]
  const at=editor?children.findIndex(el=>el.dataset.id===editor.dataset.id):-1
  if(at<0)list.replaceChildren(...children)
  else{
    const next=children[at],group=editor.querySelector('.group-name')
    editor.dataset.index=next.dataset.index
    const n=nodes[next.dataset.index]
    if(focus!==group)group.value=routePrefs.groups[nodeKey(n)]||''
    editor.querySelector('.node-tint').value=n.color
    for(const selector of ['.node-jump','.visibility']){
      const old=editor.querySelector(selector),newer=next.querySelector(selector)
      old.innerHTML=newer.innerHTML
      for(const attr of newer.attributes)old.setAttribute(attr.name,attr.value)
    }
    for(const child of [...list.children])if(child!==editor)child.remove()
    editor.before(...children.slice(0,at))
    editor.after(...children.slice(at+1))
  }
  const groups=[...entries.values()]
  list.querySelectorAll('.group-visibility').forEach((el,i)=>{
    const items=groups[i]
    el.onclick=()=>toggleNodes(items,!items.every(nodeShown))
  })
  list.querySelectorAll('.node-row').forEach(row=>{
    const n=nodes[row.dataset.index],id=nodeKey(n)
    row.querySelector('.node-jump').onclick=()=>{modal.close();changePage(n.i)}
    row.querySelector('.visibility').onclick=()=>toggleNodes([n],!nodeShown(n))
    row.querySelector('.edit-node').onclick=()=>{
      const open=row.querySelector('.node-editor')
      $('.node-editor')?.remove()
      $('.edit-node[aria-expanded=true]')?.setAttribute('aria-expanded','false')
      if(!open){
        nodeEditor(row,n)
        row.scrollIntoView({block:'nearest'})
      }
    }
    if(id===key&&!focus.isConnected&&focus.className){
      row.querySelector('.'+focus.classList[0])?.focus({preventScroll:true})
    }
  })
  list.scrollTop=prior
}
function nodeEditor(row,n){
  const id=nodeKey(n)
  row.querySelector('.edit-node').setAttribute('aria-expanded','true')
  row.insertAdjacentHTML('beforeend',
    '<div class="node-editor"><label>Custom group<input class="group-name" type="text" maxlength="40" autocomplete="off" placeholder="Ungrouped"></label>'+
    '<div class="row"><label>Node color<input class="node-tint" type="color" value="'+n.color+'"></label>'+
    '<button class="reset-tint">Use coin color</button></div></div>')
  const group=row.querySelector('.group-name'),tint=row.querySelector('.node-tint')
  group.value=routePrefs.groups[id]||''
  group.onkeydown=e=>{
    if(e.key==='Enter'&&!e.isComposing){e.preventDefault();group.blur()}
  }
  group.onchange=()=>{
    group.value=group.value.replace(/[\u0000-\u001f\u007f-\u009f\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/g,'').trim()
    routePrefs.groups[id]=group.value
    saveDisplayPrefs()
    render()
    // A pointer click on a neighboring control completes after change.
    // Wait for that click before moving the row to another section.
    const picker=$('#node-picker')
    if(picker?.matches(':active')){
      window.addEventListener('pointerup',()=>setTimeout(refreshOrganizer,0),{once:true})
    }else refreshOrganizer()
  }
  function applyColor(color){
    routePrefs.nodeColors[id]=color
    saveDisplayPrefs()
    render()
    row.querySelector('.coin').style.setProperty('--coin',n.color)
    tint.value=n.color
  }
  tint.oninput=()=>applyColor(tint.value)
  row.querySelector('.reset-tint').onclick=()=>applyColor('')
}
