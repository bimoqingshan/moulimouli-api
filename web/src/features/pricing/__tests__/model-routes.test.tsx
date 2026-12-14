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
  createRootRoute,
  createRouter,
  createMemoryHistory,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, it, expect } from 'vitest'

import { ModelRoutes } from '../components/ModelRoutes'
import {
  getModelCategory,
  modelFamily,
  modelResolutions,
} from '../lib/model-category'

afterEach(cleanup)
it('expands one model into multiple routes and collapses them from the keyboard', async () => {
  const user = userEvent.setup()
  const model = {
    id: 1,
    model_name: 'alpha',
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default', 'vip'],
    group_ratio: { default: 1, vip: 2 },
  }
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes models={[model]} options={{}} onDetails={() => {}} />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  const row = await screen.findByRole('button', { name: /alpha/ })
  expect(row.getAttribute('aria-expanded')).toBe('false')
  expect(row).toHaveTextContent('Up to 50% below the highest route price')
  await user.click(row)
  expect(row.getAttribute('aria-expanded')).toBe('true')
  expect(screen.getByText('vip')).toBeTruthy()
  expect(screen.getByText('Lowest route price')).toBeVisible()
  expect(screen.getByText('Basic member')).toBeTruthy()
  row.focus()
  await user.keyboard('{Enter}')
  expect(screen.queryByText('vip')).toBeNull()
})

it('groups Seedance route aliases while preserving quality and speed variants', () => {
  expect(modelFamily('seedance-2-0-fast-hc')).toBe('Seedance 2.0 Fast')
  expect(modelFamily('seedance-2.0-fast-g')).toBe('Seedance 2.0 Fast')
  expect(modelFamily('sd-2.5-720p-plus')).toBe('Seedance 2.5')
  expect(modelResolutions('sd-2.5-720p-plus')).toEqual(['720P'])
  expect(modelFamily('other-model')).toBe('other-model')
})
it.each([
  ['seedance2.5-T2', 'Video'],
  ['sd2.0-720p', 'Video'],
  ['minimax-h3-30s', 'Video'],
  ['gpt-image-2.6', 'Image'],
  ['nano-banana-2', 'Image'],
  ['Midjourney-v8.2', 'Image'],
  ['claude-opus-5-5', 'Text'],
])('classifies %s with only a generic endpoint as %s', (name, expected) => {
  expect(
    getModelCategory({
      id: 1,
      model_name: name,
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      supported_endpoint_types: ['openai'],
    })
  ).toBe(expected)
})
it('expands a single family into both original IDs and hides missing prices', async () => {
  const user = userEvent.setup()
  const models = ['seedance-2-0-fast-hc', 'seedance-2.0-fast-g'].map(
    (model_name, id) => ({
      id,
      model_name,
      quota_type: 0,
      price_unset: true,
      model_ratio: 37.5,
      completion_ratio: 1,
      group_ratio: { default: 1 },
      enable_groups: ['default'],
    })
  )
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes models={models} options={{}} onDetails={() => {}} />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  const row = await screen.findByRole('button', { name: /Seedance 2.0 Fast/ })
  await user.click(row)
  expect(screen.getByText(models[0].model_name)).toBeTruthy()
  expect(screen.getByText(models[1].model_name)).toBeTruthy()
  expect(screen.queryByText('75')).toBeNull()
  expect(screen.queryByText(/highest route price/)).toBeNull()
  expect(screen.getAllByText('Unset price').length).toBeGreaterThanOrEqual(2)
})

it('shows two priced families directly in the list without duplicate featured cards', async () => {
  const models = ['alpha', 'beta'].map((model_name, id) => ({
    id,
    model_name,
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
    group_ratio: { default: 1 },
  }))
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes models={models} options={{}} onDetails={() => {}} />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  expect(await screen.findByRole('button', { name: /alpha/ })).toBeTruthy()
  expect(screen.getByRole('button', { name: /beta/ })).toBeTruthy()
  expect(screen.getAllByRole('article')).toHaveLength(2)
  expect(screen.queryByRole('link', { name: 'Quick Start' })).toBeNull()
})

it.each([
  { caseName: 'equal prices', ratios: { default: 1, vip: 1 } },
  { caseName: 'missing price', ratios: { default: 1 } },
  {
    caseName: 'one selected route',
    ratios: { default: 1, vip: 2 },
    group: 'default',
  },
  { caseName: 'unset price', ratios: { default: 1, vip: 2 }, unset: true },
])(
  'omits the savings claim for $caseName',
  async ({ ratios, group, unset }) => {
    const model = {
      id: 1,
      model_name: 'alpha',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default', 'vip'],
      group_ratio: { ...ratios } as Record<string, number>,
      price_unset: unset,
    }
    const routeTree = createRootRoute({
      component: () => (
        <ModelRoutes
          models={[model]}
          options={{ selectedGroup: group }}
          onDetails={() => {}}
        />
      ),
    })
    const router = createRouter({
      routeTree,
      history: createMemoryHistory({ initialEntries: ['/'] }),
    })
    render(<RouterProvider router={router} />)
    const row = await screen.findByRole('button', { name: /alpha/ })
    expect(row).not.toHaveTextContent(/highest route price/)
    await userEvent.setup().click(row)
    expect(screen.queryByText('Lowest route price')).toBeNull()
  }
)
