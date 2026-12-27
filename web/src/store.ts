import { reactive } from 'vue'
import { api, ApiError, listen, token } from './api'
import type { Monitor } from './monitors'

/** The signed-in account and its monitors, shared by every page. */
export const store = reactive({
  email: '',
  /** Whether the server can send Telegram messages. */
  telegram: false,
  monitors: [] as Monitor[],
  loaded: false,
  error: '',
})

export async function load() {
  store.error = ''
  try {
    const [me, monitors] = await Promise.all([api.me(), api.monitors()])
    store.email = me.email
    store.telegram = me.telegram
    store.monitors = monitors
    store.loaded = true
  } catch (e) {
    store.error = e instanceof ApiError ? e.message : String(e)
  }
}

let refreshing: ReturnType<typeof setTimeout> | undefined
/** Reads the monitors again; changes close together are read once. */
function refresh() {
  clearTimeout(refreshing)
  refreshing = setTimeout(async () => {
    try {
      store.monitors = await api.monitors()
    } catch {
      // The next change, or the stream opening again, tries once more.
    }
  }, 300)
}

let stream: AbortController | null = null

/** Keeps the monitors up to date while signed in. */
export function follow() {
  if (stream) return
  stream = new AbortController()
  void listen(refresh, stream.signal)
}

export function signedIn(email: string, newToken: string) {
  token.set(newToken)
  store.email = email
  store.loaded = false
}

export function signOut() {
  stream?.abort()
  stream = null
  token.clear()
  Object.assign(store, { email: '', telegram: false, monitors: [], loaded: false })
}

function put(m: Monitor) {
  const i = store.monitors.findIndex((x) => x.id === m.id)
  if (i < 0) store.monitors.push(m)
  else store.monitors.splice(i, 1, m)
  return m
}

export const addMonitor = async (...args: Parameters<typeof api.addMonitor>) => put(await api.addMonitor(...args))
export const saveMonitor = async (...args: Parameters<typeof api.saveMonitor>) => put(await api.saveMonitor(...args))
export const checkNow = async (id: number) => put(await api.checkNow(id))

export async function deleteMonitor(id: number) {
  await api.deleteMonitor(id)
  store.monitors = store.monitors.filter((m) => m.id !== id)
}
