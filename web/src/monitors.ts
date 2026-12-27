export type Kind = 'http' | 'tcp' | 'heartbeat'
export type State = 'pending' | 'up' | 'down'
/** What a monitor shows: being paused counts over its last state. */
export type Shown = State | 'paused'
export type Range = '24h' | '7d' | '30d'

export interface Tick {
  ok: boolean
  ms: number | null
  at: string
}

export interface Monitor {
  id: number
  name: string
  kind: Kind
  /** A URL for http, host:port for tcp, empty for a heartbeat. */
  target: string
  /** Seconds between checks; for a heartbeat, the longest wait for a signal. */
  interval: number
  timeout: number
  expect: number | null
  keyword: string
  failures: number
  paused: boolean
  public: boolean
  token: string | null
  state: State
  since: string
  checked: string | null
  ms: number | null
  message: string
  beat: string | null
  created: string
  uptime: Partial<Record<Range, number | null>>
  avg: number | null
  /** The last checks, oldest first. */
  recent: Tick[]
}

export type MonitorInput = Pick<
  Monitor,
  'name' | 'kind' | 'target' | 'interval' | 'timeout' | 'expect' | 'keyword' | 'failures' | 'paused' | 'public'
>

export interface Incident {
  id: number
  started: string
  ended: string | null
  reason: string
}

export interface Point {
  at: string
  ms: number | null
  checks: number
  failed: number
}

export const shown = (m: Pick<Monitor, 'paused' | 'state'>): Shown => (m.paused ? 'paused' : m.state)

export const stateLabels: Record<Shown, string> = {
  up: 'Hidup',
  down: 'Mati',
  pending: 'Menunggu',
  paused: 'Dijeda',
}

export const kinds: { value: Kind; label: string; note: string }[] = [
  { value: 'http', label: 'HTTP', note: 'Membuka sebuah URL dan memeriksa jawabannya.' },
  { value: 'tcp', label: 'TCP', note: 'Mencoba membuka port, misalnya database atau SSH.' },
  { value: 'heartbeat', label: 'Heartbeat', note: 'Menunggu sinyal dari job yang berjalan sendiri, misalnya cron.' },
]

/** Choices for how often a URL or port is checked. */
export const intervals = [20, 30, 60, 120, 300, 600, 900, 1800, 3600, 21600, 43200, 86400]
/** Choices for how long a heartbeat may stay quiet. */
export const waits = [300, 900, 1800, 3600, 7200, 21600, 43200, 86400, 172800, 604800]

const order: Record<Shown, number> = { down: 0, pending: 1, up: 2, paused: 3 }

/** Down first, then waiting, up and paused; by name within each. */
export function ordered(list: Monitor[]): Monitor[] {
  return [...list].sort(
    (a, b) => order[shown(a)] - order[shown(b)] || a.name.localeCompare(b.name, 'id'),
  )
}

function names(list: string[]): string {
  return list.length < 2 ? (list[0] ?? '') : `${list.slice(0, -1).join(', ')} dan ${list.at(-1)}`
}

/** One sentence on how everything is: what is down comes first. */
export function overview(list: Monitor[]): string {
  const active = list.filter((m) => !m.paused)
  const paused = list.length - active.length
  const down = active.filter((m) => m.state === 'down')
  const pending = active.filter((m) => m.state === 'pending').length
  const up = active.length - down.length - pending
  let line: string
  if (!active.length) line = 'Semua layanan sedang dijeda.'
  else if (down.length) line = `${down.length} dari ${active.length} layanan mati: ${names(down.map((m) => m.name))}.`
  else if (pending) line = up ? `${up} layanan hidup, ${pending} menunggu cek pertama.` : 'Menunggu cek pertama.'
  else line = `Semua hidup (${active.length} layanan).`
  return active.length && paused ? `${line} ${paused} dijeda.` : line
}
