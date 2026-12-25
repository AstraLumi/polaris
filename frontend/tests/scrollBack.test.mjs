// node frontend/tests/scrollBack.test.mjs
import assert from 'node:assert/strict'
import { scrollFor } from '../src/scrollBack.js'

// A new page opens at its top; the same page with other filters stays put,
// and a #part is left to the page.
const at = (path, hash = '') => ({ path, hash })
assert.deepEqual(scrollFor(at('/events/3'), at('/events'), null), { top: 0, left: 0 })
assert.equal(scrollFor(at('/events'), at('/events'), null), false)
assert.equal(scrollFor(at('/settings', '#calendar'), at('/calendar'), null), false)
assert.deepEqual(scrollFor(at('/events'), at('/events/3'), { top: 0, left: 0 }), { top: 0, left: 0 })

// Going back waits for the page to be tall enough, scrolling on meanwhile.
const listeners = new Map()
const scrolls = []
globalThis.window = {
  innerHeight: 800,
  scrollY: 0,
  addEventListener: (e, f) => listeners.set(e, f),
  removeEventListener: (e) => listeners.delete(e),
  scrollTo(x, y) {
    this.scrollY = y
    scrolls.push(y)
  },
}
globalThis.document = { documentElement: { scrollHeight: 800 } }
let frames = []
globalThis.requestAnimationFrame = (f) => frames.push(f)
const frame = (height) => {
  document.documentElement.scrollHeight = height
  const now = frames
  frames = []
  now.forEach((f) => f())
}
const back = () => {
  document.documentElement.scrollHeight = 800
  return scrollFor(at('/events'), at('/events/3'), { top: 3000, left: 0 })
}

let going = back()
frame(800)
frame(2000)
frame(3000)
frame(3900)
assert.deepEqual(await going, { top: 3000, left: 0 })
assert.deepEqual(scrolls, [1200, 2200], 'scrolled as far as the page went')
assert.equal(listeners.size, 0, 'nothing left listening')

going = back()
frame(1000)
listeners.get('wheel')()
frame(9000)
assert.equal(await going, false, 'the reader scrolled: left alone')

const first = back()
const second = back()
frame(9000)
assert.equal(await first, false, 'only the latest navigation counts')
assert.deepEqual(await second, { top: 3000, left: 0 })

console.log('scrollBack: ok')
