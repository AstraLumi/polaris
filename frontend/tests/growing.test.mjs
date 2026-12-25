// node frontend/tests/growing.test.mjs
import assert from 'node:assert/strict'
import { pieceEnds, groupedEnds, firstPieces, nextPieces } from '../src/growing.js'

// Short lists are one piece; a small rest joins the last piece.
assert.deepEqual(pieceEnds(0, 100), [0])
assert.deepEqual(pieceEnds(100, 100), [100])
assert.deepEqual(pieceEnds(150, 100), [150])
assert.deepEqual(pieceEnds(151, 100), [100, 151])
assert.deepEqual(pieceEnds(250, 100), [100, 250])
assert.deepEqual(pieceEnds(1000, 100).length, 10)
for (const n of [1, 99, 149, 151, 777, 10000]) {
  const ends = pieceEnds(n, 100)
  assert.equal(ends.at(-1), n, 'every row is in a piece')
  assert.ok(ends.every((e, i) => e > (ends[i - 1] ?? 0)), 'no piece is empty')
}

// Groups one after another: a piece never holds rows of two of them.
assert.deepEqual(groupedEnds([10, 0, 400, 5], 150), [10, 160, 310, 410, 415])
assert.deepEqual(groupedEnds([], 150), [])

// The page opens with enough of them, or all when there are few.
assert.equal(firstPieces([10, 160, 310, 410], 300), 3)
assert.equal(firstPieces([10, 160], 300), 2)
assert.equal(firstPieces([], 300), 0)
assert.equal(firstPieces(pieceEnds(1000, 100), 100), 1)

// Growing always moves on, never past the end, and gets there quickly.
let steps = 0
for (let at = 1; at < 100; steps++) {
  const next = nextPieces(at, 100)
  assert.ok(next > at && next <= 100)
  at = next
}
assert.ok(steps < 15, `${steps} steps`)

console.log('growing: ok')
