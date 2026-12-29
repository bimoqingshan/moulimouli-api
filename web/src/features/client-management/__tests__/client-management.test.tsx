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
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { AnnouncementsTab } from '../components/announcements-tab'
import { ClientManagement } from '../index'

vi.mock('@/components/layout', () => ({
  Main: (props: { children: ReactNode }) => <main>{props.children}</main>,
}))

vi.mock('react-i18next', () => ({
  useTranslation: () => ({ t: (k: string) => k }),
}))

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useSystemConfigStore.setState({
    config: {
      ...useSystemConfigStore.getState().config,
      currency: { ...DEFAULT_CURRENCY_CONFIG },
    },
  })
})

describe('ClientManagement', () => {
  it('keeps desktop announcements local during preview, then sends the selected severity once', async () => {
    const user = userEvent.setup()
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    vi.spyOn(api, 'get')
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValue({ data: { code: 0, data: [] } })
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { code: 0, data: { id: 'new' } } })
    render(
      <QueryClientProvider client={client}>
        <AnnouncementsTab />
      </QueryClientProvider>
    )
    await user.click(await screen.findByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('No announcements')).toBeVisible()
    const publish = screen.getByRole('button', { name: 'Publish' })
    expect(publish).toBeDisabled()
    await user.type(screen.getByLabelText('Title'), 'Upgrade')
    await user.type(screen.getByLabelText('Content'), 'Friday')
    await user.click(screen.getByRole('combobox', { name: /Severity/ }))
    await user.click(await screen.findByRole('option', { name: 'Warning' }))
    const preview = within(
      screen.getByRole('complementary', { name: 'Preview' })
    )
    expect(preview.getByText('Warning')).toBeVisible()
    expect(preview.getByText('Friday')).toBeVisible()
    expect(post).not.toHaveBeenCalled()
    await user.click(publish)
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    expect(post).toHaveBeenCalledWith('/api/v1/admin/announcements', {
      title: 'Upgrade',
      content: 'Friday',
      level: 'warning',
    })
    await waitFor(() => expect(publish).toBeDisabled())
  })
  it('loads model config, saves edits, and switches to Products tab', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/v1/admin/client-config/models') {
        return {
          data: {
            code: 0,
            data: {
              providerKey: 'moulimouli-cloud',
              displayName: 'MouliMouli Cloud',
              syncPricingEnabled: true,
              fallbackModel: 'deepseek-chat',
              models: [],
            },
          },
        }
      }
      if (url === '/api/v1/admin/client-config/products') {
        return {
          data: {
            code: 0,
            data: {
              products: [
                {
                  id: 'desktop',
                  slug: 'desktop',
                  name: 'MouliMouli Desktop',
                  nameZh: 'MouliMouli 桌面端',
                  description: 'Desktop app',
                  descriptionZh: '桌面端',
                  route: '/products/desktop',
                  icon: 'desktop',
                  status: 'available',
                  enabled: true,
                  sortOrder: 10,
                },
              ],
              desktop: {
                latestVersion: '0.6.53',
                releaseNotesUrl: '',
                tagline: 'Tagline',
                taglineZh: '副标题',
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
      }
      return { data: { code: 0, data: [] } }
    })

    const putSpy = vi.spyOn(api, 'put').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          providerKey: 'moulimouli-cloud',
          displayName: 'MouliMouli Cloud Updated',
          syncPricingEnabled: true,
          fallbackModel: 'deepseek-chat',
          models: [],
        },
      },
    })

    const user = userEvent.setup()
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    render(
      <QueryClientProvider client={qc}>
        <ClientManagement />
      </QueryClientProvider>
    )

    const displayNameInput = await screen.findByLabelText('Display name')
    await user.clear(displayNameInput)
    await user.type(displayNameInput, 'MouliMouli Cloud Updated')
    await user.click(screen.getByRole('button', { name: /Save changes/i }))

    expect(putSpy).toHaveBeenCalledWith(
      '/api/v1/admin/client-config/models',
      expect.objectContaining({
        displayName: 'MouliMouli Cloud Updated',
      })
    )

    await user.click(screen.getByRole('tab', { name: /Products & Downloads/i }))
    expect(await screen.findByDisplayValue('0.6.53')).toBeInTheDocument()
  })

  it('loads OIDC config, edits issuer/secret/redirect URI, and saves', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/v1/admin/client-config/models') {
        return {
          data: {
            code: 0,
            data: {
              providerKey: 'moulimouli-cloud',
              displayName: 'MouliMouli Cloud',
              syncPricingEnabled: true,
              fallbackModel: 'deepseek-chat',
              models: [],
            },
          },
        }
      }
      if (url === '/api/v1/admin/client-config/oidc') {
        return {
          data: {
            code: 0,
            data: {
              issuer: 'http://localhost:3000',
              clients: [
                {
                  clientId: 'moulimouli-aigc',
                  name: 'MouliMouli AIGC',
                  hasSecret: false,
                  redirectUris: [],
                  allowedScopes: ['openid', 'profile', 'email'],
                  enabled: false,
                },
              ],
            },
          },
        }
      }
      return { data: { code: 0, data: [] } }
    })

    const putSpy = vi.spyOn(api, 'put').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          issuer: 'https://api.moulimouli.com',
          clients: [
            {
              clientId: 'moulimouli-aigc',
              name: 'MouliMouli AIGC',
              hasSecret: true,
              redirectUris: [
                'https://aigc.moulimouli.com/api/auth/oidc/callback',
              ],
              allowedScopes: ['openid', 'profile', 'email'],
              enabled: true,
            },
          ],
        },
      },
    })

    const user = userEvent.setup()
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    render(
      <QueryClientProvider client={qc}>
        <ClientManagement />
      </QueryClientProvider>
    )

    await user.click(screen.getByRole('tab', { name: /OIDC SSO/i }))
    const issuerInput = await screen.findByLabelText('Issuer URL')
    await user.clear(issuerInput)
    await user.type(issuerInput, 'https://api.moulimouli.com')

    const secretInput = screen.getByLabelText('Client secret')
    await user.type(secretInput, 'super-secret-value-1234')

    const redirectsInput = screen.getByLabelText('Redirect URIs (one per line)')
    await user.type(
      redirectsInput,
      'https://aigc.moulimouli.com/api/auth/oidc/callback'
    )

    await user.click(screen.getByRole('switch'))
    await user.click(screen.getByRole('button', { name: /Save changes/i }))

    expect(putSpy).toHaveBeenCalledWith('/api/v1/admin/client-config/oidc', {
      issuer: 'https://api.moulimouli.com',
      clients: [
        {
          clientId: 'moulimouli-aigc',
          name: 'MouliMouli AIGC',
          clientSecret: 'super-secret-value-1234',
          redirectUris: ['https://aigc.moulimouli.com/api/auth/oidc/callback'],
          allowedScopes: ['openid', 'profile', 'email'],
          enabled: true,
        },
      ],
    })
    expect(await screen.findByText('Secret configured')).toBeInTheDocument()
  })

  it('loads transfer config, edits endpoint/rate/enabled, and saves', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/v1/admin/client-config/models') {
        return {
          data: {
            code: 0,
            data: {
              providerKey: 'moulimouli-cloud',
              displayName: 'MouliMouli Cloud',
              syncPricingEnabled: true,
              fallbackModel: 'deepseek-chat',
              models: [],
            },
          },
        }
      }
      if (url === '/api/v1/admin/client-config/transfers') {
        return {
          data: {
            code: 0,
            data: {
              targets: [
                {
                  id: 'moulimouli-aigc',
                  name: 'MouliMouli AIGC',
                  nameZh: 'MouliMouli AIGC',
                  endpointUrl: '',
                  hasSecret: true,
                  creditsPerUsd: 7,
                  unitLabel: 'Credits',
                  unitLabelZh: '积分',
                  minUsd: 1,
                  maxUsd: 1000,
                  enabled: false,
                },
              ],
            },
          },
        }
      }
      return { data: { code: 0, data: [] } }
    })

    const putSpy = vi.spyOn(api, 'put').mockResolvedValueOnce({
      data: {
        code: 0,
        data: {
          targets: [
            {
              id: 'moulimouli-aigc',
              name: 'MouliMouli AIGC',
              nameZh: 'MouliMouli AIGC',
              endpointUrl:
                'https://aigc.moulimouli.com/api/linghua/internal/credits/grant',
              hasSecret: true,
              creditsPerUsd: 10,
              unitLabel: 'Credits',
              unitLabelZh: '积分',
              minUsd: 1,
              maxUsd: 1000,
              enabled: true,
            },
          ],
        },
      },
    })

    const user = userEvent.setup()
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    render(
      <QueryClientProvider client={qc}>
        <ClientManagement />
      </QueryClientProvider>
    )

    await user.click(screen.getByRole('tab', { name: /Quota Transfer/i }))
    const endpointInput = await screen.findByLabelText('Grant endpoint URL')
    await user.type(
      endpointInput,
      'https://aigc.moulimouli.com/api/linghua/internal/credits/grant'
    )

    const rateInput = screen.getByLabelText('Credits per 1 USD')
    await user.clear(rateInput)
    await user.type(rateInput, '10')

    await user.click(screen.getByRole('switch'))
    await user.click(screen.getByRole('button', { name: /Save changes/i }))

    expect(putSpy).toHaveBeenCalledWith(
      '/api/v1/admin/client-config/transfers',
      {
        targets: [
          {
            id: 'moulimouli-aigc',
            name: 'MouliMouli AIGC',
            nameZh: 'MouliMouli AIGC',
            endpointUrl:
              'https://aigc.moulimouli.com/api/linghua/internal/credits/grant',
            creditsPerUsd: 10,
            unitLabel: 'Credits',
            unitLabelZh: '积分',
            minUsd: 1,
            maxUsd: 1000,
            enabled: true,
          },
        ],
      }
    )
  })

  it('uses CNY labels for transfer config when display mode is CNY', async () => {
    useSystemConfigStore.setState({
      config: {
        ...useSystemConfigStore.getState().config,
        currency: {
          ...DEFAULT_CURRENCY_CONFIG,
          quotaDisplayType: 'CNY',
          usdExchangeRate: 7,
        },
      },
    })
    vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
      if (url === '/api/v1/admin/client-config/models') {
        return {
          data: {
            code: 0,
            data: {
              providerKey: 'moulimouli-cloud',
              displayName: 'MouliMouli Cloud',
              syncPricingEnabled: true,
              fallbackModel: 'deepseek-chat',
              models: [],
            },
          },
        }
      }
      if (url === '/api/v1/admin/client-config/transfers') {
        return {
          data: {
            code: 0,
            data: {
              targets: [
                {
                  id: 'moulimouli-aigc',
                  name: 'MouliMouli AIGC',
                  nameZh: 'MouliMouli AIGC',
                  endpointUrl:
                    'https://moulimouli.com/api/linghua/internal/credits/grant',
                  hasSecret: true,
                  creditsPerUsd: 1,
                  unitLabel: 'Credits',
                  unitLabelZh: '积分',
                  minUsd: 1,
                  maxUsd: 1000,
                  enabled: true,
                },
              ],
            },
          },
        }
      }
      return { data: { code: 0, data: [] } }
    })

    const user = userEvent.setup()
    const qc = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })
    render(
      <QueryClientProvider client={qc}>
        <ClientManagement />
      </QueryClientProvider>
    )

    await user.click(screen.getByRole('tab', { name: /Quota Transfer/i }))
    expect(await screen.findByLabelText('Credits per 1 CNY')).toBeVisible()
    expect(screen.getByLabelText('Min CNY')).toBeVisible()
    expect(screen.getByLabelText('Max CNY')).toBeVisible()
    expect(screen.queryByLabelText('Credits per 1 USD')).not.toBeInTheDocument()
  })
})
