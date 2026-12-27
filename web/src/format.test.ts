import { describe, expect, it } from 'vitest'
import { ago, every, lasted, moment, ms, percent, when } from './format'

describe('percent', () => {
  it('never rounds downtime up to 100%', () => {
    expect(percent(0.99999)).toBe('99,99%')
    expect(percent(1)).toBe('100%')
    expect(percent(0.5)).toBe('50%')
    expect(percent(null)).toBe('–')
  })
})

describe('ms', () => {
  it('switches to seconds from a second up', () => {
    expect(ms(143)).toBe('143 ms')
    expect(ms(1250)).toBe('1,3 dtk')
    expect(ms(null)).toBe('–')
  })
})

describe('every', () => {
  it('says a period in the largest unit', () => {
    expect(every(20)).toBe('20 detik')
    expect(every(300)).toBe('5 menit')
    expect(every(3600)).toBe('1 jam')
    expect(every(604800)).toBe('7 hari')
  })
})

describe('lasted', () => {
  it('counts to the minute', () => {
    expect(lasted(30_000)).toBe('kurang dari 1 menit')
    expect(lasted(72 * 60_000)).toBe('1 jam 12 menit')
    expect(lasted(2 * 3600_000)).toBe('2 jam')
    expect(lasted(51 * 3600_000)).toBe('2 hari 3 jam')
  })
})

describe('ago and when', () => {
  const now = new Date(2026, 11, 27, 14, 30)
  it('says how long ago, then the time', () => {
    expect(ago(new Date(2026, 11, 27, 14, 29, 55).toISOString(), now)).toBe('baru saja')
    expect(ago(new Date(2026, 11, 27, 14, 25).toISOString(), now)).toBe('5 menit lalu')
    expect(ago(new Date(2026, 11, 25, 9, 5).toISOString(), now)).toBe('25 Des 09:05')
  })
  it('leaves the date out today', () => {
    expect(moment(new Date(2026, 11, 27, 9, 5).toISOString(), now)).toBe('09:05')
    expect(moment(new Date(2026, 11, 26, 9, 5).toISOString(), now)).toBe('26 Des 09:05')
  })
  it('adds the year when it is not this one', () => {
    expect(when(new Date(2025, 0, 3, 8, 0).toISOString(), now)).toBe('3 Jan 2025 08:00')
  })
})
