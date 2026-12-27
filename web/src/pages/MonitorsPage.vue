<script setup lang="ts">
import { computed } from 'vue'
import CheckTicks from '../components/CheckTicks.vue'
import { ago, moment, ms, percent } from '../format'
import { kinds, ordered, overview, shown, stateLabels, type Monitor } from '../monitors'
import { now } from '../now'
import { store } from '../store'

const list = computed(() => ordered(store.monitors))

const latest = computed(() => {
  const times = store.monitors.flatMap((m) => (m.checked ? [m.checked] : []))
  return times.sort().at(-1) ?? null
})

function where(m: Monitor) {
  if (m.kind !== 'heartbeat') return m.target.replace(/^https?:\/\//, '')
  return m.beat ? `Heartbeat, sinyal terakhir ${ago(m.beat, now.value)}` : 'Heartbeat, belum ada sinyal'
}
</script>

<template>
  <main class="page">
    <p v-if="!store.loaded" class="muted">Memuat…</p>

    <section v-else-if="!list.length" class="empty">
      <h1>Belum ada yang dipantau</h1>
      <p class="muted">
        Cek berjalan dari server tempat aplikasi ini dipasang, jadi yang dipantau harus bisa dijangkau dari
        sana.
      </p>
      <dl>
        <template v-for="k in kinds" :key="k.value">
          <dt>{{ k.label }}</dt>
          <dd class="muted">{{ k.note }}</dd>
        </template>
      </dl>
      <div>
        <RouterLink to="/baru" class="button primary">Tambah layanan</RouterLink>
      </div>
    </section>

    <template v-else>
      <h1>{{ overview(list) }}</h1>
      <p class="muted small sub">
        <template v-if="latest">Cek terakhir {{ ago(latest, now) }}.</template>
        <template v-else>Belum ada cek.</template>
        Halaman ini ikut berubah tanpa dimuat ulang.
      </p>

      <div class="head muted small" aria-hidden="true">
        <span>Status</span>
        <span>Layanan</span>
        <span>40 cek terakhir</span>
        <span class="right">24 jam</span>
        <span class="right">Rata-rata</span>
      </div>
      <ol class="rows">
        <li v-for="m in list" :key="m.id" :class="shown(m)">
          <RouterLink :to="`/layanan/${m.id}`" class="row">
            <span class="state" :class="shown(m)">{{ stateLabels[shown(m)] }}</span>
            <span class="who">
              <span class="name">{{ m.name }}</span>
              <span class="where muted num">{{ where(m) }}</span>
              <span v-if="m.state === 'down' && !m.paused" class="why error small">
                {{ m.message }}, sejak {{ moment(m.since, now) }}
              </span>
            </span>
            <CheckTicks class="ticks" :recent="m.recent" />
            <span class="nums">
              <span class="num right" :title="'Uptime 24 jam'">{{ percent(m.uptime['24h']) }}</span>
              <span class="num right muted" :title="'Rata-rata waktu respons 24 jam'">
                {{ m.kind === 'heartbeat' ? '–' : ms(m.avg) }}
              </span>
            </span>
          </RouterLink>
        </li>
      </ol>
    </template>
  </main>
</template>

<style scoped>
h1 {
  max-width: 34ch;
}

.sub {
  margin-top: 6px;
}

.empty {
  display: grid;
  gap: 14px;
  max-width: 560px;
}

dl {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 18px;
  margin: 6px 0;
}

dt {
  font-weight: 600;
}

dd {
  margin: 0;
}

.head,
.row {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr) minmax(120px, 210px) 72px 80px;
  align-items: center;
  gap: 16px;
}

.head {
  margin-top: 32px;
  padding: 0 14px 8px;
}

.right {
  text-align: right;
}

.rows {
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  background: var(--surface);
}

.rows li + li {
  border-top: 1px solid var(--line);
}

.row {
  padding: 14px;
  text-decoration: none;
}

.row:hover {
  background: #fbfaf7;
}

.rows li:first-child .row {
  border-radius: var(--radius) var(--radius) 0 0;
}

.rows li:last-child .row {
  border-radius: 0 0 var(--radius) var(--radius);
}

.down .row {
  background: #fdf6f4;
}

.paused .name,
.paused .ticks,
.paused .nums {
  opacity: 0.55;
}

.who {
  display: grid;
  min-width: 0;
}

.name {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.where {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8rem;
}

.why {
  margin-top: 2px;
}

.nums {
  display: contents;
}

@media (max-width: 700px) {
  .head {
    display: none;
  }

  .rows {
    margin-top: 24px;
  }

  .row {
    grid-template-columns: minmax(0, 1fr) 128px;
    grid-template-areas:
      'who state'
      'ticks nums';
    gap: 10px 14px;
  }

  .who {
    grid-area: who;
  }

  .where {
    white-space: normal;
  }

  .state {
    grid-area: state;
    align-self: start;
    justify-self: end;
  }

  .ticks {
    grid-area: ticks;
  }

  .nums {
    grid-area: nums;
    display: flex;
    justify-content: flex-end;
    gap: 12px;
  }
}
</style>
