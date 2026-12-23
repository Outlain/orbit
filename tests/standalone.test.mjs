import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { Script } from 'node:vm'

const folder = new URL('../frontend/', import.meta.url)
const read = file => readFileSync(new URL(file, folder), 'utf8')
const html = read('index.html')

test('all scripts, stylesheets and fonts are bundled and the scripts compile', () => {
  const sources = [...html.matchAll(/<(?:script|link)\b[^>]*\b(?:src|href)="([^"]+)"/g)].map(m => m[1])
  assert.ok(sources.includes('app.js') && sources.includes('flat-map.js'))
  for (const file of sources) {
    assert.match(file, /^[a-z-]+\.(?:css|js)$/)
    const source = read(file)
    if (file.endsWith('.js')) new Script(source, {filename: file})
  }
  assert.match(html, /url\(font\.woff2\)/)
  assert.equal(readFileSync(new URL('font.woff2', folder)).subarray(0, 4).toString(), 'wOF2')
  assert.match(read('font-license.txt'), /SIL OPEN FONT LICENSE/i)
})

test('the simulation ships only static assets and has no live network adapter', () => {
  for (const file of readdirSync(folder)) {
    assert.match(file, /^(?:[a-z-]+\.(?:css|js)|index\.html|font\.woff2|font-license\.txt)$/)
    if (/\.(css|js|html)$/.test(file)) {
      const source = read(file)
      assert.doesNotMatch(source, /\b(?:fetch|WebSocket|XMLHttpRequest|EventSource|sendBeacon)\s*\(/)
      assert.doesNotMatch(source, /(?:\bsrc=|\bhref=|url\()\s*["']?(?:https?:)?\/\//i)
    }
  }
})

test('each draft snapshot example uses synthetic, address-free data', () => {
  const schema = JSON.parse(read('../shared/node-snapshot.schema.json'))
  assert.deepEqual(schema.examples.map(s => s.coin).sort(), ['BTC','XMR','XRP'])
  for (const report of schema.examples) {
    for (const field of schema.required) assert.ok(Object.hasOwn(report, field), field)
    for (const origin of Object.values(report.origin)) assert.equal(origin.ip, null)
    for (const peer of report.peers.items ?? []) assert.equal(peer.ip, null)
  }
})
