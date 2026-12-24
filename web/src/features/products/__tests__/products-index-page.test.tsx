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

import { ProductsIndexPage } from '../products-index-page'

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

    const exploreLinks = await screen.findAllByRole('link', { name: 'Explore' })
    expect(exploreLinks).toHaveLength(2)
    expect(exploreLinks[0]).toHaveAttribute('href', '/products/desktop')
    expect(exploreLinks[1]).toHaveAttribute('href', '/products/aigc')
    expect(screen.queryByRole('link', { name: 'Open product' })).toBeNull()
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

    const openLink = await screen.findByRole('button', {
      name: /Open product/i,
    })
    expect(openLink).toHaveAttribute('href', 'https://tool.moulimouli.example')
  })

  it('presents the catalog as a product suite with a product preview for each configured item', async () => {
    vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('offline'))

    const { container } = renderPage()

    expect(
      await screen.findByRole('heading', { name: 'Products' })
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        'Explore desktop clients, unified AI gateways, and hosted capabilities powered by one account.'
      )
    ).toBeInTheDocument()
    expect(screen.getAllByRole('link', { name: 'Explore' })).toHaveLength(2)
    expect(screen.getByText('MouliMouli Agent')).toBeInTheDocument()
    expect(screen.getByText('MouliMouli AIGC')).toBeInTheDocument()
    expect(container.querySelector('img')).toBeNull()
  })
})
