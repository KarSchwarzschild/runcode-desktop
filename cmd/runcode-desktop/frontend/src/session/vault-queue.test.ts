import { describe, expect, it } from 'vitest'
import { enqueueVaultRequest, removeVaultRequest } from './vault-queue'

describe('vault queue', () => {
  it('deduplicates by id and keeps the newest payload', () => {
    const first = { id: 'r1', value: 'old' }
    const next = { id: 'r1', value: 'new' }
    let queue = enqueueVaultRequest([], first)
    queue = enqueueVaultRequest(queue, next)
    expect(queue).toEqual([next])
  })

  it('removes a completed request and supports restoring after a bridge failure', () => {
    const req = { id: 'r1' }
    let queue = enqueueVaultRequest([], req)
    queue = removeVaultRequest(queue, 'r1')
    expect(queue).toEqual([])
    queue = enqueueVaultRequest(queue, req)
    expect(queue).toEqual([req])
  })
})
