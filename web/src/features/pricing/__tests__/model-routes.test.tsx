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
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, it, expect } from 'vitest'

import type { PerfModelSummary } from '@/features/performance-metrics/types'

import { ModelRoutes } from '../components/ModelRoutes'
import { PricingTable } from '../components/pricing-table'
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
  expect(screen.getAllByText('Default group')).toHaveLength(2)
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
it('keeps distinct model IDs as separate cards and hides missing prices', async () => {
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
  const firstRow = await screen.findByRole('button', {
    name: /seedance-2-0-fast-hc/,
  })
  const secondRow = screen.getByRole('button', {
    name: /seedance-2\.0-fast-g/,
  })
  expect(screen.getAllByRole('article')).toHaveLength(2)
  await user.click(firstRow)
  await user.click(secondRow)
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

it('renders 24h success rate progress, hourly trend, and related metrics on route cards', async () => {
  const model = {
    id: 1,
    model_name: 'alpha-pro',
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
    group_ratio: { default: 1 },
  }
  const perfByModel = new Map<string, PerfModelSummary>([
    [
      'alpha-pro',
      {
        model_name: 'alpha-pro',
        avg_latency_ms: 1250,
        success_rate: 98.5,
        avg_tps: 45.2,
        request_count: 1500,
        recent_success_series: [
          { ts: 3600, success_rate: 100 },
          { ts: 7200, success_rate: 95 },
        ],
      },
    ],
  ])
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes
        models={[model]}
        options={{}}
        onDetails={() => {}}
        perfByModel={perfByModel}
      />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  const metrics = await screen.findByRole('group', {
    name: 'Performance metrics for the last 24 hours',
  })
  const bar = within(metrics).getByRole('progressbar', {
    name: '24h success rate',
  })
  expect(bar).toHaveAttribute('aria-valuenow', '98.5')
  expect(within(metrics).getByText('98.50%')).toHaveClass('text-emerald-500')
  expect(
    within(metrics).getByRole('img', { name: '24h success rate' }).children
  ).toHaveLength(2)
  expect(within(metrics).getByText('1.25s')).toBeVisible()
  expect(within(metrics).getByText('45.2 t/s')).toBeVisible()
  expect(within(metrics).getByText(/1\.5K/i)).toBeVisible()
})

it('shows real 0.00% progress for zero success rate and omits progressbar when metrics are missing or NaN', async () => {
  const models = ['zero-model', 'missing-model', 'nan-model'].map(
    (model_name, id) => ({
      id,
      model_name,
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    })
  )
  const perfByModel = new Map<string, PerfModelSummary>([
    [
      'zero-model',
      {
        model_name: 'zero-model',
        avg_latency_ms: 0,
        success_rate: 0,
        avg_tps: 0,
        request_count: 3,
      },
    ],
    [
      'nan-model',
      {
        model_name: 'nan-model',
        avg_latency_ms: Number.NaN,
        success_rate: Number.NaN,
        avg_tps: Number.NaN,
      },
    ],
  ])
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes
        models={models}
        options={{}}
        onDetails={() => {}}
        perfByModel={perfByModel}
      />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  const [zeroGroup, missingGroup, nanGroup] = await screen.findAllByRole(
    'group',
    { name: 'Performance metrics for the last 24 hours' }
  )
  const zeroBar = within(zeroGroup).getByRole('progressbar', {
    name: '24h success rate',
  })
  expect(zeroBar).toHaveAttribute('aria-valuenow', '0')
  expect(within(zeroGroup).getByText('0.00%')).toHaveClass('text-red-600')
  expect(
    within(missingGroup).queryByRole('progressbar')
  ).not.toBeInTheDocument()
  expect(within(missingGroup).queryByRole('img')).not.toBeInTheDocument()
  expect(within(nanGroup).queryByRole('progressbar')).not.toBeInTheDocument()
  expect(within(nanGroup).queryByRole('img')).not.toBeInTheDocument()
  expect(within(missingGroup).getAllByText('—')).toHaveLength(4)
  expect(within(nanGroup).getAllByText('—')).toHaveLength(4)
})

it('applies success rate color grading across excellent, warning, and critical thresholds', async () => {
  const models = ['full', 'warn', 'crit'].map((model_name, id) => ({
    id,
    model_name,
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
    group_ratio: { default: 1 },
  }))
  const perfByModel = new Map<string, PerfModelSummary>([
    [
      'full',
      {
        model_name: 'full',
        avg_latency_ms: 200,
        success_rate: 100,
        avg_tps: 80,
        request_count: 10,
      },
    ],
    [
      'warn',
      {
        model_name: 'warn',
        avg_latency_ms: 200,
        success_rate: 80,
        avg_tps: 80,
        request_count: 10,
      },
    ],
    [
      'crit',
      {
        model_name: 'crit',
        avg_latency_ms: 200,
        success_rate: 50,
        avg_tps: 80,
        request_count: 10,
      },
    ],
  ])
  const routeTree = createRootRoute({
    component: () => (
      <ModelRoutes
        models={models}
        options={{}}
        onDetails={() => {}}
        perfByModel={perfByModel}
      />
    ),
  })
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(<RouterProvider router={router} />)
  expect(await screen.findByText('100.00%')).toHaveClass('text-emerald-600')
  expect(screen.getByText('80.00%')).toHaveClass('text-amber-600')
  expect(screen.getByText('50.00%')).toHaveClass('text-red-600')
})

it('renders expanded model metadata only when present', async () => {
  const user = userEvent.setup()
  const models = [
    {
      id: 1,
      model_name: 'rich-model',
      description: 'Fast reasoning model',
      context_length: 128000,
      max_output_tokens: 16000,
      supported_endpoint_types: ['openai', 'anthropic'],
      tags: 'reasoning,coding',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    },
    {
      id: 2,
      model_name: 'bare-model',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    },
  ]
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
  const richButton = await screen.findByRole('button', { name: /rich-model/ })
  const bareButton = screen.getByRole('button', { name: /bare-model/ })
  expect(richButton).toHaveTextContent(/128K/i)
  await user.click(richButton)
  await user.click(bareButton)
  const [richArticle, bareArticle] = screen.getAllByRole('article')
  expect(
    within(richArticle).getAllByText('Fast reasoning model').length
  ).toBeGreaterThanOrEqual(2)
  expect(within(richArticle).getByText('Max output')).toBeVisible()
  expect(within(richArticle).getByText(/16K/i)).toBeVisible()
  expect(within(richArticle).getByText('openai')).toBeVisible()
  expect(within(richArticle).getByText('anthropic')).toBeVisible()
  expect(within(richArticle).getByText('reasoning')).toBeVisible()
  expect(within(richArticle).getByText('coding')).toBeVisible()
  expect(within(bareArticle).queryByText('Max output')).toBeNull()
  expect(within(bareArticle).queryByText('Endpoints')).toBeNull()
  expect(within(bareArticle).queryByText('Tags')).toBeNull()
})

it('renders the Success rate column in PricingTable with progressbar only when data exists', () => {
  const models = [
    {
      id: 1,
      model_name: 'healthy-model',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    },
    {
      id: 2,
      model_name: 'idle-model',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default'],
      group_ratio: { default: 1 },
    },
  ]
  const perfByModel = new Map<string, PerfModelSummary>([
    [
      'healthy-model',
      {
        model_name: 'healthy-model',
        avg_latency_ms: 450,
        success_rate: 96.4,
        avg_tps: 60,
        request_count: 240,
      },
    ],
  ])
  render(<PricingTable models={models} perfByModel={perfByModel} />)
  expect(
    screen.getByRole('columnheader', { name: 'Success rate' })
  ).toBeVisible()
  const rows = screen.getAllByRole('row')
  const healthyRow = rows.find((r) => r.textContent?.includes('healthy-model'))
  const idleRow = rows.find((r) => r.textContent?.includes('idle-model'))
  if (!healthyRow || !idleRow) {
    throw new Error('Expected healthy-model and idle-model rows')
  }
  const bar = within(healthyRow).getByRole('progressbar', {
    name: '24h success rate',
  })
  expect(bar).toHaveAttribute('aria-valuenow', '96.4')
  expect(within(healthyRow).getByText('96.40%')).toBeVisible()
  expect(within(healthyRow).getByText('450ms')).toBeVisible()
  const idleMetrics = within(idleRow).getByRole('group', {
    name: 'Performance metrics for the last 24 hours',
  })
  expect(within(idleMetrics).queryByRole('progressbar')).not.toBeInTheDocument()
  expect(within(idleMetrics).getByText('—')).toBeVisible()
})
