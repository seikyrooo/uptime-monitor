import { describe, expect, it } from 'vitest'
import { ordered, overview, type Monitor } from './monitors'

const monitor = (name: string, state: Monitor['state'], paused = false) =>
  ({ id: name.length, name, state, paused }) as Monitor

describe('ordered', () => {
  it('puts what is down first and what is paused last', () => {
    const list = [monitor('b', 'up'), monitor('a', 'up', true), monitor('c', 'down'), monitor('d', 'pending')]
    expect(ordered(list).map((m) => m.name)).toEqual(['c', 'd', 'b', 'a'])
  })
})

describe('overview', () => {
  it('names what is down', () => {
    expect(overview([monitor('Web', 'down'), monitor('DB', 'down'), monitor('API', 'up')])).toBe(
      '2 dari 3 layanan mati: Web dan DB.',
    )
  })
  it('says when all is well, and what is paused', () => {
    expect(overview([monitor('Web', 'up'), monitor('DB', 'up', true)])).toBe('Semua hidup (1 layanan). 1 dijeda.')
  })
  it('waits for the first check', () => {
    expect(overview([monitor('Web', 'pending')])).toBe('Menunggu cek pertama.')
    expect(overview([monitor('Web', 'up'), monitor('DB', 'pending')])).toBe('1 layanan hidup, 1 menunggu cek pertama.')
  })
  it('notices when everything is paused', () => {
    expect(overview([monitor('Web', 'down', true)])).toBe('Semua layanan sedang dijeda.')
  })
})
