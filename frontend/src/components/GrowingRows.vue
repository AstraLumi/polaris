<template>
  <!-- A long list's first rows, and more as the reader nears the end of
       them. A list of up to one and a half times `size` is drawn whole.
         <GrowingRows :items="list" v-slot="{ rows }"> … v-for="x in rows"
       `pieces` gives the same rows in pieces, for a list laid out in columns:
       each piece keeps its own, so rows don't move as more are drawn. A page
       of several lists is one GrowingRows with its own `cuts` (groupedEnds):
       were each to grow by itself, the ones above would push the page down. -->
  <slot :rows="rows" :pieces="pieces" />
  <div v-if="shownEnds.length < ends.length" ref="edge" aria-hidden="true"></div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { pieceEnds, firstPieces, nextPieces } from '../growing'

const props = defineProps({
  items: { type: Array, required: true },
  size: { type: Number, default: 100 },
  cuts: { type: Array, default: null },
})

const drawn = ref(0) // pieces, once more than the first were
const ends = computed(() => props.cuts || pieceEnds(props.items.length, props.size))
const shownEnds = computed(() => ends.value.slice(0, Math.max(drawn.value, firstPieces(ends.value, props.size))))
const rows = computed(() => {
  const end = shownEnds.value[shownEnds.value.length - 1] ?? 0
  return end < props.items.length ? props.items.slice(0, end) : props.items
})
const pieces = computed(() => shownEnds.value.map((end, i) => props.items.slice(i ? shownEnds.value[i - 1] : 0, end)))

// The next rows are drawn while the end of these is still a good way off.
const edge = ref(null)
const observer = new IntersectionObserver(
  async (entries) => {
    if (!entries[entries.length - 1].isIntersecting) return
    drawn.value = nextPieces(shownEnds.value.length, ends.value.length)
    await nextTick()
    // Watched afresh, or an end that is still near would say nothing more.
    if (edge.value) {
      observer.unobserve(edge.value)
      observer.observe(edge.value)
    }
  },
  { rootMargin: '1500px 0px' },
)
watch(
  edge,
  (el, old) => {
    if (old) observer.unobserve(old)
    if (el) observer.observe(el)
  },
  { flush: 'post' },
)
onBeforeUnmount(() => observer.disconnect())
</script>
