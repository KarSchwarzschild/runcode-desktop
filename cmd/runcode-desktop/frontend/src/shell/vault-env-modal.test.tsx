import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { VaultEnvModal } from './vault-env-modal'

describe('VaultEnvModal', () => {
  it('shows both the secret and username environment variables', () => {
    const html = renderToStaticMarkup(
      <VaultEnvModal
        req={{
          id: 'req-1',
          sessionId: 's-1',
          name: 'DB_LOGIN',
          envKey: 'DB_PASS',
          usernameEnvKey: 'DB_PASS_USER',
          username: 'alice',
        }}
        onAccept={() => {}}
        onReject={() => {}}
      />,
    )
    const visible = html.replace(/<[^>]+>/g, '')
    expect(visible).toContain('$DB_PASS')
    expect(visible).toContain('$DB_PASS_USER')
    expect(visible).toContain('同时注入用户名变量')
  })
})
