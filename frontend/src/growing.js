// A long list drawn a piece at a time (components/GrowingRows.vue): drawing
// thousands of rows at once froze the page for seconds.

// Where each piece of a list ends. A last piece under half the size joins
// the one before it, so a list a little over the size is still one piece.
export function pieceEnds(total, size) {
  const ends = []
  for (let at = size; total - at > size / 2; at += size) ends.push(at)
  ends.push(total)
  return ends
}

// The same for a list made of groups one after another: no piece holds rows
// of two groups.
export function groupedEnds(counts, size) {
  const ends = []
  let before = 0
  for (const n of counts) {
    if (n) ends.push(...pieceEnds(n, size).map((end) => before + end))
    before += n
  }
  return ends
}

// How many pieces the page opens with: enough for `rows` rows.
export function firstPieces(ends, rows) {
  const i = ends.findIndex((end) => end >= rows)
  return i < 0 ? ends.length : i + 1
}

// How many pieces to draw next: half as many again, so scrolling (or going
// back) far down a very long list takes a few steps, not hundreds.
export const nextPieces = (drawn, all) => Math.min(all, drawn + Math.max(1, drawn >> 1))
