const monthNames = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

/** "99,95%", never rounded up to 100% while there was any downtime. */
export function percent(u: number | null | undefined): string {
  if (u === null || u === undefined) return '–'
  const floored = Math.floor(u * 10000) / 100
  return `${floored.toLocaleString('id-ID', { maximumFractionDigits: 2 })}%`
}

/** "143 ms", or "1,2 dtk" from a second up. */
export function ms(n: number | null | undefined): string {
  if (n === null || n === undefined) return '–'
  if (n < 1000) return `${n} ms`
  return `${(n / 1000).toLocaleString('id-ID', { maximumFractionDigits: 1 })} dtk`
}

/** A period in seconds as said: "20 detik", "5 menit", "1 jam", "7 hari". */
export function every(seconds: number): string {
  if (seconds < 60) return `${seconds} detik`
  if (seconds < 3600) return `${Math.round(seconds / 60)} menit`
  if (seconds < 86400) return `${Math.round(seconds / 3600)} jam`
  return `${Math.round(seconds / 86400)} hari`
}

/** How long something lasted, to the minute: "4 menit", "1 jam 12 menit". */
export function lasted(millis: number): string {
  const m = Math.floor(millis / 60000)
  if (m < 1) return 'kurang dari 1 menit'
  if (m < 60) return `${m} menit`
  const h = Math.floor(m / 60)
  if (h < 24) return m % 60 ? `${h} jam ${m % 60} menit` : `${h} jam`
  return h % 24 ? `${Math.floor(h / 24)} hari ${h % 24} jam` : `${h / 24} hari`
}

const two = (n: number) => String(n).padStart(2, '0')

export function clock(iso: string): string {
  const d = new Date(iso)
  return `${two(d.getHours())}:${two(d.getMinutes())}`
}

/** "27 Des 14:03", with the year when it is not this one. */
export function when(iso: string, now = new Date()): string {
  const d = new Date(iso)
  const year = d.getFullYear() === now.getFullYear() ? '' : ` ${d.getFullYear()}`
  return `${d.getDate()} ${monthNames[d.getMonth()]}${year} ${clock(iso)}`
}

/** "14:03" today, with the date on any other day. */
export function moment(iso: string, now = new Date()): string {
  return new Date(iso).toDateString() === now.toDateString() ? clock(iso) : when(iso, now)
}

/** "27 Des 2026" for "2026-12-27". */
export function day(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  return `${d} ${monthNames[(m ?? 1) - 1]} ${y}`
}

/** "baru saja", "20 detik lalu", "5 menit lalu", "2 jam lalu", or the time. */
export function ago(iso: string, now = new Date()): string {
  const s = Math.max(0, Math.round((now.getTime() - new Date(iso).getTime()) / 1000))
  if (s < 10) return 'baru saja'
  if (s < 60) return `${s} detik lalu`
  if (s < 3600) return `${Math.floor(s / 60)} menit lalu`
  if (s < 86400) return `${Math.floor(s / 3600)} jam lalu`
  return when(iso, now)
}
