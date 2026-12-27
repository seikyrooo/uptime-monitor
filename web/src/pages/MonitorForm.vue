<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ApiError } from '../api'
import { every } from '../format'
import { intervals, kinds, waits, type Kind, type MonitorInput } from '../monitors'
import { addMonitor, deleteMonitor, saveMonitor, store } from '../store'

const props = defineProps<{ id?: string }>()
const router = useRouter()

const blank: MonitorInput = {
  name: '',
  kind: 'http',
  target: '',
  interval: 60,
  timeout: 10,
  expect: null,
  keyword: '',
  failures: 2,
  paused: false,
  public: false,
}
const form = reactive<MonitorInput>({ ...blank })
const editing = computed(() => (props.id ? store.monitors.find((m) => m.id === Number(props.id)) : undefined))
const missing = computed(() => props.id !== undefined && store.loaded && !editing.value)
const advanced = ref(false)

// The form is filled once, when the monitor has been read; later updates
// from the server do not overwrite what is being typed.
let filled = false
watch(
  editing,
  (m) => {
    if (!m || filled) return
    filled = true
    Object.assign(form, {
      name: m.name,
      kind: m.kind,
      target: m.target,
      interval: m.interval,
      timeout: m.timeout,
      expect: m.expect,
      keyword: m.keyword,
      failures: m.failures,
      paused: m.paused,
      public: m.public,
    })
    advanced.value = m.timeout !== 10 || m.expect !== null || m.keyword !== '' || m.failures !== (m.kind === 'heartbeat' ? 1 : 2)
  },
  { immediate: true },
)

function pickKind(kind: Kind) {
  if (kind === form.kind) return
  const wasHeartbeat = form.kind === 'heartbeat'
  form.kind = kind
  if (kind === 'heartbeat') Object.assign(form, { interval: 3600, failures: 1 })
  else if (wasHeartbeat) Object.assign(form, { interval: 60, failures: 2 })
}

const choices = computed(() => {
  const list = form.kind === 'heartbeat' ? waits : intervals
  return list.includes(form.interval) ? list : [...list, form.interval].sort((a, b) => a - b)
})

const expect = computed({
  get: () => (form.expect === null ? '' : String(form.expect)),
  set: (v: string) => {
    const n = Number.parseInt(v, 10)
    form.expect = v.trim() === '' || Number.isNaN(n) ? null : n
  },
})

const error = ref('')
const busy = ref(false)

async function save() {
  error.value = ''
  busy.value = true
  try {
    const m = editing.value ? await saveMonitor(editing.value.id, { ...form }) : await addMonitor({ ...form })
    await router.replace(`/layanan/${m.id}`)
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
  } finally {
    busy.value = false
  }
}

async function remove() {
  const m = editing.value
  if (!m || !confirm(`Hapus ${m.name}? Riwayat cek dan gangguannya ikut terhapus.`)) return
  busy.value = true
  try {
    await deleteMonitor(m.id)
    await router.replace('/')
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : String(e)
    busy.value = false
  }
}
</script>

<template>
  <main class="page">
    <p v-if="missing" class="muted">
      Layanan ini tidak ditemukan. <RouterLink to="/">Kembali ke daftar</RouterLink>
    </p>
    <p v-else-if="id && !editing" class="muted">Memuat…</p>

    <form v-else class="form" @submit.prevent="save">
      <h1>{{ editing ? `Ubah ${editing.name}` : 'Tambah layanan' }}</h1>

      <fieldset class="kinds">
        <legend>Jenis</legend>
        <label v-for="k in kinds" :key="k.value" class="kind" :class="{ on: form.kind === k.value }">
          <input type="radio" name="kind" :value="k.value" :checked="form.kind === k.value" @change="pickKind(k.value)" />
          <span class="kind-name">{{ k.label }}</span>
          <span class="muted small">{{ k.note }}</span>
        </label>
      </fieldset>

      <label class="field">
        <span>Nama</span>
        <input v-model="form.name" class="input" maxlength="60" required placeholder="Situs utama" />
      </label>

      <label v-if="form.kind === 'http'" class="field">
        <span>URL</span>
        <input
          v-model="form.target"
          class="input num"
          type="url"
          inputmode="url"
          required
          placeholder="https://example.com/health"
        />
        <span class="muted small">
          Untuk layanan di komputer yang sama dengan server ini, pakai <code>host.docker.internal</code> sebagai
          nama host.
        </span>
      </label>
      <label v-else-if="form.kind === 'tcp'" class="field">
        <span>Host dan port</span>
        <input v-model="form.target" class="input num" required placeholder="db.example.com:5432" />
        <span class="muted small">
          Yang dicek hanya apakah port bisa dibuka. Untuk layanan di komputer yang sama, pakai
          <code>host.docker.internal</code>.
        </span>
      </label>
      <p v-else class="muted note">
        Setelah disimpan, layanan ini mendapat URL sendiri. Panggil URL itu di akhir job. Kalau tidak ada panggilan
        dalam batas tunggu, layanan dianggap mati.
      </p>

      <label class="field short">
        <span>{{ form.kind === 'heartbeat' ? 'Batas tunggu' : 'Cek setiap' }}</span>
        <select v-model.number="form.interval" class="input">
          <option v-for="s in choices" :key="s" :value="s">{{ every(s) }}</option>
        </select>
        <span v-if="form.kind === 'heartbeat'" class="muted small">Beri sedikit kelonggaran dari jadwal job-nya.</span>
      </label>

      <details :open="advanced" @toggle="advanced = ($event.target as HTMLDetailsElement).open">
        <summary>Pengaturan lanjutan</summary>
        <div class="advanced">
          <label v-if="form.kind !== 'heartbeat'" class="field">
            <span>Mati setelah gagal berturut-turut</span>
            <input v-model.number="form.failures" class="input num" type="number" min="1" max="10" required />
            <span class="muted small">Supaya satu jawaban yang lambat tidak langsung dianggap mati.</span>
          </label>
          <label v-if="form.kind !== 'heartbeat'" class="field">
            <span>Batas waktu jawaban (detik)</span>
            <input v-model.number="form.timeout" class="input num" type="number" min="1" max="30" required />
          </label>
          <label v-if="form.kind === 'http'" class="field">
            <span>Kode status yang diharapkan</span>
            <input v-model="expect" class="input num" inputmode="numeric" placeholder="200–399" />
            <span class="muted small">Kosongkan supaya kode 200 sampai 399 dianggap berhasil.</span>
          </label>
          <label v-if="form.kind === 'http'" class="field">
            <span>Kata yang harus ada di halaman</span>
            <input v-model="form.keyword" class="input" maxlength="200" placeholder="Tidak wajib" />
          </label>
          <p v-if="form.kind === 'heartbeat'" class="muted small">
            Heartbeat dianggap mati begitu batas tunggunya lewat, tanpa menunggu kegagalan berikutnya.
          </p>
        </div>
      </details>

      <label class="check">
        <input v-model="form.public" type="checkbox" />
        <span>
          Tampilkan di halaman status publik
          <span class="muted small">Hanya nama dan statusnya. Alamatnya tidak ikut ditampilkan.</span>
        </span>
      </label>

      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="actions">
        <button class="button primary" :disabled="busy">{{ editing ? 'Simpan' : 'Mulai pantau' }}</button>
        <RouterLink :to="editing ? `/layanan/${editing.id}` : '/'" class="button quiet">Batal</RouterLink>
        <button v-if="editing" type="button" class="button danger end" :disabled="busy" @click="remove">Hapus</button>
      </div>
    </form>
  </main>
</template>

<style scoped>
.form {
  display: grid;
  gap: 20px;
  max-width: 600px;
}

fieldset {
  margin: 0;
  padding: 0;
  border: 0;
}

.kinds {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}

.kinds legend {
  margin-bottom: 6px;
}

.kind {
  position: relative;
  display: grid;
  align-content: start;
  gap: 4px;
  padding: 12px;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius);
  background: var(--surface);
  cursor: pointer;
}

.kind:hover {
  border-color: #a9a69b;
}

.kind.on {
  border-color: var(--text);
  box-shadow: 0 0 0 1px var(--text);
}

.kind input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}

.kind:has(input:focus-visible) {
  outline: 2px solid var(--text);
  outline-offset: 2px;
}

.kind-name {
  font-weight: 600;
}

.short {
  max-width: 240px;
}

.note {
  padding: 12px 14px;
  border-left: 3px solid var(--line-strong);
  background: var(--raised);
  border-radius: 0 var(--radius) var(--radius) 0;
}

code {
  font-family: var(--mono);
  font-size: 0.9em;
}

summary {
  width: fit-content;
  font-weight: 500;
  cursor: pointer;
}

.advanced {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
  margin-top: 14px;
}

.check {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  cursor: pointer;
}

.check input {
  width: 17px;
  height: 17px;
  margin: 2px 0 0;
  accent-color: var(--text);
}

.check > span {
  display: grid;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.end {
  margin-left: auto;
}

@media (max-width: 600px) {
  .kinds,
  .advanced {
    grid-template-columns: 1fr;
  }
}
</style>
