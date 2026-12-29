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
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { AigcProductPage } from '../aigc-product-page'
import { buildProductSsoLaunchUrl } from '../api'

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children: ReactNode }) => <div>{props.children}</div>,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: {
    to: string
    search?: Record<string, string>
    children: ReactNode
  }) => {
    const query = props.search
      ? `?${new URLSearchParams(props.search).toString()}`
      : ''
    return <a href={`${props.to}${query}`}>{props.children}</a>
  },
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (k: string) => k,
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
      <AigcProductPage />
    </QueryClientProvider>
  )
}

function mockAigcConfig(
  externalUrl: string,
  status: 'available' | 'beta' | 'coming-soon'
) {
  vi.spyOn(api, 'get').mockResolvedValueOnce({
    data: {
      code: 0,
      data: {
        products: [
          {
            id: 'moulimouli-aigc',
            slug: 'aigc',
            name: 'MouliMouli AIGC',
            nameZh: 'MouliMouli AIGC',
            description: 'Live AIGC studio',
            descriptionZh: '在线 AIGC 工作台',
            route: '/products/aigc',
            externalUrl,
            icon: 'aigc',
            badge: 'AIGC',
            status,
            enabled: true,
            sortOrder: 20,
          },
        ],
        desktop: {
          latestVersion: '0.6.53',
          releaseNotesUrl: '',
          tagline: '',
          taglineZh: '',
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
  })
}

describe('buildProductSsoLaunchUrl', () => {
  it('rewrites root external URLs to /login?sso=oidc&next=%2F', () => {
    expect(buildProductSsoLaunchUrl('https://aigc.moulimouli.example')).toBe(
      'https://aigc.moulimouli.example/login?sso=oidc&next=%2F'
    )
    expect(buildProductSsoLaunchUrl('http://localhost:3001/')).toBe(
      'http://localhost:3001/login?sso=oidc&next=%2F'
    )
  })

  it('adds sso=oidc and default next to /login URLs without overwriting custom next', () => {
    expect(
      buildProductSsoLaunchUrl('https://aigc.moulimouli.example/login')
    ).toBe('https://aigc.moulimouli.example/login?sso=oidc&next=%2F')
    expect(
      buildProductSsoLaunchUrl(
        'https://aigc.moulimouli.example/login?next=%2Fcanvas'
      )
    ).toBe('https://aigc.moulimouli.example/login?next=%2Fcanvas&sso=oidc')
  })

  it('preserves custom non-root paths and rejects non-http schemes', () => {
    expect(
      buildProductSsoLaunchUrl('https://aigc.moulimouli.example/workspace')
    ).toBe('https://aigc.moulimouli.example/workspace')
    expect(buildProductSsoLaunchUrl('javascript:alert(1)')).toBe(
      'javascript:alert(1)'
    )
    expect(buildProductSsoLaunchUrl('   ')).toBe('')
  })
})

describe('AigcProductPage', () => {
  it('renders planned Coming Soon state and sign-in CTA by default', async () => {
    vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('offline'))

    const { container } = renderPage()

    expect(
      await screen.findByRole('heading', { name: 'MouliMouli AIGC' })
    ).toBeInTheDocument()
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByText('Storyboard')).toBeInTheDocument()
    expect(screen.getByText('Canvas')).toBeInTheDocument()
    expect(screen.getByText('Image')).toBeInTheDocument()
    expect(screen.getByText('Video')).toBeInTheDocument()
    expect(screen.getByText('Coming Soon')).toBeVisible()
    expect(screen.queryByText('Workspace Entry & SSO')).not.toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'View all products' })
    ).toHaveAttribute('href', '/products')
    expect(screen.getByRole('link', { name: 'Sign In' })).toHaveAttribute(
      'href',
      '/sign-in?redirect=%2Fproducts%2Faigc'
    )
  })

  it('renders OIDC SSO launch button and workspace box when admin configures externalUrl', async () => {
    mockAigcConfig('https://aigc.moulimouli.example', 'available')

    renderPage()

    expect(await screen.findByText('Available')).toBeVisible()
    const launchBtn = screen.getByRole('button', {
      name: /Launch MouliMouli AIGC/i,
    })
    expect(launchBtn).toHaveAttribute(
      'href',
      'https://aigc.moulimouli.example/login?sso=oidc&next=%2F'
    )
    expect(screen.getByRole('link', { name: 'Sign In' })).toHaveAttribute(
      'href',
      '/sign-in?redirect=%2Fproducts%2Faigc'
    )
    expect(screen.getByText('Workspace Entry & SSO')).toBeInTheDocument()
    expect(
      screen.getByText('https://aigc.moulimouli.example')
    ).toBeInTheDocument()
    expect(screen.getByText('Key highlights')).toBeInTheDocument()
  })

  it('wraps a long workspace entry and keeps the copy action accessible in beta', async () => {
    const url =
      'https://aigc.moulimouli.example/workspace/long-workspace-name-for-image-and-video-production'
    mockAigcConfig(url, 'beta')

    renderPage()

    expect(await screen.findByText('Beta')).toBeVisible()
    expect(screen.getByText(url)).toHaveClass('wrap-anywhere')
    expect(screen.getByRole('button', { name: 'Copy' })).toBeEnabled()
    expect(
      screen.getByRole('button', { name: 'Launch MouliMouli AIGC' })
    ).toHaveAttribute('href', url)
  })

  it('shows wallet secondary CTA and transfer link for signed-in users', async () => {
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
    mockAigcConfig('https://aigc.moulimouli.example', 'available')

    renderPage()

    expect(await screen.findByText('Available')).toBeVisible()
    expect(
      screen.getByRole('link', { name: 'Manage Subscription & Balance' })
    ).toHaveAttribute('href', '/wallet')
    expect(
      screen.getByRole('link', {
        name: 'Transfer credits to MouliMouli AIGC in Wallet',
      })
    ).toHaveAttribute('href', '/wallet')
  })
})
