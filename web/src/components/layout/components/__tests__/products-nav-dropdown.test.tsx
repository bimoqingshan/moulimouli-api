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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  DEFAULT_PUBLIC_PRODUCTS_CONFIG,
  PUBLIC_PRODUCTS_QUERY_KEY,
  type PublicProductsConfig,
} from '@/features/products/api'
import { api } from '@/lib/api'

import { ProductsNavDropdown } from '../products-nav-dropdown'

const mockNavigate = vi.fn()

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => mockNavigate,
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (k: string) => k,
    i18n: { language: 'en', resolvedLanguage: 'en' },
  }),
}))

function renderDropdown(
  pathname = '/products/desktop',
  config?: PublicProductsConfig
) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  if (config) qc.setQueryData(PUBLIC_PRODUCTS_QUERY_KEY, config)
  return render(
    <QueryClientProvider client={qc}>
      <ProductsNavDropdown pathname={pathname} />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  mockNavigate.mockReset()
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('ProductsNavDropdown', () => {
  it('marks only the current product when the menu opens on a detail page', async () => {
    const user = userEvent.setup()
    renderDropdown('/products/aigc', DEFAULT_PUBLIC_PRODUCTS_CONFIG)

    await user.click(screen.getByRole('button', { name: 'Products' }))
    expect(
      screen.getByRole('menuitem', { current: 'page' })
    ).toHaveAccessibleName(/MouliMouli AIGC/)
  })

  it('moves focus into the menu on ArrowDown and back to Products on Escape', async () => {
    const user = userEvent.setup()
    renderDropdown('/products/desktop', DEFAULT_PUBLIC_PRODUCTS_CONFIG)
    const trigger = screen.getByRole('button', { name: 'Products' })

    await user.tab()
    expect(trigger).toHaveFocus()
    await user.keyboard('{ArrowDown}')
    const firstItem = await screen.findByRole('menuitem', {
      name: /MouliMouli Agent/,
    })
    await waitFor(() => expect(firstItem).toHaveFocus())
    expect(firstItem).toHaveClass('focus-visible:inset-ring-2')
    expect(trigger).toHaveAttribute('aria-expanded', 'true')

    await user.keyboard('{Escape}')
    await waitFor(() => expect(trigger).toHaveFocus())
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
  })

  it('wraps long product names and badges and limits descriptions to two lines', async () => {
    const name = 'MouliMouliEnterpriseWorkspaceForDistributedTeams'
    const badge = 'CrossPlatformEnterpriseEdition'
    const description =
      'A collaborative desktop workspace for managing assistants, projects, and shared knowledge across multiple teams and devices.'
    const user = userEvent.setup()
    renderDropdown('/products/desktop', {
      ...DEFAULT_PUBLIC_PRODUCTS_CONFIG,
      products: [
        {
          ...DEFAULT_PUBLIC_PRODUCTS_CONFIG.products[0],
          name,
          badge,
          description,
        },
      ],
    })

    await user.click(screen.getByRole('button', { name: 'Products' }))
    expect(screen.getByText(name)).toHaveClass('wrap-anywhere')
    expect(screen.getByText(badge)).toHaveClass('wrap-anywhere')
    expect(screen.getByText(description)).toHaveClass('line-clamp-2')
  })

  it('renders enabled products from /api/v1/products and hides disabled ones', async () => {
    vi.spyOn(api, 'get').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          products: [
            {
              id: 'desktop-app',
              slug: 'desktop',
              name: 'Dynamic Desktop',
              nameZh: '动态桌面端',
              description: 'Latest desktop client',
              descriptionZh: '最新桌面端',
              route: '/products/desktop',
              icon: 'desktop',
              status: 'available',
              enabled: true,
              sortOrder: 10,
            },
            {
              id: 'hidden-product',
              slug: 'hidden',
              name: 'Hidden Product',
              nameZh: '隐藏产品',
              description: 'Should not render',
              descriptionZh: '不应显示',
              route: '/products/hidden',
              icon: 'gateway',
              status: 'coming-soon',
              enabled: false,
              sortOrder: 20,
            },
          ],
          desktop: {
            latestVersion: '1.0.0',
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

    const user = userEvent.setup()
    renderDropdown()
    await user.click(screen.getByRole('button', { name: /Products/i }))

    expect(await screen.findByText('Dynamic Desktop')).toBeInTheDocument()
    expect(screen.queryByText('Hidden Product')).not.toBeInTheDocument()
    expect(screen.getByText('View all products')).toBeInTheDocument()

    await user.click(screen.getByText('View all products'))
    expect(mockNavigate).toHaveBeenCalledWith({ to: '/products' })
  })

  it('falls back to default catalog items when the products API fails', async () => {
    vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('network error'))

    const user = userEvent.setup()
    renderDropdown()
    await user.click(screen.getByRole('button', { name: /Products/i }))

    expect(await screen.findByText('MouliMouli Agent')).toBeInTheDocument()
    expect(screen.getByText('MouliMouli AIGC')).toBeInTheDocument()
    expect(screen.getByText('Coming Soon')).toBeInTheDocument()
    expect(screen.queryByText('API Gateway')).not.toBeInTheDocument()
  })

  it('prefers internal route over externalUrl when navigating and opens externalUrl only when route is empty', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)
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
              description: 'AIGC studio',
              descriptionZh: 'AIGC 工作台',
              route: '/products/aigc',
              externalUrl: 'https://aigc.moulimouli.example',
              icon: 'aigc',
              status: 'available',
              enabled: true,
              sortOrder: 10,
            },
            {
              id: 'ext-only',
              slug: 'ext-only',
              name: 'External Only',
              nameZh: '纯外部应用',
              description: 'External link only',
              descriptionZh: '仅外部链接',
              route: '',
              externalUrl: 'https://ext.moulimouli.example',
              icon: 'gateway',
              status: 'available',
              enabled: true,
              sortOrder: 20,
            },
          ],
          desktop: {
            latestVersion: '1.0.0',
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

    const user = userEvent.setup()
    renderDropdown()
    await user.click(screen.getByRole('button', { name: /Products/i }))
    await user.click(await screen.findByText('MouliMouli AIGC'))

    expect(mockNavigate).toHaveBeenCalledWith({ to: '/products/aigc' })
    expect(openSpy).not.toHaveBeenCalled()

    await user.click(screen.getByRole('button', { name: /Products/i }))
    await user.click(await screen.findByText('External Only'))

    expect(openSpy).toHaveBeenCalledWith(
      'https://ext.moulimouli.example',
      '_blank',
      'noopener,noreferrer'
    )
  })
})
