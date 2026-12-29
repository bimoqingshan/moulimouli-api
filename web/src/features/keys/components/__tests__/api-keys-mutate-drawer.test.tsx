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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterContextProvider,
} from '@tanstack/react-router'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, test, vi } from 'vitest'

import type { ApiKey } from '../../types'

const { createInstance } = await import('i18next')
const { I18nextProvider, initReactI18next } = await import('react-i18next')
const { QueryClient, QueryClientProvider } =
  await import('@tanstack/react-query')
const { api } = await import('@/lib/api')
const { ApiKeysProvider } = await import('../api-keys-provider')
const { ApiKeysMutateDrawer } = await import('../api-keys-mutate-drawer')

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

type ApiMethod = (url: string, data?: unknown) => Promise<{ data: unknown }>
type MockableApi = {
  get: ApiMethod
  post: ApiMethod
}
type RenderedDrawer = {
  queryClient: InstanceType<typeof QueryClient>
}

const apiClient = api as unknown as MockableApi
const originalGet = apiClient.get
const originalPost = apiClient.post
let renderedDrawer: RenderedDrawer | null = null

function installApiFixtures(
  createdPayloads: Array<Record<string, unknown>>,
  auto = true
) {
  apiClient.get = async (url) => {
    switch (url) {
      case '/api/user/models':
        return { data: { success: true, data: [] } }
      case '/api/user/self/groups':
        return {
          data: {
            success: true,
            data: {
              ...(auto
                ? { auto: { desc: 'Automatic routing', ratio: 'auto' } }
                : {}),
              default: { desc: 'Standard access', ratio: 1 },
              vip: { desc: 'Priority access', ratio: 2 },
            },
          },
        }
      default:
        throw new Error(`Unexpected GET ${url}`)
    }
  }
  apiClient.post = async (url, data) => {
    expect(url).toBe('/api/token/')
    expect(data && typeof data === 'object').toBeTruthy()
    createdPayloads.push(data as Record<string, unknown>)
    return { data: { success: true, data: {} } }
  }
}

async function renderCreateDrawer(expectReady = true): Promise<void> {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  renderedDrawer = { queryClient }

  render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <ApiKeysProvider>
          <ApiKeysMutateDrawer open onOpenChange={() => undefined} />
        </ApiKeysProvider>
      </I18nextProvider>
    </QueryClientProvider>
  )
  if (!expectReady) return
  await waitFor(
    () => {
      const saveButton = findButton('Save changes', false)
      expect(saveButton).toBeEnabled()
    },
    { timeout: 1500 }
  )
}

function findButton(text: string, required: true): HTMLButtonElement
function findButton(text: string, required: false): HTMLButtonElement | null
function findButton(text: string, required = true): HTMLButtonElement | null {
  const button = screen
    .queryAllByRole<HTMLButtonElement>('button')
    .find((candidate) => candidate.textContent?.includes(text))
  if (required && !button) {
    throw new Error(`Expected button containing "${text}"`)
  }
  return button ?? null
}

function changeInput(label: string, value: string): void {
  fireEvent.input(screen.getByLabelText(label), { target: { value } })
}

afterEach(() => {
  vi.restoreAllMocks()
  apiClient.get = originalGet
  apiClient.post = originalPost
  localStorage.clear()
  if (renderedDrawer) {
    renderedDrawer.queryClient.clear()
    renderedDrawer = null
  }
})

describe('API key routing', () => {
  test('creates every key with balanced routing without exposing group or retry controls', async () => {
    const payloads: Array<Record<string, unknown>> = []
    installApiFixtures(payloads)
    await renderCreateDrawer()
    expect(screen.getByText(/Smart Routing · Use one key/)).toBeVisible()
    expect(
      screen.queryByRole('link', { name: 'Edit routes in Smart Routing' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Group')).not.toBeInTheDocument()
    expect(screen.queryByText('All authorized groups')).not.toBeInTheDocument()
    expect(screen.queryByText('Auto group order')).not.toBeInTheDocument()
    expect(screen.queryByText('Cross-group retry')).not.toBeInTheDocument()
    changeInput('Name', 'batch')
    changeInput('Quantity', '2')
    fireEvent.click(findButton('Save changes', true))
    await waitFor(() => expect(payloads).toHaveLength(2))
    expect(payloads[0]?.name).toBe('batch')
    for (const payload of payloads) {
      expect(payload.group).toBe('auto')
      expect(payload.routing).toEqual({ strategy: 'balanced' })
      expect(payload).not.toHaveProperty('auto_groups')
      expect(payload.cross_group_retry).toBe(true)
    }
  })

  test('inherits the user group when smart routing is unavailable', async () => {
    const payloads: Array<Record<string, unknown>> = []
    installApiFixtures(payloads, false)
    await renderCreateDrawer()
    expect(screen.queryByText(/Smart Routing/)).not.toBeInTheDocument()
    expect(screen.queryByText('Group')).not.toBeInTheDocument()
    changeInput('Name', 'restricted')
    fireEvent.click(findButton('Save changes', true))
    await waitFor(() => expect(payloads).toHaveLength(1))
    expect(payloads[0]).toMatchObject({ group: '', cross_group_retry: false })
    expect(payloads[0]).not.toHaveProperty('routing')
  })

  test('blocks creation when routing permissions could not be loaded', async () => {
    const payloads: Array<Record<string, unknown>> = []
    installApiFixtures(payloads)
    const getFixture = apiClient.get
    apiClient.get = async (url) =>
      url === '/api/user/self/groups'
        ? { data: { success: false, message: 'Unavailable' } }
        : getFixture(url)
    await renderCreateDrawer(false)
    await waitFor(() =>
      expect(renderedDrawer?.queryClient.isFetching()).toBe(0)
    )
    const save = findButton('Save changes', true)
    expect(save).toBeDisabled()
    fireEvent.click(save)
    expect(payloads).toEqual([])
  })

  test.each([
    { group: 'auto', auto_groups: ['original'], cross_group_retry: false },
    { group: 'custom', auto_groups: [], cross_group_retry: false },
    {
      group: 'auto',
      auto_groups: [],
      cross_group_retry: true,
      routing: {
        strategy: 'speed' as const,
        models: { 'some-model': ['original'] },
      },
    },
  ])(
    'preserves hidden routing fields while editing $group keys with retry=$cross_group_retry',
    async (settings) => {
      const key: ApiKey = {
        id: 5,
        name: 'before',
        key: '',
        status: 1,
        remain_quota: 0,
        used_quota: 0,
        unlimited_quota: true,
        expired_time: -1,
        created_time: 1,
        accessed_time: 0,
        model_limits_enabled: true,
        model_limits: 'some-model',
        allow_ips: '192.0.2.1',
        allow_user_quota_query: false,
        ...settings,
      }
      installApiFixtures([])
      const getFixture = apiClient.get
      apiClient.get = async (url) =>
        url === '/api/token/5'
          ? { data: { success: true, data: key } }
          : getFixture(url)
      const put = vi
        .spyOn(api, 'put')
        .mockResolvedValue({ data: { success: true } })
      const queryClient = new QueryClient({
        defaultOptions: { queries: { retry: false } },
      })
      renderedDrawer = { queryClient }
      const router = createRouter({
        routeTree: createRootRoute(),
        history: createMemoryHistory({ initialEntries: ['/keys/'] }),
      })
      render(
        <QueryClientProvider client={queryClient}>
          <RouterContextProvider router={router}>
            <I18nextProvider i18n={i18n}>
              <ApiKeysProvider>
                <ApiKeysMutateDrawer
                  open
                  currentRow={{ ...key, group: 'stale' }}
                  onOpenChange={() => undefined}
                />
              </ApiKeysProvider>
            </I18nextProvider>
          </RouterContextProvider>
        </QueryClientProvider>
      )
      await waitFor(() =>
        expect(findButton('Save changes', true)).toBeEnabled()
      )
      expect(screen.queryByText('Group')).not.toBeInTheDocument()
      expect(
        screen.getByRole('link', { name: 'Edit routes in Smart Routing' })
      ).toHaveAttribute('href', '/smart-routing?keyId=5')
      expect(screen.queryByText('original')).not.toBeInTheDocument()
      expect(screen.queryByText('custom')).not.toBeInTheDocument()
      expect(screen.queryByText('Cross-group retry')).not.toBeInTheDocument()
      changeInput('Name', 'after')
      fireEvent.click(findButton('Save changes', true))
      await waitFor(() => expect(put).toHaveBeenCalledOnce())
      const payload = put.mock.calls[0][1]
      expect(payload).toMatchObject({
        id: key.id,
        name: 'after',
        group: key.group,
        cross_group_retry: key.cross_group_retry,
        model_limits_enabled: true,
        model_limits: 'some-model',
        allow_ips: '192.0.2.1',
        allow_user_quota_query: false,
      })
      expect(payload).not.toHaveProperty('auto_groups')
      expect(payload).not.toHaveProperty('routing')
    }
  )
})

describe('API key expiry across editing sessions', () => {
  test.each(['close', 'save'] as const)(
    'keeps an uncached key non-expiring after %s of a key with an expiry',
    async (finish) => {
      installApiFixtures([])
      const first: ApiKey = {
        id: 1,
        name: 'expiring',
        key: '',
        status: 1,
        remain_quota: 0,
        used_quota: 0,
        unlimited_quota: true,
        expired_time: 2000000000,
        created_time: 1,
        accessed_time: 0,
        group: 'default',
        auto_groups: [],
        cross_group_retry: false,
        model_limits_enabled: false,
        model_limits: '',
        allow_ips: '',
        allow_user_quota_query: true,
      }
      const second = { ...first, id: 2, name: 'non-expiring', expired_time: -1 }
      let resolveDetail!: (value: { data: unknown }) => void
      const detail = new Promise<{ data: unknown }>((resolve) => {
        resolveDetail = resolve
      })
      const getFixture = apiClient.get
      const get = vi.spyOn(apiClient, 'get').mockImplementation((url) => {
        if (url === '/api/token/1') {
          return Promise.resolve({ data: { success: true, data: first } })
        }
        if (url === '/api/token/2') return detail
        return getFixture(url)
      })
      const put = vi
        .spyOn(api, 'put')
        .mockResolvedValue({ data: { success: true } })
      const queryClient = new QueryClient({
        defaultOptions: { queries: { retry: false } },
      })
      renderedDrawer = { queryClient }
      const router = createRouter({
        routeTree: createRootRoute(),
        history: createMemoryHistory({ initialEntries: ['/keys/'] }),
      })
      const close = vi.fn()
      const tree = (currentRow: ApiKey, open: boolean) => (
        <QueryClientProvider client={queryClient}>
          <RouterContextProvider router={router}>
            <I18nextProvider i18n={i18n}>
              <ApiKeysProvider>
                <ApiKeysMutateDrawer
                  open={open}
                  currentRow={currentRow}
                  onOpenChange={close}
                />
              </ApiKeysProvider>
            </I18nextProvider>
          </RouterContextProvider>
        </QueryClientProvider>
      )
      const view = render(tree(first, true))
      await waitFor(() =>
        expect(findButton('Save changes', true)).toBeEnabled()
      )
      await waitFor(() => expect(screen.getByLabelText('Time')).toBeEnabled())

      if (finish === 'save') {
        fireEvent.click(findButton('Save changes', true))
        await waitFor(() => expect(put).toHaveBeenCalled())
        expect(put.mock.calls[0][1]).toMatchObject({
          id: 1,
          expired_time: 2000000000,
        })
      } else {
        fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[0])
      }
      await waitFor(() => expect(close.mock.calls[0]?.[0]).toBe(false))
      view.rerender(tree(first, false))
      await waitFor(() =>
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
      )
      view.rerender(tree(second, true))
      await waitFor(() => expect(get).toHaveBeenCalledWith('/api/token/2'))
      expect(findButton('Save changes', true)).toBeDisabled()
      await act(async () =>
        resolveDetail({ data: { success: true, data: second } })
      )
      await waitFor(() =>
        expect(findButton('Save changes', true)).toBeEnabled()
      )
      expect(
        screen.getByRole('button', { name: 'Never expires' })
      ).toBeVisible()
      expect(screen.getByLabelText('Time')).toBeDisabled()
      fireEvent.click(findButton('Save changes', true))
      await waitFor(() =>
        expect(put).toHaveBeenLastCalledWith(
          '/api/token/',
          expect.objectContaining({ id: 2, expired_time: -1 })
        )
      )
    }
  )

  test.each(['Never', 'Clear'])(
    'submits a non-expiring key when its date is cleared with %s',
    async (action) => {
      const payloads: Array<Record<string, unknown>> = []
      installApiFixtures(payloads)
      await renderCreateDrawer()
      changeInput('Name', 'no-expiry')
      fireEvent.click(screen.getByRole('button', { name: '1 Month' }))
      expect(screen.getByLabelText('Time')).toBeEnabled()
      fireEvent.click(screen.getByRole('button', { name: action }))
      expect(
        screen.getByRole('button', { name: 'Never expires' })
      ).toBeVisible()
      expect(screen.getByLabelText('Time')).toBeDisabled()
      fireEvent.click(findButton('Save changes', true))
      await waitFor(() => expect(payloads).toHaveLength(1))
      expect(payloads[0]?.expired_time).toBe(-1)
    }
  )
})

describe('API keys mutate drawer user quota query switch', () => {
  test('sends false for a new key after the switch, which starts on, is turned off', async () => {
    const createdPayloads: Array<Record<string, unknown>> = []
    installApiFixtures(createdPayloads)
    await renderCreateDrawer()

    fireEvent.click(findButton('Advanced Settings', true))
    const quotaQuerySwitch = await screen.findByRole('switch', {
      name: 'Allow querying user quota',
    })
    expect(quotaQuerySwitch).toBeChecked()
    fireEvent.click(quotaQuerySwitch)
    expect(quotaQuerySwitch).not.toBeChecked()

    changeInput('Name', 'no-user-quota')
    fireEvent.click(findButton('Save changes', true))
    await waitFor(() => expect(createdPayloads).toHaveLength(1))
    expect(createdPayloads[0]?.allow_user_quota_query).toBe(false)
  })
})
