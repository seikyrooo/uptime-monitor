<script setup lang="ts">
import { ArrowLeft, Copy, Pause, Pencil, Play, RefreshCw } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { api, ApiError } from '../api'
import ResponseChart from '../components/ResponseChart.vue'
import { ago, every, lasted, moment, ms, percent, when } from '../format'
import { shown, stateLabels, type Incident, type Point, type Range } from '../monitors'
import { now } from '../now'
import { checkNow, saveMonitor, store } from '../store'

const props = defineProps<{ id: string }>()
const m = computed(() => store.monitors.find((x) => x.id === Number(props.id)))

const ranges: { value: Range; label: string }[] = [
  { value: '24h', label: '24 jam' },
  { value: '7d', label: '7 hari' },
  { value: '30d', label: '30 hari' },
]
const range = ref<Range>('24h')
const chart = ref<{ bucket: number; points: Point[]; end: Date } | null>(null)
const incidents = ref<Incident[]>([])

// Read again whenever a new check comes in.
watch(
  () => [m.value?.id, m.value?.checked, range.value] as const,
  async ([id]) => {
    if (!id) return
    try {
      const [c, list] = await Promise.all([api.chart(id, range.value), api.incidents(id)])
      chart.value = { ...c, end: new Date() }
      incidents.value = list
    } catch {
      // The page still shows the monitor; the next check tries again.
    }
  },
  { immediate: true },
)

const state = computed(() => {
  const x = m.value
  if (!x) return ''
  if (x.paused) return 'Pemantauan sedang dijeda.'
  if (x.state === 'pending')
    return x.kind === 'heartbeat' ? 'Menunggu sinyal pertama.' : 'Menunggu cek pertama.'
  return `sejak ${moment(x.since, now.value)}, sudah ${lasted(now.value.getTime() - new Date(x.since).getTime())}.`
})

const settings = computed(() => {
  const x = m.value
  if (!x) return ''
  if (x.kind === 'heartbeat') return `Heartbeat. Dianggap mati kalau tidak ada sinyal dalam ${every(x.interval)}.`
  const parts = [
    `${x.kind === 'http' ? 'HTTP' : 'TCP'}, dicek setiap ${every(x.interval)}`,
    `batas waktu ${x.timeout} detik`,
    x.failures === 1 ? 'mati sekali gagal' : `mati setelah ${x.failures} kali gagal berturut-turut`,
  ]
  let line = parts.join(', ') + '.'
  if (x.expect !== null) line += ` Harus menjawab ${x.expect}.`
  if (x.keyword) line += ` Halaman harus memuat “${x.keyword}”.`
  return line
})

const beatUrl = computed(() => (m.value?.token ? `${location.origin}/api/beat/${m.value.token}` : ''))
const copied = ref(false)
async function copy() {
  await navigator.clipboard.writeText(beatUrl.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 2000)
}

const busy = ref(false)
const error = ref('')
async function act(action: () => Promise<unknown>) {
  error.value = ''
  busy.value = true
  try {
    await action()
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

const check = () => act(() => checkNow(m.value!.id))
const togglePause = () =>
  act(() => {
    const x = m.value!
    return saveMonitor(x.id, {
      name: x.name,
      kind: x.kind,
      target: x.target,
      interval: x.interval,
      timeout: x.timeout,
      expect: x.expect,
      keyword: x.keyword,
      failures: x.failures,
      public: x.public,
      paused: !x.paused,
    })
  })
</script>

<template>
  <main class="page">
    <RouterLink to="/" class="back muted"><ArrowLeft :size="16" aria-hidden="true" /> Semua layanan</RouterLink>

    <p v-if="!store.loaded" class="muted">Memuat…</p>
    <p v-else-if="!m" class="muted">Layanan ini tidak ditemukan.</p>

    <template v-else>
      <header class="title">
        <div class="who">
          <h1>{{ m.name }}</h1>
          <a v-if="m.kind === 'http'" :href="m.target" target="_blank" rel="noreferrer" class="target num">{{ m.target }}</a>
          <span v-else-if="m.kind === 'tcp'" class="target num">{{ m.target }}</span>
        </div>
        <div class="actions">
          <button v-if="m.kind !== 'heartbeat' && !m.paused" class="button" :disabled="busy" @click="check">
            <RefreshCw :size="16" aria-hidden="true" :class="{ spin: busy }" /> Cek sekarang
          </button>
          <button class="button" :disabled="busy" @click="togglePause">
            <component :is="m.paused ? Play : Pause" :size="16" aria-hidden="true" />
            {{ m.paused ? 'Lanjutkan' : 'Jeda' }}
          </button>
          <RouterLink :to="`/layanan/${m.id}/ubah`" class="button"><Pencil :size="16" aria-hidden="true" /> Ubah</RouterLink>
        </div>
      </header>

      <p class="status">
        <span class="state" :class="shown(m)">{{ stateLabels[shown(m)] }}</span>
        <span>{{ state }}</span>
      </p>
      <p v-if="error" class="error" role="alert">{{ error }}</p>

      <dl class="facts">
        <div>
          <dt>Cek terakhir</dt>
          <dd v-if="m.checked">
            {{ ago(m.checked, now) }}: <span :class="{ error: m.recent.at(-1)?.ok === false }">{{ m.message }}</span>
            <span v-if="m.ms !== null" class="num muted"> · {{ ms(m.ms) }}</span>
          </dd>
          <dd v-else class="muted">Belum ada</dd>
        </div>
        <div v-for="r in ranges" :key="r.value">
          <dt>Uptime {{ r.label }}</dt>
          <dd class="num big">{{ percent(m.uptime[r.value]) }}</dd>
        </div>
      </dl>
      <p class="muted small">{{ settings }}</p>

      <section v-if="m.kind === 'heartbeat' && beatUrl" class="beat">
        <h2>URL sinyal</h2>
        <p class="muted">
          Panggil dengan GET, POST, atau HEAD setiap job selesai dengan baik. Simpan URL ini seperti kata sandi:
          siapa pun yang tahu bisa mengirim sinyal.
        </p>
        <div class="copy">
          <code class="num">{{ beatUrl }}</code>
          <button class="button" type="button" @click="copy">
            <Copy :size="16" aria-hidden="true" /> {{ copied ? 'Tersalin' : 'Salin' }}
          </button>
        </div>
        <p class="muted small">Contoh di crontab, sinyal hanya terkirim kalau skripnya berhasil:</p>
        <pre class="num">0 2 * * * /opt/backup.sh &amp;&amp; curl -fsS -m 10 --retry 3 {{ beatUrl }} &gt;/dev/null</pre>
      </section>

      <section v-if="m.kind !== 'heartbeat'" class="panel">
        <div class="panel-head">
          <h2>Waktu respons</h2>
          <div class="tabs" role="tablist">
            <button
              v-for="r in ranges"
              :key="r.value"
              role="tab"
              :aria-selected="range === r.value"
              :class="{ on: range === r.value }"
              @click="range = r.value"
            >
              {{ r.label }}
            </button>
          </div>
        </div>
        <p v-if="chart && !chart.points.length" class="muted empty">Belum ada cek dalam rentang ini.</p>
        <ResponseChart
          v-else-if="chart"
          :points="chart.points"
          :bucket="chart.bucket"
          :range="range"
          :end="chart.end"
        />
        <p class="muted small legend"><span class="swatch" /> Cek yang gagal</p>
      </section>

      <section class="panel">
        <h2>Gangguan</h2>
        <p v-if="!incidents.length" class="muted">Belum pernah mati sejak dipantau.</p>
        <table v-else>
          <thead>
            <tr>
              <th>Mulai</th>
              <th>Lama</th>
              <th>Penyebab</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="i in incidents" :key="i.id" :class="{ open: !i.ended }">
              <td class="num">{{ when(i.started, now) }}</td>
              <td>
                <template v-if="i.ended">{{ lasted(new Date(i.ended).getTime() - new Date(i.started).getTime()) }}</template>
                <span v-else class="error">Masih berlangsung</span>
              </td>
              <td>{{ i.reason || '–' }}</td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>
  </main>
</template>

<style scoped>
.back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 20px;
  text-decoration: none;
}

.back:hover {
  color: var(--text);
}

.title {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.who {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.target {
  color: var(--muted);
  overflow-wrap: anywhere;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.spin {
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.status {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-top: 18px;
  font-size: 1.05rem;
}

.status .state {
  font-weight: 600;
}

.facts {
  display: grid;
  grid-template-columns: minmax(0, 2fr) repeat(3, minmax(0, 1fr));
  gap: 16px;
  margin: 22px 0 10px;
  padding: 16px 0;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
}

dt {
  color: var(--muted);
  font-size: 0.82rem;
}

dd {
  margin: 2px 0 0;
}

.big {
  font-size: 1.15rem;
}

.panel,
.beat {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
  margin-top: 36px;
}

.panel-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.tabs {
  display: flex;
  gap: 2px;
  padding: 2px;
  border-radius: var(--radius);
  background: var(--raised);
}

.tabs button {
  padding: 4px 12px;
  border: 0;
  border-radius: 6px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.tabs button.on {
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.08);
}

.empty {
  padding: 40px 0;
}

.legend {
  display: flex;
  align-items: center;
  gap: 6px;
}

.swatch {
  width: 12px;
  height: 6px;
  border-radius: 1px;
  background: var(--down);
}

.copy {
  display: flex;
  gap: 8px;
  align-items: center;
}

.copy code {
  flex: 1;
  min-width: 0;
  padding: 9px 12px;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius);
  background: var(--surface);
  overflow-wrap: anywhere;
}

pre {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--raised);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 0.82rem;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th {
  padding: 0 12px 8px 0;
  color: var(--muted);
  font-size: 0.82rem;
  font-weight: 500;
  text-align: left;
}

td {
  padding: 10px 12px 10px 0;
  border-top: 1px solid var(--line);
  vertical-align: top;
}

@media (max-width: 640px) {
  .facts {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .facts > div:first-child {
    grid-column: 1 / -1;
  }

  .copy {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
