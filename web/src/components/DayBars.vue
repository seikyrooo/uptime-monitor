<script setup lang="ts">
import { day as dayLabel, percent } from '../format'

defineProps<{ days: { day: string; uptime: number | null }[] }>()

function level(u: number | null) {
  if (u === null) return 'none'
  if (u >= 0.999) return 'good'
  if (u >= 0.95) return 'some'
  return 'bad'
}
</script>

<template>
  <span class="days">
    <span
      v-for="d in days"
      :key="d.day"
      :class="level(d.uptime)"
      :title="`${dayLabel(d.day)}: ${d.uptime === null ? 'belum dipantau' : percent(d.uptime)}`"
    />
  </span>
</template>

<style scoped>
.days {
  display: flex;
  gap: 2px;
  height: 30px;
}

.days span {
  flex: 1 1 0;
  min-width: 3px;
  border-radius: 2px;
}

.none {
  background: var(--line);
}

.good {
  background: var(--up);
}

.some {
  background: var(--paused);
}

.bad {
  background: var(--down);
}
</style>
