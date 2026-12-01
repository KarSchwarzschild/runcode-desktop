import { describe, expect, it } from 'vitest'
import { createHoldRevealController } from './vault-peek'

describe('createHoldRevealController', () => {
  it('does not reveal after release beats the async peek', async () => {
    const hold = createHoldRevealController()
    const token = hold.begin()
    hold.end()
    await Promise.resolve()
    expect(hold.canApply(token)).toBe(false)
  })

  it('only applies the latest press while the pointer is still held', () => {
    const hold = createHoldRevealController()
    const first = hold.begin()
    const second = hold.begin()
    expect(hold.canApply(first)).toBe(false)
    expect(hold.canApply(second)).toBe(true)
    hold.end()
    expect(hold.canApply(second)).toBe(false)
  })
})
