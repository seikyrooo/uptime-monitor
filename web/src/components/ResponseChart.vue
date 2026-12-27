<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { clock, ms, when } from '../format'
import type { Point, Range } from '../monitors'

const props = defineProps<{ points: Point[]; bucket: number; range: Range; end: Date }>()

const windows: Record<Range, number> = { '24h': 86400, '7d': 7 * 86400, '30d': 30 * 86400 }
const monthNames = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

const box = ref<HTMLElement>()
const width = ref(320)
let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(([entry]) => {
    if (entry) width.value = Math.max(280, Math.round(entry.contentRect.width))
  })
  if (box.value) observer.observe(box.value)
})
onBeforeUnmount(() => observer?.disconnect())

const left = 48
const right = 8
const top = 8
const plotH = 150
const failY = top + plotH + 8
const height = failY + 30

const span = computed(() => {
  const end = props.end.getTime()
  return { start: end - windows[props.range] * 1000, end }
})
const plotW = computed(() => width.value - left - right)
const x = (t: number) => left + ((t - span.value.start) / (span.value.end - span.value.start)) * plotW.value

/** A round top for the axis: 1, 2 or 5 times a power of ten. */
const yMax = computed(() => {
  const highest = Math.max(0, ...props.points.map((p) => p.ms ?? 0))
  if (highest <= 0) return 100
  const step = 10 ** Math.floor(Math.log10(highest))
  return ([1, 2, 5, 10].map((f) => f * step).find((v) => v >= highest) ?? highest)
})
const y = (v: number) => top + plotH - (v / yMax.value) * plotH

const parsed = computed(() =>
  props.points.map((p) => ({ ...p, t: new Date(p.at).getTime() })).sort((a, b) => a.t - b.t),
)

/** The line, broken where buckets have no response time. */
const line = computed(() => {
  let d = ''
  let last = -Infinity
  for (const p of parsed.value) {
    if (p.ms === null) {
      last = -Infinity
      continue
    }
    const joined = p.t - last <= props.bucket * 1500
    // A lone point is drawn as a dot by the round line cap.
    d += joined ? `L${x(p.t).toFixed(1)} ${y(p.ms).toFixed(1)}` : `M${x(p.t).toFixed(1)} ${y(p.ms).toFixed(1)}h0.01`
    last = p.t
  }
  return d
})

const bucketW = computed(() => Math.max(2, (props.bucket * 1000 * plotW.value) / (span.value.end - span.value.start) - 1))
const failures = computed(() => parsed.value.filter((p) => p.failed > 0))

const yTicks = computed(() => [0, yMax.value / 2, yMax.value])

/** Labels along the bottom, far enough apart to read. */
const xTicks = computed(() => {
  const out: { t: number; label: string }[] = []
  const start = new Date(span.value.start)
  if (props.range === '24h') {
    const d = new Date(start)
    d.setMinutes(0, 0, 0)
    d.setHours(Math.ceil((d.getHours() + 1) / 6) * 6)
    for (; d.getTime() < span.value.end; d.setHours(d.getHours() + 6))
      out.push({ t: d.getTime(), label: `${String(d.getHours()).padStart(2, '0')}:00` })
    return out
  }
  const days = windows[props.range] / 86400
  const every = Math.max(1, Math.ceil(64 / (plotW.value / days)))
  const d = new Date(start)
  d.setHours(24, 0, 0, 0)
  for (let i = 0; d.getTime() < span.value.end; d.setDate(d.getDate() + 1), i++)
    if (i % every === 0) out.push({ t: d.getTime(), label: `${d.getDate()} ${monthNames[d.getMonth()]}` })
  return out
})

/** Labels near either edge are kept inside the chart. */
function anchor(t: number) {
  const at = x(t)
  if (at < left + 20) return 'start'
  if (at > width.value - right - 20) return 'end'
  return 'middle'
}

const active = ref<(typeof parsed.value)[number] | null>(null)

function hover(event: PointerEvent) {
  const rect = (event.currentTarget as SVGElement).getBoundingClientRect()
  const t = span.value.start + ((event.clientX - rect.left - left) / plotW.value) * (span.value.end - span.value.start)
  let best: (typeof parsed.value)[number] | null = null
  for (const p of parsed.value)
    if (!best || Math.abs(p.t + props.bucket * 500 - t) < Math.abs(best.t + props.bucket * 500 - t)) best = p
  active.value = best && Math.abs(best.t + props.bucket * 500 - t) <= props.bucket * 1000 * 1.5 ? best : null
}

const tip = computed(() => {
  const p = active.value
  if (!p) return null
  const end = new Date(p.t + props.bucket * 1000).toISOString()
  const from = new Date(p.t).toISOString()
  return {
    left: Math.min(Math.max(x(p.t) - 80, 0), width.value - 170),
    when:
      props.range === '24h'
        ? `${clock(from)}–${clock(end)}`
        : `${when(from)} – ${new Date(from).getDate() === new Date(end).getDate() ? clock(end) : when(end)}`,
    ms: p.ms === null ? 'Tidak ada jawaban' : `Rata-rata ${ms(p.ms)}`,
    checks: `${p.checks} cek${p.failed ? `, ${p.failed} gagal` : ''}`,
  }
})

const summary = computed(() => {
  const times = props.points.flatMap((p) => (p.ms === null ? [] : [p.ms]))
  const failed = props.points.reduce((n, p) => n + p.failed, 0)
  if (!times.length) return `Tidak ada jawaban berhasil dalam rentang ini, ${failed} cek gagal.`
  const avg = Math.round(times.reduce((a, b) => a + b, 0) / times.length)
  return `Waktu respons rata-rata ${ms(avg)}, paling lambat ${ms(Math.max(...times))}. ${failed} cek gagal.`
})
</script>

<template>
  <div ref="box" class="chart">
    <p class="sr-only">{{ summary }}</p>
    <svg
      :width="width"
      :height="height"
      :viewBox="`0 0 ${width} ${height}`"
      aria-hidden="true"
      @pointermove="hover"
      @pointerleave="active = null"
    >
      <g class="grid">
        <template v-for="v in yTicks" :key="v">
          <line :x1="left" :x2="width - right" :y1="y(v)" :y2="y(v)" />
          <text :x="left - 8" :y="y(v) + 4" text-anchor="end">{{ v === 0 ? '0' : ms(v) }}</text>
        </template>
        <text v-for="t in xTicks" :key="t.t" :x="x(t.t)" :y="height - 4" :text-anchor="anchor(t.t)">{{ t.label }}</text>
      </g>
      <rect :x="left" :y="failY" :width="plotW" height="6" rx="2" class="fail-track" />
      <rect
        v-for="p in failures"
        :key="p.t"
        :x="x(p.t)"
        :y="failY"
        :width="bucketW"
        height="6"
        rx="1"
        class="fail"
      />
      <path :d="line" class="line" />
      <template v-if="active">
        <line :x1="x(active.t)" :x2="x(active.t)" :y1="top" :y2="failY + 6" class="cursor" />
        <circle v-if="active.ms !== null" :cx="x(active.t)" :cy="y(active.ms)" r="4" class="dot" />
      </template>
    </svg>
    <div v-if="tip" class="tip" :style="{ left: `${tip.left}px` }">
      <span class="muted">{{ tip.when }}</span>
      <span class="num">{{ tip.ms }}</span>
      <span :class="{ error: active?.failed }">{{ tip.checks }}</span>
    </div>
  </div>
</template>

<style scoped>
.chart {
  position: relative;
  width: 100%;
  min-width: 0;
  touch-action: pan-y;
}

svg {
  display: block;
  overflow: visible;
}

.grid line {
  stroke: var(--line);
  stroke-width: 1;
}

.grid text {
  fill: var(--muted);
  font-family: var(--mono);
  font-size: 10.5px;
}

.line {
  fill: none;
  stroke: var(--text);
  stroke-width: 2;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.fail-track {
  fill: var(--raised);
}

.fail {
  fill: var(--down);
}

.cursor {
  stroke: var(--line-strong);
  stroke-dasharray: 3 3;
}

.dot {
  fill: var(--text);
  stroke: var(--surface);
  stroke-width: 2;
}

.tip {
  position: absolute;
  top: 0;
  display: grid;
  gap: 1px;
  width: 170px;
  padding: 8px 10px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface);
  box-shadow: 0 4px 14px rgb(0 0 0 / 0.08);
  font-size: 0.82rem;
  pointer-events: none;
}
</style>
