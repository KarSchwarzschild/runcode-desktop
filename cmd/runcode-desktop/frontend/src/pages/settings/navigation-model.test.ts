import { describe, expect, it } from 'vitest'
import {
  buildSettingsNavigation,
  resolveVisibleSection,
  visibleSectionIds,
} from './navigation-model'

describe('buildSettingsNavigation', () => {
  it('hides recorder, audit, mail and image-generation until capabilities open them', () => {
    const ids = visibleSectionIds(buildSettingsNavigation({
      recorderEnabled: false,
      auditSupported: false,
    }))
    expect(ids).not.toContain('recorder')
    expect(ids).not.toContain('context-audit')
    expect(ids).not.toContain('mail')
    expect(ids).not.toContain('image-generation')
    expect(ids).toContain('passport')
    expect(ids).toContain('vision')
  })

  it('shows mail and image-generation only when later PRs enable them', () => {
    const ids = visibleSectionIds(buildSettingsNavigation({
      recorderEnabled: true,
      auditSupported: true,
      mailEnabled: true,
      imageGenerationEnabled: true,
    }))
    expect(ids).toContain('recorder')
    expect(ids).toContain('context-audit')
    expect(ids).toContain('mail')
    expect(ids).toContain('image-generation')
  })
})

describe('resolveVisibleSection', () => {
  it('falls forward then backward when the current section is hidden', () => {
    expect(resolveVisibleSection('context-audit', ['updates', 'workspace'])).toBe('updates')
    expect(resolveVisibleSection('recorder', ['vision', 'proxy'])).toBe('proxy')
    expect(resolveVisibleSection('updates', ['passport', 'session'])).toBe('session')
  })
})
