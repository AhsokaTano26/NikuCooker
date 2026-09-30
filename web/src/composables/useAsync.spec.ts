import { describe, expect, it, vi } from 'vitest'
import { useAsync } from './useAsync'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

describe('useAsync request ordering', () => {
  it('keeps the newest response when an older request finishes last', async () => {
    const older = deferred<string>()
    const newer = deferred<string>()
    const state = useAsync(vi.fn().mockReturnValueOnce(older.promise).mockReturnValueOnce(newer.promise))
    const oldRun = state.run()
    const newRun = state.run()
    newer.resolve('new')
    await newRun
    older.resolve('old')
    await oldRun
    expect(state.data.value).toBe('new')
    expect(state.loading.value).toBe(false)
  })

  it('ignores an obsolete failure while the newest request is loading', async () => {
    const older = deferred<string>()
    const newer = deferred<string>()
    const state = useAsync(vi.fn().mockReturnValueOnce(older.promise).mockReturnValueOnce(newer.promise))
    const oldRun = state.run()
    const newRun = state.run()
    older.reject(new Error('obsolete failure'))
    await oldRun
    expect(state.error.value).toBeNull()
    expect(state.errorCode.value).toBeNull()
    expect(state.loading.value).toBe(true)
    newer.resolve('new')
    await newRun
    expect(state.data.value).toBe('new')
    expect(state.loading.value).toBe(false)
  })

  it('keeps the newest error when an older request later succeeds', async () => {
    const older = deferred<string>()
    const newer = deferred<string>()
    const state = useAsync(vi.fn().mockReturnValueOnce(older.promise).mockReturnValueOnce(newer.promise))
    const oldRun = state.run()
    const newRun = state.run()
    newer.reject(new Error('current failure'))
    await newRun
    older.resolve('old')
    await oldRun
    expect(state.data.value).toBeNull()
    expect(state.error.value).toBe('current failure')
    expect(state.errorCode.value).toBe('UNEXPECTED')
    expect(state.loading.value).toBe(false)
  })
})
