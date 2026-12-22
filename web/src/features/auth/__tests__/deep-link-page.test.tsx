/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { DeepLinkAuthorizePage } from '../deep-link-page'

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children: ReactNode }) => <div>{props.children}</div>,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { to: string; children: ReactNode }) => (
    <a href={props.to}>{props.children}</a>
  ),
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (k: string) => k }),
}))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

describe('DeepLinkAuthorizePage', () => {
  it('shows device info and calls authorize endpoint to reveal fallback deep link', async () => {
    useAuthStore.getState().auth.setBundle({
      access_token: 'web-jwt',
      token_type: 'Bearer',
      access_expires_at: Math.floor(Date.now() / 1000) + 3600,
      user: { id: 1, username: 'alice', display_name: 'Alice', role: 1 },
      session: {
        sid: 's1',
        current: true,
        login_method: 'password',
        ip: '127.0.0.1',
        user_agent: 'vitest',
        created_at: 0,
        last_active_at: 0,
        expires_at: 0,
      },
    })

    const postSpy = vi.spyOn(api, 'post').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          redirect_url: 'astravia://oauth/callback?code=one-time&state=abc',
          expires_in: 60,
        },
      },
    })

    const user = userEvent.setup()
    const qc = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    })
    render(
      <QueryClientProvider client={qc}>
        <DeepLinkAuthorizePage
          search={{
            client_redirect: 'astravia://oauth/callback?state=abc',
            code_challenge: 'a'.repeat(43),
            code_challenge_method: 'S256',
            device_name: 'MacBook Air',
            client_version: '0.6.53',
          }}
        />
      </QueryClientProvider>
    )

    expect(screen.getByText('Alice')).toBeInTheDocument()
    expect(screen.getByText('MacBook Air')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /Confirm & Authorize/i }))

    expect(postSpy).toHaveBeenCalledWith(
      '/api/v1/auth/deep-link/authorize',
      expect.objectContaining({
        client_redirect: 'astravia://oauth/callback?state=abc',
        code_challenge_method: 'S256',
        device_name: 'MacBook Air',
      }),
      expect.anything()
    )
    const fallbackLink = await screen.findByRole('button', {
      name: /Open MouliMouli Desktop/i,
    })
    expect(fallbackLink).toHaveAttribute(
      'href',
      'astravia://oauth/callback?code=one-time&state=abc'
    )
  })
})
