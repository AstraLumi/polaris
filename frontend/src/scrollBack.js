// Where a page opens: a new one at its top; one reached with Back or Forward
// (or reloaded) where it was left. The router gives the place it was left at
// (router.js, scrollBehavior), but a page fills in after it opens, so the
// place may not be there yet: this waits for the page to grow tall enough.
// A long list (GrowingRows.vue) draws on as it is scrolled, so meanwhile the
// page is kept scrolled as far down as it goes. Any touch of the reader's
// ends the wait.
const WAIT_MS = 5000
const TOUCHES = ['wheel', 'touchstart', 'pointerdown', 'keydown']

let latest = 0

export function scrollFor(to, from, saved) {
  const run = ++latest
  if (!saved) {
    // Filters and tabs kept in the address change it without leaving the
    // page, and a page finds its own #part.
    return to.path === from.path || to.hash ? false : { top: 0, left: 0 }
  }
  return saved.top > 0 ? whenTallEnough(saved, () => run === latest) : saved
}

function whenTallEnough(place, wanted) {
  return new Promise((resolve) => {
    const until = performance.now() + WAIT_MS
    let touched = false
    const onTouch = () => (touched = true)
    for (const e of TOUCHES) window.addEventListener(e, onTouch, { capture: true, passive: true })
    const end = (result) => {
      for (const e of TOUCHES) window.removeEventListener(e, onTouch, { capture: true })
      resolve(result)
    }
    const look = () => {
      if (touched || !wanted() || performance.now() > until) return end(false)
      const lowest = document.documentElement.scrollHeight - window.innerHeight
      if (lowest >= place.top) return end(place)
      if (lowest > window.scrollY) window.scrollTo(place.left || 0, lowest)
      requestAnimationFrame(look)
    }
    look()
  })
}
