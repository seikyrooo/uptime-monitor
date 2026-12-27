<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, ApiError, token, type PublicMonitor } from '../api'
import DayBars from '../components/DayBars.vue'
import { clock, percent } from '../format'
import { stateLabels } from '../monitors'

const monitors = ref<PublicMonitor[] | null>(null)
const at = ref('')
const error = ref('')
const signedIn = token.get() !== null

async function read() {
  try {
    const out = await api.status()
    monitors.value = out.monitors
    at.value = out.at
    error.value = ''
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
  }
}

let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  void read()
  timer = setInterval(read, 60_000)
})
onBeforeUnmount(() => clearInterval(timer))

const headline = computed(() => {
  const list = monitors.value ?? []
  const down = list.filter((m) => m.state === 'down')
  if (!list.length) return 'Belum ada layanan yang ditampilkan di sini.'
  if (down.length === 1) return `${down[0]!.name} sedang mati.`
  if (down.length) return `${down.length} layanan sedang mati.`
  if (list.every((m) => m.state === 'up')) return 'Semua layanan berjalan normal.'
  return 'Tidak ada layanan yang mati.'
})
</script>

<template>
  <main class="page status">
    <header>
      <p class="muted small">Status layanan</p>
      <RouterLink v-if="signedIn" to="/" class="muted small">Kembali ke dashboard</RouterLink>
    </header>

    <p v-if="error && !monitors" class="error" role="alert">{{ error }}</p>
    <p v-else-if="!monitors" class="muted">Memuat…</p>

    <template v-else>
      <h1 :class="{ bad: monitors.some((m) => m.state === 'down') }">{{ headline }}</h1>

      <ul v-if="monitors.length" class="list">
        <li v-for="m in monitors" :key="m.name">
          <div class="line">
            <span class="name">{{ m.name }}</span>
            <span class="state" :class="m.state">{{ stateLabels[m.state] }}</span>
          </div>
          <DayBars :days="m.days" />
          <div class="scale muted small">
            <span>30 hari lalu</span>
            <span class="num">{{ percent(m.uptime) }} uptime</span>
            <span>Hari ini</span>
          </div>
        </li>
      </ul>

      <p class="muted small foot">
        Diperbarui {{ clock(at) }}, dimuat ulang setiap menit.
        <span v-if="error" class="error">Gagal memuat ulang, data di atas mungkin sudah lama.</span>
      </p>
    </template>
  </main>
</template>

<style scoped>
.status {
  max-width: 720px;
  padding-top: 48px;
}

header {
  display: flex;
  justify-content: space-between;
  margin-bottom: 14px;
}

h1.bad {
  color: var(--down);
}

.list {
  display: grid;
  margin: 28px 0 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--surface);
}

.list li {
  display: grid;
  gap: 10px;
  padding: 18px;
}

.list li + li {
  border-top: 1px solid var(--line);
}

.line {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}

.name {
  font-weight: 600;
}

.scale {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}

.foot {
  margin-top: 16px;
}
</style>
