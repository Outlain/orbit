// Each compact stream starts from a complete, redacted roster. Changes use
// integer indexes only while the corresponding peer identities stay fixed.
function orbitFeed(onRows,onError,onExpired){
  let stream,rows,index,seq
  function close(){
    stream?.close()
    stream=rows=index=null
  }
  function apply(packet){
    if(Array.isArray(packet.nodes)){
      rows=packet.nodes
      index=new Map(rows.map((row,i)=>[row.id,i]))
      if(index.size!==rows.length)throw Error('Duplicate live node')
      seq=0
      return
    }
    if(!rows||packet.seq!==++seq)throw Error('Missing live baseline')
    const changed=new Set()
    function take(id){
      if(!index.has(id)||changed.has(id))throw Error('Invalid live node')
      changed.add(id)
      return index.get(id)
    }
    // Preserve prior snapshots until the renderer has compared the counters.
    rows=rows.slice()
    for(const row of packet.replace||[])rows[take(row.id)]=row
    for(const update of packet.updates||[]){
      const i=take(update.id), row=rows[i]
      const snapshot={...row.snapshot,sampled_at:update.sampled_at}
      if(update.counters?.length){
        const items=snapshot.peers.items.slice()
        for(const [j,rx_bytes,tx_bytes,age_s,latency_ms] of update.counters){
          if(!Number.isInteger(j)||!items[j])throw Error('Invalid peer index')
          items[j]={...items[j],rx_bytes,tx_bytes,age_s,latency_ms}
        }
        snapshot.peers={...snapshot.peers,items}
      }
      rows[i]={...row,last_seen:update.last_seen,effective_ms:update.effective_ms,snapshot}
    }
    return changed
  }
  function open(){
    const source=stream=new EventSource('/api/live?compact=1')
    source.onmessage=e=>{
      if(source!==stream)return
      let changed,reset
      try{
        const packet=JSON.parse(e.data)
        changed=apply(packet)
        reset=new Set(packet.reset)
      }catch{
        close()
        onError()
        open()
        return
      }
      onRows(rows,changed,reset)
    }
    source.onerror=()=>{
      if(source!==stream)return
      rows=index=null
      onError() // EventSource retries with a new seed.
    }
    source.addEventListener('expired',()=>{
      if(source!==stream)return
      close()
      onExpired()
    })
  }
  open()
  return {close}
}
