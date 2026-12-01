export interface HoldRevealController {
  begin(): number
  end(): void
  canApply(token: number): boolean
}

export function createHoldRevealController(): HoldRevealController {
  let generation = 0
  let held = false
  return {
    begin() {
      held = true
      generation += 1
      return generation
    },
    end() {
      held = false
      generation += 1
    },
    canApply(token) {
      return held && token === generation
    },
  }
}
