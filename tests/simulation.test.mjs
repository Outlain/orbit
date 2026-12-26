import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'

// Orbit uses classic browser scripts. Read their declarations without starting the UI.
function load(file, names, context = {}) {
  const source = readFileSync(new URL('../frontend/' + file, import.meta.url), 'utf8')
  return runInNewContext(source + '\n;({' + names + '})', context, { filename: file })
}

const { TrafficSampler } = load('polling.js', 'TrafficSampler')
const { resolveOrigin } = load('origins.js', 'resolveOrigin')
const { connected, setReport } = load('locations.js', 'connected, setReport')
const { blockData, atTip } = load('blocks.js', 'blockData, atTip')

test('a poll groups bytes by peer and direction, with no repeats in idle windows', () => {
  const sampler = new TrafficSampler(250)
  const a = { rx: 0, tx: 0 }
  const b = { rx: 0, tx: 0 }
  const events = []
  const advance = time => sampler.advance(time, [], 1, () => 0, (...event) => events.push(event))
  sampler.record(a, false, 12)
  sampler.record(a, true, 5)
  sampler.record(a, false, 7)
  sampler.record(b, false, 8)
  advance(249)
  assert.equal(events.length, 0)
  advance(250)
  assert.deepEqual(events, [[a, false, 19, 250], [a, true, 5, 250], [b, false, 8, 250]])
  advance(1000)
  assert.equal(events.length, 3)
  assert.deepEqual(a, { rx: 19, tx: 5 })
  assert.deepEqual(b, { rx: 8, tx: 0 })
})

test('skipped frames and slower polls preserve traffic totals', () => {
  function simulate(interval) {
    const sampler = new TrafficSampler(interval)
    const peer = { rx: 0, tx: 0 }
    const stamps = []
    sampler.advance(2000, [peer], 1, () => 0, (_, tx, bytes, at) => stamps.push(at))
    return { peer, stamps }
  }
  const fast = simulate(250)
  const slow = simulate(2000)
  assert.deepEqual(fast.stamps, [250, 500, 750, 1000, 1250, 1500, 1750, 2000])
  assert.deepEqual(slow.stamps, [2000])
  assert.deepEqual(fast.peer, slow.peer)
  assert.ok(fast.peer.tx > 0)
})

test('changing the polling interval preserves counters without replaying old traffic', () => {
  const sampler = new TrafficSampler(250)
  const peer = { rx: 0, tx: 0 }
  sampler.record(peer, true, 100)
  sampler.changeInterval(500, 120)
  sampler.record(peer, true, 7)
  const events = []
  sampler.advance(620, [], 1, () => 0, (...event) => events.push(event))
  assert.deepEqual(events, [[peer, true, 7, 620]])
  assert.equal(peer.tx, 107)
})

const config = {
  cities: ['A', 'B'], status: ['up', 'up'], preferred: 0, privateVia: 'auto',
  split: false, remember: true, delay: 60, fallback: 'C'
}

test('split view separates direct peers and keeps Tor and I2P on the selected anchor', () => {
  const single = resolveOrigin(config, null, 0)
  assert.equal(single.mismatch, true)
  assert.deepEqual([...single.anchors], ['A', 'A', 'A', 'A'])
  const split = { ...config, split: true, preferred: 1 }
  assert.deepEqual([...resolveOrigin(split, null, 0).anchors], ['A', 'B', 'B', 'B'])
  const manual = resolveOrigin({ ...split, privateVia: '4' }, null, 0)
  assert.deepEqual([...manual.anchors], ['A', 'B', 'A', 'A'])
})

test('failover is immediate and a recovered preferred location must stabilize', () => {
  const initial = resolveOrigin(config, null, 0)
  const alternate = resolveOrigin({ ...config, status: ['unknown', 'up'] }, initial, 1)
  assert.equal(alternate.city, 'B')
  const recovered = resolveOrigin(config, alternate, 10)
  assert.equal(recovered.city, 'B')
  assert.equal(resolveOrigin(config, recovered, 69).remaining, 1)
  assert.equal(resolveOrigin(config, recovered, 70).city, 'A')
})

test('missing lookups expire to fallback without disconnecting a private peer', () => {
  const lost = { ...config, status: ['unknown', 'unknown'] }
  const initial = resolveOrigin(config, null, 0)
  const recent = resolveOrigin(lost, initial, 10)
  assert.equal(recent.source, 'Last known')
  const fallback = resolveOrigin(lost, recent, 70)
  assert.equal(fallback.source, 'Fallback')
  assert.deepEqual([...fallback.anchors], ['C', 'C', 'C', 'C'])
  const n = { ticker: 'XMR', trial: {}, origin: resolveOrigin({ ...lost, fallback: '' }, null, 0) }
  assert.equal(n.origin.source, 'Unlocated')
  setReport(n, 'i2p')
  assert.equal(connected({ n, network: 3 }), true)
  assert.equal(connected({ n, network: 0 }), false)
  assert.equal(n.waiting, true)
})

test('flat maps fit all hemispheres and leave room for satellite markers', () => {
  for (const [w, h] of [[320, 318], [850, 480]]) {
    const { worldMap } = load('flat-map.js', 'worldMap', {
      w, h, canvas: { width: w, height: h },
      document: { createElement: () => ({ getContext: () => ({ setTransform() {} }) }) }
    })
    // Only the projection and camera are under test here.
    worldMap.paint = () => {}
    const ctx = { getTransform() {}, drawImage() {} }
    for (const single of [true, false]) {
      worldMap.draw(ctx, '#ffffff', single, false)
      const center = worldMap.project(0, 0)
      assert.equal(center[0], w / 2)
      assert.ok(worldMap.project(0, 45)[1] < center[1])
      assert.ok(worldMap.project(90, 0)[0] > center[0])
      worldMap.draw(ctx, '#ffffff', single, true)
      assert.ok(worldMap.project(0, 0)[0] < center[0])
      for (const lat of [-90, -45, 0, 45, 90]) {
        for (const lng of [-180, 0, 180]) {
          const [x, y, visible] = worldMap.project(lng, lat)
          assert.ok(x >= 0 && x <= w && y >= 0 && y <= h && visible > 0)
        }
      }
    }
  }
})

test('block and ledger metadata are stable across replays', () => {
  for (const i of [0, 1, 2]) {
    const { tx, size } = blockData({ i }, 42)
    const replay = blockData({ i }, 42)
    assert.equal(replay.tx, tx)
    assert.equal(replay.size, size)
    assert.ok(tx > 0)
  }
})

test('a small touch nudge follows the newest block while a deliberate scroll stays put', () => {
  const firstElementChild = { offsetWidth: 100 }
  assert.equal(atTip({ firstElementChild, scrollLeft: 5 }), true)
  assert.equal(atTip({ firstElementChild, scrollLeft: 120 }), false)
})

test('coastline bands preserve ordered boundaries at the date line and both hemispheres', () => {
  const { landBands } = load('earth.js', 'landBands')
  assert.ok(landBands.length >= 240)
  for (const edges of landBands) {
    assert.equal(edges.length % 2, 0)
    assert.ok(edges.every((n, i) => n >= 0 && n <= 1440 && (!i || edges[i-1] < n)))
  }
  const isLand = (lon, lat) => {
    const edges = landBands[Math.floor((90-lat)*landBands.length/180)]
    return edges.filter(edge => edge <= (lon+180)*4).length % 2 === 1
  }
  assert.equal(isLand(-100, 40), true)
  assert.equal(isLand(135, -25), true)
  assert.equal(isLand(-30, 0), false)
  assert.equal(isLand(179, 25), false)
  assert.equal(isLand(-179, 25), false)
})
