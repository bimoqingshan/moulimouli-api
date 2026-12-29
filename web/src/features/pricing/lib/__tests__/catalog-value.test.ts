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
import { describe, expect, it } from 'vitest'

import type { UsageLog } from '@/features/usage-logs/data/schema'

import {
  compareUsage,
  estimateUnits,
  referencePrices,
  unitPrice,
} from '../catalog-value'
import { discoveryModels } from '../discovery'
import { validPromotion, visibleCampaigns, type Campaign } from '../promotion'

const model = {
  id: 1,
  model_name: 'example',
  model_ratio: 1,
  completion_ratio: 2,
  quota_type: 0,
  enable_groups: ['default', 'fast'],
  group_ratio: { default: 1, fast: 2 },
}
describe('catalog prices', () => {
  it('ranks offers by the cheapest visible channel with its own group ratio', () => {
    const shared = {
      ...model,
      channel_routes: [
        {
          channel_id: 22,
          group: 'default',
          billing_expr: 'tier("chat", p * 4 + c * 8)',
        },
        {
          channel_id: 23,
          group: 'fast',
          billing_expr: 'tier("chat", p * 1 + c * 2)',
        },
        {
          channel_id: 24,
          group: 'fast',
          billing_expr: 'tier("chat", p * 2 + c * 4)',
        },
        {
          channel_id: 25,
          group: 'hidden',
          billing_expr: 'tier("chat", p * 0 + c * 0)',
        },
      ],
    }
    expect(unitPrice(shared)).toMatchObject({ group: 'fast', price: 0.004 })
    expect(unitPrice(shared, 'default')).toMatchObject({
      group: 'default',
      price: 0.008,
    })
    expect(unitPrice(shared, 'hidden')).toBeUndefined()
  })
  it('applies the selected group to the request minimum when ranking a short chat', () => {
    const price = unitPrice(
      {
        ...model,
        billing_mode: 'tiered_expr',
        billing_expr: 'tier("standard", max(100, p * 0.01 + c * 0.04))',
      },
      'fast'
    )
    expect(price?.price).toBe(0.0002)
  })
  it('uses the chosen group for a 1000+500 token chat and skips unpriced or conditional offers', () => {
    expect(unitPrice(model)?.price).toBe(0.004)
    expect(unitPrice(model, 'fast')?.price).toBe(0.008)
    expect(unitPrice({ ...model, price_unset: true })).toBeUndefined()
    expect(unitPrice({ ...model, billing_mode: 'tiered_expr' })).toBeUndefined()
    expect(
      estimateUnits(10, { unit: 'second', price: 0.8, group: 'fast' })
    ).toBe(12)
    expect(
      estimateUnits(10, { unit: 'request', price: 0, group: 'default' })
    ).toBeUndefined()
  })
  it('charges cached input once and omits subscription and unverified records', () => {
    const ref = referencePrices([
      {
        model: 'example',
        input: 2,
        output: 4,
        cache: 1,
        date: '2020-01-01',
        source: 'https://example.com/',
      },
    ])
    const log = {
      model_name: 'example',
      type: 2,
      quota: 500,
      prompt_tokens: 1000,
      completion_tokens: 500,
      other: JSON.stringify({
        billing_source: 'wallet',
        cache_tokens: 500,
        model_price: -1,
      }),
    } as UsageLog
    expect(
      compareUsage(
        [
          log,
          { ...log, other: '{}' },
          { ...log, other: '{"billing_source":"subscription"}' },
          { ...log, model_name: 'unknown' },
        ],
        ref,
        500000
      )
    ).toMatchObject({ count: 1, actual: 0.001, reference: 0.0035 })
  })
  it('ranks only sampled models and preserves favorite order', () => {
    const second = { ...model, model_name: 'second', model_ratio: 0.5 }
    const models = [model, second]
    expect(
      discoveryModels(
        models,
        'hot',
        [
          {
            model_name: 'example',
            request_count: 3,
            avg_latency_ms: 500,
            success_rate: 90,
            avg_tps: 5,
          },
        ],
        [],
        []
      )
    ).toEqual([model])
    expect(discoveryModels(models, 'value', [], [], [])).toEqual([
      second,
      model,
    ])
    expect(discoveryModels(models, 'favorites', [], [], ['second'])).toEqual([
      second,
    ])
  })
})
const campaign: Campaign = {
  title: 'Test',
  body: 'Details',
  action: 'View',
  target: '/pricing',
  start: '2025-01-01T00:00:00Z',
  end: '2025-02-01T00:00:00Z',
  audience: 'new',
  frequency: 'once',
}
it('respects the audience and excludes the closing instant', () => {
  expect(
    visibleCampaigns(
      [campaign],
      { request_count: 0 },
      Date.parse(campaign.start)
    )
  ).toEqual([campaign])
  expect(
    visibleCampaigns([campaign], null, Date.parse(campaign.start))
  ).toEqual([])
  expect(
    visibleCampaigns([campaign], { request_count: 0 }, Date.parse(campaign.end))
  ).toEqual([])
})
it('validates destinations and cover URLs', () => {
  const config = (overrides: Partial<Campaign>) =>
    JSON.stringify({
      campaigns: [{ ...campaign, ...overrides }],
      references: [],
    })
  expect(validPromotion(config({}))).toBe(true)
  expect(validPromotion(config({ target: '//elsewhere.test' }))).toBe(false)
  expect(validPromotion(config({ cover: 'wrong' }))).toBe(false)
})
