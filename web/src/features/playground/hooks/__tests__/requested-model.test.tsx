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
import { renderHook } from '@testing-library/react'
import { it, expect, vi } from 'vitest'

import { usePlaygroundOptions } from '../use-playground-options'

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
