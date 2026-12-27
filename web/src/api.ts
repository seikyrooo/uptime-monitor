import type { Incident, Monitor, MonitorInput, Point, Range, Shown } from './monitors'

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message)
  }
}

const tokenKey = 'uptime.token'

export const token = {
  get: () => localStorage.getItem(tokenKey),
  set: (value: string) => localStorage.setItem(tokenKey, value),
  clear: () => localStorage.removeItem(tokenKey),
}

/** Called when the server no longer accepts the token. */
let onSignedOut = () => {}
export const whenSignedOut = (f: () => void) => {
  onSignedOut = f
}

async function send<T>(
  method: string,
  path: string,
  body?: unknown,
): Promise<T> {
  const headers: Record<string, string> = {}
  const saved = token.get()
  if (saved) headers.Authorization = `Bearer ${saved}`
  let payload: string | undefined
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  let res: Response
  try {
    res = await fetch(`/api${path}`, { method, headers, body: payload })
  } catch {
    throw new ApiError(0, 'Server tidak bisa dihubungi. Coba lagi sebentar.')
  }
  if (res.status === 401 && saved && !path.startsWith('/auth/')) {
    token.clear()
    onSignedOut()
  }
  if (!res.ok) {
    const data = (await res.json().catch(() => null)) as { error?: string } | null
    throw new ApiError(
      res.status,
      data?.error ?? `Gagal (${res.status})`,
    )
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T)
}

type Signed = { token: string; email: string }

export interface PublicMonitor {
  name: string
  state: Shown
  uptime: number | null
  days: { day: string; uptime: number | null }[]
}

export const api = {
  register: (email: string, password: string) =>
    send<Signed>('POST', '/auth/register', { email, password }),
  login: (email: string, password: string) =>
    send<Signed>('POST', '/auth/login', { email, password }),
  me: () => send<{ email: string; telegram: boolean }>('GET', '/me'),
  changePassword: (current: string, password: string) =>
    send<Signed>('PUT', '/me/password', { current, password }),
  testTelegram: () => send<void>('POST', '/me/telegram'),

  monitors: () => send<Monitor[]>('GET', '/monitors'),
  monitor: (id: number) => send<Monitor>('GET', `/monitors/${id}`),
  addMonitor: (m: MonitorInput) => send<Monitor>('POST', '/monitors', m),
  saveMonitor: (id: number, m: MonitorInput) => send<Monitor>('PUT', `/monitors/${id}`, m),
  deleteMonitor: (id: number) => send<void>('DELETE', `/monitors/${id}`),
  checkNow: (id: number) => send<Monitor>('POST', `/monitors/${id}/check`),
  chart: (id: number, range: Range) =>
    send<{ bucket: number; points: Point[] }>('GET', `/monitors/${id}/chart?range=${range}`),
  incidents: (id: number) => send<Incident[]>('GET', `/monitors/${id}/incidents`),

  status: () => send<{ monitors: PublicMonitor[]; at: string }>('GET', '/status'),
}

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))

/**
 * Calls onChange whenever the server says a monitor changed, until signal
 * aborts. The stream is read with fetch, since EventSource cannot send the
 * token; when it breaks it is opened again after a few seconds.
 */
export async function listen(onChange: () => void, signal: AbortSignal) {
  while (!signal.aborted) {
    try {
      const res = await fetch('/api/events', {
        headers: { Authorization: `Bearer ${token.get() ?? ''}` },
        signal,
      })
      if (res.status === 401) {
        token.clear()
        onSignedOut()
        return
      }
      if (res.ok && res.body) {
        // Changes missed while it was closed are caught up on.
        onChange()
        const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
        let buffer = ''
        for (;;) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += value
          let end: number
          while ((end = buffer.indexOf('\n\n')) >= 0) {
            const event = buffer.slice(0, end)
            buffer = buffer.slice(end + 2)
            if (event.split('\n').some((line) => line.startsWith('data:'))) onChange()
          }
        }
      }
    } catch {
      if (signal.aborted) return
    }
    await wait(5000)
  }
}
