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
import { expect, it } from 'vitest'

import { pricingOptions } from '@/features/model-pricing/pricing'

import {
  channelPriceChanges,
  channelPriceRows,
  percentSchema,
  previewChannelPrice,
} from '../channel-pricing'

function fixture() {
  const entry = {
    model_name: 'local',
    version: 'v1',
    configured: { ModelRatio: 2, CacheRatio: 0 },
    effective: { ModelRatio: 2, CacheRatio: 0, CompletionRatio: 3 },
  }
  const snapshot = {
    entries: [entry],
    empty_version: 'empty',
    options: pricingOptions({
      ModelRatio: '{"local":2}',
      CacheRatio: '{"local":0}',
    }),
  }
  const rows = channelPriceRows(
    {
      models: 'local,other,local',
      model_mapping: '{"local":"alias","alias":"remote"}',
    },
    snapshot,
    {
      remote: {
        current: {},
        upstreams: { source: { model_ratio: 4, completion_ratio: 3 } },
      },
      outside: { current: {}, upstreams: { source: { model_price: 5 } } },
    }
  )
  return { snapshot, rows }
}
it('uses only the mapped channel models and keeps the original quote for repeated adjustments', () => {
  const { rows } = fixture()
  expect(rows.map((row) => row.name)).toEqual(['local', 'other'])
  expect(previewChannelPrice(rows[0], 'upstream', 10).values).toEqual({
    model_ratio: 4.4,
    completion_ratio: 3,
  })
  expect(
    previewChannelPrice(rows[0], 'upstream', -25).values?.model_ratio
  ).toBe(3)
  expect(previewChannelPrice(rows[1], 'upstream', 0).values).toBeUndefined()
})
it('submits only the local base price with the snapshot version and preserves explicit zero overrides', () => {
  const { rows, snapshot } = fixture()
  const price = previewChannelPrice(rows[0], 'current', -10).values
  if (!price) throw new Error('Expected a price')
  expect(
    channelPriceChanges(snapshot, [{ row: rows[0], price }], 'current')
  ).toEqual([
    {
      model_name: 'local',
      expected_version: 'v1',
      pricing: { ModelRatio: 1.8, CacheRatio: 0 },
    },
  ])
})
it('applies the selected upstream quote to the local alias without importing other models', () => {
  const { rows, snapshot } = fixture()
  const price = previewChannelPrice(rows[0], 'upstream', 25).values
  if (!price) throw new Error('Expected a price')
  const changes = channelPriceChanges(
    snapshot,
    [{ row: rows[0], price }],
    'upstream'
  )
  expect(changes).toHaveLength(1)
  expect(changes[0]).toMatchObject({
    model_name: 'local',
    expected_version: 'v1',
    pricing: { ModelRatio: 5, CompletionRatio: 3 },
  })
})
it('scales tier prices while retaining thresholds and tier names', () => {
  const row = {
    name: 'x',
    target: 'x',
    current: {
      billing_mode: 'tiered_expr',
      billing_expr:
        'len <= 100 ? tier("short", p * 2 + c * 8) : tier("long", p * 4 + c * 16)',
    },
  }
  expect(previewChannelPrice(row, 'current', 50).values?.billing_expr).toBe(
    'len <= 100 ? tier("short", p * 3 + c * 12) : tier("long", p * 6 + c * 24)'
  )
})
it.each(['', '-100', '-101', 'Infinity', '1e400'])(
  'rejects invalid percentage %s',
  (value) => expect(percentSchema.safeParse(value).success).toBe(false)
)
