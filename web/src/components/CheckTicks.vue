<script setup lang="ts">
import { computed } from 'vue'
import { clock, ms } from '../format'
import type { Tick } from '../monitors'

const props = withDefaults(defineProps<{ recent: Tick[]; slots?: number }>(), { slots: 40 })

/** The last checks, right-aligned, with empty slots before the first. */
const cells = computed(() => {
  const ticks = props.recent.slice(-props.slots)
  return [...Array<Tick | null>(props.slots - ticks.length).fill(null), ...ticks]
})

const label = computed(() => {
  const n = props.recent.length
  if (!n) return 'Belum ada cek'
  const failed = props.recent.filter((t) => !t.ok).length
  return `${n} cek terakhir, ${failed ? `${failed} gagal` : 'semua berhasil'}`
})
</script>

<template>
  <span class="ticks" role="img" :aria-label="label">
    <span
      v-for="(t, i) in cells"
      :key="i"
      :class="t ? (t.ok ? 'ok' : 'fail') : 'empty'"
      :title="t ? `${clock(t.at)} · ${t.ok ? ms(t.ms) : 'gagal'}` : undefined"
    />
  </span>
</template>

<style scoped>
.ticks {
  display: flex;
  align-items: stretch;
  gap: 2px;
  height: 22px;
}

.ticks span {
  flex: 1 1 0;
  min-width: 2px;
  max-width: 5px;
  border-radius: 1.5px;
}

.ok {
  background: var(--up);
}

.fail {
  background: var(--down);
}

.empty {
  background: var(--line);
}
</style>
