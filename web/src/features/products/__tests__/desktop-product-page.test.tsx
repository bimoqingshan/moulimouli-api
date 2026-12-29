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
import { cleanup, render, screen, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { DesktopProductPage } from '../desktop-product-page'

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children: ReactNode }) => <div>{props.children}</div>,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { to: string; children: ReactNode }) => (
    <a href={props.to}>{props.children}</a>
  ),
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (k: string, opts?: Record<string, unknown>) =>
      opts?.count !== undefined ? `${opts.count} models` : k,
    i18n: { language: 'en', resolvedLanguage: 'en' },
  }),
}))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset()
})

function renderPage() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={qc}>
      <DesktopProductPage />
    </QueryClientProvider>
  )
}

describe('DesktopProductPage', () => {
  it('renders live version, download link, and signed-out sign-in CTA', async () => {
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [],
          desktop: {
            latestVersion: '0.9.0',
            releaseNotesUrl: 'https://example.com/notes',
            tagline: 'Unified desktop workspace',
            taglineZh: '统一桌面工作台',
            downloads: {
              macArm64: 'https://example.com/mouli-arm64.dmg',
              macX64: '',
              winX64: '',
              linuxAppImage: '',
              androidApk: 'https://example.com/mouli-android-arm64.apk',
              iosIpa: 'https://example.com/mouli-ios.ipa',
            },
            highlights: ['Zero plaintext tokens'],
            highlightsZh: [],
          },
        },
      },
    })

    renderPage()

    expect(await screen.findByText('v0.9.0')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'MouliMouli Agent' })
    ).toBeInTheDocument()
    expect(screen.getByText('OpenAI')).toBeInTheDocument()
    expect(screen.getByText('Claude')).toBeInTheDocument()
    expect(screen.getByText('Gemini')).toBeInTheDocument()
    const downloads = within(screen.getByRole('region', { name: 'Downloads' }))
    const downloadLinks = downloads.getAllByRole('button', {
      name: /Download/i,
    })
    expect(downloadLinks[0]).toHaveAccessibleName(
      'Download macOS (Apple Silicon)'
    )
    expect(downloadLinks[1]).toHaveAccessibleName('Download Android')
    expect(downloadLinks[2]).toHaveAccessibleName('Download iOS')
    expect(downloads.getAllByText('Coming Soon')).toHaveLength(3)
    expect(downloadLinks).toHaveLength(3)
    expect(downloadLinks[0]).toHaveAttribute(
      'href',
      'https://example.com/mouli-arm64.dmg'
    )
    expect(downloadLinks[1]).toHaveAttribute(
      'href',
      'https://example.com/mouli-android-arm64.apk'
    )
    expect(downloadLinks[2]).toHaveAttribute(
      'href',
      'https://example.com/mouli-ios.ipa'
    )
    expect(screen.getByText('Mobile Apps')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: /Sign In to Connect MouliMouli Agent/i })
    ).toHaveAttribute('href', '/sign-in')
  })

  it('keeps desktop and mobile platforms visible without download buttons when no URLs are configured', async () => {
    vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('offline'))

    renderPage()

    const downloads = within(
      await screen.findByRole('region', { name: 'Downloads' })
    )
    expect(downloads.getByRole('heading', { name: 'Desktop' })).toBeVisible()
    expect(
      downloads.getByRole('heading', { name: 'Mobile Apps' })
    ).toBeVisible()
    expect(downloads.getAllByText('Coming Soon')).toHaveLength(6)
    expect(downloads.queryByRole('button')).not.toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'View all products' })
    ).toHaveAttribute('href', '/products')
    expect(screen.getByRole('button', { name: 'Copy env line' })).toBeEnabled()
    expect(screen.getByText(/^ASTRAVIA_SERVER_URL=/)).toHaveClass(
      'wrap-anywhere'
    )
  })

  it('shows wallet CTA and synced models preview for signed-in users', async () => {
    useAuthStore.getState().auth.setBundle({
      access_token: 'jwt-token',
      token_type: 'Bearer',
      access_expires_at: Math.floor(Date.now() / 1000) + 3600,
      user: { id: 1, username: 'alice', role: 1 },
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

    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/v1/providers/models.json') {
        return {
          data: {
            code: 0,
            data: {
              providers: {
                'moulimouli-cloud': {
                  displayName: 'MouliMouli Cloud',
                  models: [{ id: 'gpt-4o-mini', name: 'GPT-4o Mini' }],
                },
              },
            },
          },
        }
      }
      return {
        data: {
          code: 0,
          data: {
            products: [],
            desktop: {
              latestVersion: '0.9.0',
              releaseNotesUrl: '',
              tagline: 'Unified desktop',
              taglineZh: '统一桌面',
              downloads: {
                macArm64: '',
                macX64: '',
                winX64: '',
                linuxAppImage: '',
              },
              highlights: [],
              highlightsZh: [],
            },
          },
        },
      }
    })

    renderPage()

    expect(
      screen.getByRole('link', { name: /Manage Subscription & Balance/i })
    ).toHaveAttribute('href', '/wallet')
    expect(await screen.findByText('GPT-4o Mini')).toBeInTheDocument()
  })
})
