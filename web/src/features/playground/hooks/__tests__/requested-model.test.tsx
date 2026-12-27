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
import { cleanup, render, renderHook, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, it, expect, vi } from 'vitest'

import { ModelGroupSelector } from '@/components/model-group-selector'

import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../constants'
import { buildChatCompletionPayload, getGroupFallback } from '../../lib'
import { usePlaygroundOptions } from '../use-playground-options'

afterEach(cleanup)

it('applies the catalog model once when it is available in the current group', () => {
  const client = new QueryClient({
    defaultOptions: { queries: { staleTime: Infinity } },
  })
  client.setQueryData(
    ['playground-groups'],
    [{ value: 'default', label: 'default' }]
  )
  client.setQueryData(
    ['playground-models', 'default'],
    ['a', 'b'].map((value) => ({ value, label: value }))
  )
  const updateConfig = vi.fn()
  const options = {
    currentGroup: 'default',
    currentModel: 'a',
    setGroups: vi.fn(),
    setModels: vi.fn(),
    updateConfig,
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
  expect(updateConfig).not.toHaveBeenCalledWith('model', 'missing')
  rerender('b')
  expect(updateConfig).toHaveBeenCalledWith('model', 'b')
  updateConfig.mockClear()
  rerender('b')
  expect(updateConfig).not.toHaveBeenCalled()
  unmount()
  client.clear()
})

it('prefers auto group fallback and sends routing_strategy only for auto', () => {
  expect(
    getGroupFallback(
      [
        { value: 'default', label: 'Default group', ratio: 1 },
        { value: 'auto', label: 'Smart Routing', ratio: 'auto' },
      ],
      'missing'
    )
  ).toBe('auto')
  expect(
    getGroupFallback(
      [
        { value: 'default', label: 'Default group', ratio: 1 },
        { value: 'auto', label: 'Smart Routing', ratio: 'auto' },
      ],
      'default'
    )
  ).toBe('auto')
  expect(
    getGroupFallback(
      [
        { value: 'default', label: 'Default group', ratio: 1 },
        { value: 'vip', label: 'vip', ratio: 2 },
        { value: 'auto', label: 'Smart Routing', ratio: 'auto' },
      ],
      'default'
    )
  ).toBeNull()
  expect(
    getGroupFallback(
      [{ value: 'default', label: 'Default group', ratio: 1 }],
      'missing'
    )
  ).toBe('default')

  const autoPayload = buildChatCompletionPayload(
    [],
    { ...DEFAULT_CONFIG, group: 'auto', routingStrategy: 'speed' },
    DEFAULT_PARAMETER_ENABLED
  )
  expect(autoPayload.routing_strategy).toBe('speed')

  const directPayload = buildChatCompletionPayload(
    [],
    { ...DEFAULT_CONFIG, group: 'default', routingStrategy: 'speed' },
    DEFAULT_PARAMETER_ENABLED
  )
  expect(directPayload.routing_strategy).toBeUndefined()
})

it('shows only Routing Strategy when a single route group exists alongside auto', async () => {
  const user = userEvent.setup()
  const onRoutingStrategyChange = vi.fn()
  const { rerender } = render(
    <ModelGroupSelector
      selectedModel='gpt-4o'
      models={[{ value: 'gpt-4o', label: 'gpt-4o' }]}
      onModelChange={() => {}}
      selectedGroup='auto'
      groups={[
        { value: 'auto', label: 'Smart Routing', ratio: 'auto' },
        { value: 'default', label: 'Default group', ratio: 1 },
      ]}
      onGroupChange={() => {}}
      routingStrategy='balanced'
      defaultRoutingStrategy='balanced'
      onRoutingStrategyChange={onRoutingStrategyChange}
    />
  )

  await user.click(screen.getByRole('combobox'))
  expect(screen.queryByText('Model Group')).toBeNull()
  expect(screen.queryByText('Default group')).toBeNull()
  expect(await screen.findByText('Routing Strategy')).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Speed first' }))
  expect(onRoutingStrategyChange).toHaveBeenCalledWith('speed')

  rerender(
    <ModelGroupSelector
      selectedModel='gpt-4o'
      models={[{ value: 'gpt-4o', label: 'gpt-4o' }]}
      onModelChange={() => {}}
      selectedGroup='auto'
      groups={[
        { value: 'auto', label: 'Smart Routing', ratio: 'auto' },
        { value: 'default', label: 'Default group', ratio: 1 },
        { value: 'vip', label: 'vip', ratio: 2 },
      ]}
      onGroupChange={() => {}}
      routingStrategy='balanced'
      defaultRoutingStrategy='balanced'
      onRoutingStrategyChange={onRoutingStrategyChange}
    />
  )

  expect(await screen.findByText('Model Group')).toBeVisible()
  expect(screen.getByText('Default group')).toBeVisible()
  expect(screen.getByText('Routing Strategy')).toBeVisible()
})
