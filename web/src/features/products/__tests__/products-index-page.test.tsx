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

import { DEFAULT_PUBLIC_PRODUCTS_CONFIG } from '../api'
import { ProductsIndexPage } from '../products-index-page'

vi.mock('@/components/layout', () => ({
  PublicLayout: (props: { children: ReactNode }) => <div>{props.children}</div>,
}))

vi.mock('@tanstack/react-router', () => ({
  Link: ({ to, children, ...props }: { to: string; children: ReactNode }) => (
    <a {...props} href={to}>
      {children}
    </a>
  ),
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
})

function renderPage() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={qc}>
      <ProductsIndexPage />
    </QueryClientProvider>
  )
}

describe('ProductsIndexPage', () => {
  it('links to the internal landing route when both route and externalUrl are configured', async () => {
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [
            {
              id: 'moulimouli-desktop',
              slug: 'desktop',
              name: 'MouliMouli Desktop',
              nameZh: 'MouliMouli 桌面端',
              description: 'Desktop workspace',
              descriptionZh: '桌面工作台',
              route: '/products/desktop',
              icon: 'desktop',
              badge: 'Desktop',
              status: 'available',
              enabled: true,
              sortOrder: 10,
            },
            {
              id: 'moulimouli-aigc',
              slug: 'aigc',
              name: 'MouliMouli AIGC',
              nameZh: 'MouliMouli AIGC',
              description: 'AIGC studio',
              descriptionZh: 'AIGC 工作台',
              route: '/products/aigc',
              externalUrl: 'https://aigc.moulimouli.example',
              icon: 'aigc',
              badge: 'AIGC',
              status: 'available',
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

    renderPage()

    expect(screen.getByRole('status', { name: 'Loading...' })).toHaveClass(
      'md:grid-cols-2'
    )
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    const exploreLinks = await screen.findAllByRole('link', {
      name: /^Explore /,
    })
    expect(exploreLinks).toHaveLength(2)
    expect(screen.getByRole('list')).toHaveClass('md:grid-cols-2')
    expect(
      within(exploreLinks[0]).getByRole('heading', {
        name: 'MouliMouli Desktop',
      })
    ).toBeVisible()
    expect(exploreLinks[0]).toHaveAccessibleDescription('Desktop workspace')
    expect(within(exploreLinks[1]).getByText('AIGC studio')).toBeVisible()
    expect(exploreLinks[0]).toHaveAttribute('href', '/products/desktop')
    expect(exploreLinks[1]).toHaveAttribute('href', '/products/aigc')
    expect(screen.queryByRole('link', { name: /^Open product/ })).toBeNull()
  })

  it('opens externalUrl directly when no internal route is configured', async () => {
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [
            {
              id: 'external-tool',
              slug: 'external-tool',
              name: 'External Tool',
              nameZh: '外部工具',
              description: 'Standalone external app',
              descriptionZh: '独立外部应用',
              route: '',
              externalUrl: 'https://tool.moulimouli.example',
              icon: 'gateway',
              status: 'available',
              enabled: true,
              sortOrder: 30,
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

    renderPage()

    const openLink = await screen.findByRole('link', {
      name: /Open product/i,
    })
    expect(openLink).toHaveAttribute('href', 'https://tool.moulimouli.example')
    expect(openLink).toHaveAttribute('target', '_blank')
    expect(
      within(openLink).getByRole('heading', { name: 'External Tool' })
    ).toBeVisible()
    expect(screen.getByRole('list')).not.toHaveClass('md:grid-cols-2')
    expect(screen.queryByText('MouliMouli AIGC')).not.toBeInTheDocument()
  })

  it('uses the bundled product suite when offline, with a single status and a named link per product', async () => {
    vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('offline'))

    const { container } = renderPage()

    expect(
      await screen.findByRole('heading', {
        name: 'MouliMouli Product Suite',
        level: 1,
      })
    ).toBeInTheDocument()
    expect(
      screen.getByText('One account for your AI tools')
    ).toBeInTheDocument()
    expect(
      await screen.findByRole('link', { name: 'Explore MouliMouli Agent' })
    ).toHaveAttribute('href', '/products/desktop')
    expect(
      screen.getByRole('link', { name: 'Explore MouliMouli AIGC' })
    ).toHaveAttribute('href', '/products/aigc')
    expect(screen.getByText('Coming Soon')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'MouliMouli Agent' })
    ).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'MouliMouli AIGC' })
    ).toBeInTheDocument()
    expect(container.querySelector('img')).toBeNull()
  })

  it('wraps long catalog labels without offering an action for a product with no destination', async () => {
    const name = 'MouliMouliReallyLongStudioNameWithoutSpaces'
    const badge = 'PrivateEarlyAccessEditionForCreators'
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [
            {
              ...DEFAULT_PUBLIC_PRODUCTS_CONFIG.products[0],
              name,
              badge,
              route: '',
              status: 'beta',
            },
          ],
        },
      },
    })

    renderPage()

    expect(await screen.findByRole('heading', { name })).toHaveClass(
      'wrap-anywhere'
    )
    expect(screen.getByText(badge)).toHaveClass('wrap-anywhere')
    expect(screen.getByText('Beta')).toBeVisible()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.queryByText('Explore')).not.toBeInTheDocument()
  })

  it('respects an empty catalog and never offers a disabled product', async () => {
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [
            {
              id: 'hidden',
              enabled: false,
              name: 'Unavailable',
              route: '/products/desktop',
            },
          ],
        },
      },
    })
    renderPage()
    expect(
      await screen.findByText('No products are available yet.')
    ).toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.queryByText('Unavailable')).not.toBeInTheDocument()
  })
})
