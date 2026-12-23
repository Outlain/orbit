import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'

const source = readFileSync(new URL('../backend/feed.js', import.meta.url), 'utf8')
const rows = JSON.parse(readFileSync(new URL('../shared/node-snapshot.schema.json', import.meta.url))).examples
  .map((sample, index) => {
    const id = (index + 10).toString(16).repeat(24)
    const snapshot = { ...sample, node_id: id }
    return { id, snapshot, name: sample.coin, coin: sample.coin, online: true,
      connected: true, effective_ms: 250, last_seen: sample.sampled_at }
  })

function feed() {
  const sources = [], reports = []
  let errors = 0, expired = 0
  class EventSource extends EventTarget {
    constructor(url) {
      super()
      assert.equal(url, '/api/live?compact=1')
      sources.push(this)
    }
    send(frame) { this.onmessage({ data: JSON.stringify(frame) }) }
    close() { this.closed = true }
  }
  const subscribe = runInNewContext(source + '\n;orbitFeed', { EventSource })
  const stream = subscribe((nodes, ids) => {
    // Capture the visible state before a later packet can change it.
    reports.push({ nodes: structuredClone(nodes), changed: ids && [...ids] })
  }, () => errors++, () => expired++)
  return {
    stream, reports,
    get current() { return sources.at(-1) },
    get errors() { return errors },
    get expired() { return expired }
  }
}

function update(index = 0) {
  return {
    id: rows[0].id, last_seen: '2026-12-22T20:00:01Z', sampled_at: '2026-12-22T20:00:01Z',
    effective_ms: 500, counters: [[index, '9007199254740995', '12', 45, 0.25]]
  }
}

test('compact updates preserve exact counters, unrelated peers and unchanged collectors', () => {
  const f = feed()
  f.current.send({ nodes: rows })
  f.current.send({ seq: 1, updates: [update()] })
  const { nodes, changed } = f.reports.at(-1)
  assert.deepEqual(changed, [rows[0].id])
  assert.deepEqual(nodes.slice(1), rows.slice(1))
  assert.equal(nodes[0].last_seen, update().last_seen)
  assert.equal(nodes[0].effective_ms, 500)
  assert.equal(nodes[0].snapshot.sampled_at, update().sampled_at)
  const [first, second] = rows[0].snapshot.peers.items
  assert.deepEqual(nodes[0].snapshot.peers.items, [
    { ...first, rx_bytes: '9007199254740995', tx_bytes: '12', age_s: 45, latency_ms: 0.25 }, second
  ])
  f.current.send({ seq: 2 })
  assert.deepEqual(f.reports.at(-1), { nodes, changed: [] })
  f.stream.close()
})

test('replacement rows retire closed peers, offline nodes and revoked registrations', () => {
  const f = feed()
  f.current.send({ nodes: rows })
  const reduced = structuredClone(rows[0])
  reduced.snapshot.peers.items.pop()
  reduced.snapshot.peers.total--
  const offline = { ...rows[1], online: false, connected: false, snapshot: null }
  f.current.send({ seq: 1, replace: [offline, reduced] })
  assert.deepEqual(f.reports.at(-1).nodes, [reduced, offline, rows[2]])
  f.current.send({ nodes: [rows[0]] })
  f.current.send({ seq: 1, updates: [update()] })
  assert.equal(f.reports.at(-1).nodes.length, 1)
  assert.equal(f.reports.at(-1).nodes[0].effective_ms, 500)
  assert.equal(f.errors, 0)
  f.current.dispatchEvent(new Event('expired'))
  assert.equal(f.expired, 1)
  f.stream.close()
})

test('sequence gaps, stale identities and missing peers require a fresh connection', () => {
  for (const packet of [
    { seq: 2 },
    { seq: 1, updates: [{ ...update(), id: 'f'.repeat(24) }] },
    { seq: 1, updates: [update(100)] }
  ]) {
    const f = feed()
    const first = f.current
    first.send({ nodes: rows })
    first.send(packet)
    assert.equal(f.errors, 1)
    assert.equal(f.reports.length, 1)
    assert.equal(first.closed, true)
    assert.notEqual(f.current, first)
    f.current.send({ nodes: [rows[1]] })
    assert.deepEqual(f.reports.at(-1).nodes, [rows[1]])
    f.stream.close()
  }
})
