import { afterEach, describe, expect, it, vi } from 'vitest'
import { createAutoSaveChannel } from './autosave-channel'

afterEach(() => {
  vi.useRealTimers()
})

describe('createAutoSaveChannel', () => {
  it('coalesces rapid edits to the last value and flush settles to saved', async () => {
    vi.useFakeTimers()
    const writes: Array<{ permissionMode: string }> = []
    const channel = createAutoSaveChannel({
      initial: { permissionMode: 'interactive' },
      delayMs: 600,
      write: async (value) => {
        writes.push(value)
        return value
      },
    })

    channel.edit({ permissionMode: 'safe' }, 'debounced')
    channel.edit({ permissionMode: 'judge' }, 'debounced')
    await vi.advanceTimersByTimeAsync(600)
    await Promise.resolve()

    expect(writes).toEqual([{ permissionMode: 'judge' }])
    expect(channel.getSnapshot().phase).toBe('saved')

    channel.edit({ permissionMode: 'flight' }, 'debounced')
    const ok = channel.flush()
    await vi.runAllTimersAsync()
    await expect(ok).resolves.toBe(true)
    expect(writes[writes.length - 1]).toEqual({ permissionMode: 'flight' })
    expect(channel.getSnapshot().phase).toBe('saved')
  })
})
