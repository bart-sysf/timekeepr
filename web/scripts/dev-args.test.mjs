import { describe, expect, it } from 'vitest'
import { exitCode, parseArgs } from './dev-args.mjs'

describe('parseArgs', () => {
  it('reads host and port and derives the API port', () => {
    expect(parseArgs(['--host', '127.0.0.1', '--port', '5175'])).toEqual({ host: '127.0.0.1', port: 5175, apiPort: 6175 })
  })
  it('has defaults', () => {
    expect(parseArgs([])).toEqual({ host: '127.0.0.1', port: 5175, apiPort: 6175 })
  })
  it('rejects a non-numeric port', () => {
    expect(() => parseArgs(['--port', 'abc'])).toThrow()
  })
})

describe('exitCode', () => {
  it('returns the first non-zero code', () => {
    expect(exitCode([0, 143])).toBe(143)
    expect(exitCode([2, 1])).toBe(2)
  })
  it('treats null as a signal we sent ourselves', () => {
    expect(exitCode([null, 0])).toBe(0)
  })
})
