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
import { cleanup, renderHook, waitFor } from '@testing-library/react'
import { afterEach, it, expect, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { DEFAULT_PARAMETER_ENABLED, STORAGE_KEYS } from '../../constants'
import {
  buildChatCompletionPayload,
  getInitialPlaygroundConfig,
} from '../../lib'
import { usePlaygroundOptions } from '../use-playground-options'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.setUser(null)
  localStorage.clear()
})

it('offers the full smart-routing catalog and applies an available deep link once', async () => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const request = vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: ['a', 'b'] },
  })
  const options = {
    currentModel: 'a',
    setModels: vi.fn(),
    updateConfig: vi.fn(),
  }
  const { rerender, unmount } = renderHook(
    (requestedModel: string) =>
      usePlaygroundOptions({ ...options, requestedModel }),
    {
      initialProps: 'missing',
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    }
  )
  await waitFor(() =>
    expect(options.setModels).toHaveBeenCalledWith([
      { value: 'a', label: 'a' },
      { value: 'b', label: 'b' },
    ])
  )
  expect(request).toHaveBeenCalledWith('/api/user/models', {
    params: { group: 'auto' },
  })
  expect(request).not.toHaveBeenCalledWith('/api/user/self/groups')
  expect(options.updateConfig).not.toHaveBeenCalledWith('model', 'missing')
  rerender('b')
  expect(options.updateConfig).toHaveBeenCalledWith('model', 'b')
  options.updateConfig.mockClear()
  rerender('b')
  expect(options.updateConfig).not.toHaveBeenCalled()
  unmount()
  client.clear()
})

it('ignores saved manual routing while retaining the model and generation settings', () => {
  useAuthStore.getState().auth.setUser({ id: 43, username: 'tester', role: 1 })
  localStorage.setItem(
    `${STORAGE_KEYS.CONFIG}:43`,
    JSON.stringify({
      model: 'b',
      group: 'vip',
      routingStrategy: 'speed',
      temperature: 0.3,
    })
  )
  const payload = buildChatCompletionPayload(
    [],
    getInitialPlaygroundConfig(),
    DEFAULT_PARAMETER_ENABLED
  )
  expect(payload).toMatchObject({ group: 'auto', model: 'b', temperature: 0.3 })
  expect(payload).not.toHaveProperty('routing_strategy')
})
