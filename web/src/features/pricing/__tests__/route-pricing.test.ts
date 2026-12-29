import { expect, it } from 'vitest'

import { groupRoutes, routeFamilies } from '../lib/route-families'
import type { PricingModel } from '../types'

it('uses the selling price of each route for a shared ordinary model', () => {
  const [family] = routeFamilies([
    {
      id: 1,
      model_name: 'shared',
      quota_type: 0,
      completion_ratio: 1,
      model_ratio: 1,
      enable_groups: ['default', 'Route-B'],
      billing_mode: 'tiered_expr' as const,
      billing_expr: 'tier("standard", p * 1)',
      route_billing_expr: { 'Route-B': 'tier("standard", p * 5)' },
    },
  ])
  const routes = groupRoutes(family, ['default', 'Route-B'])
  expect(routes.map((route) => route.lines[0].billing_expr)).toEqual([
    'tier("standard", p * 1)',
    'tier("standard", p * 5)',
  ])
})

it('prices each visible channel from its own override, plugin or model default', () => {
  const model: PricingModel = {
    id: 1,
    model_name: 'shared',
    quota_type: 0,
    completion_ratio: 1,
    model_ratio: 1,
    enable_groups: ['default'],
    billing_mode: 'tiered_expr',
    billing_expr: 'tier("default", p * 1)',
    route_billing_expr: { default: 'tier("legacy", p * 25)' },
    route_plugins: { default: 'first' },
    billing_plugin_variants: ['first', 'second'].map((key, index) => ({
      plugin_key: key,
      plugin_name: key,
      billing_expr: `tier("image", u("image_count") * ${index + 1})`,
      billing_usage_schema: { image_count: { unit: 'count' } },
    })),
    channel_routes: [
      { group: 'default', channel_id: 24, plugin_key: 'second' },
      { group: 'default', channel_id: 27, billing_expr: 'tier("alt", p * 8)' },
      { group: 'default', channel_id: 31 },
      { group: 'restricted', channel_id: 41, plugin_key: 'first' },
    ],
  }
  const [family] = routeFamilies([model])
  const routes = groupRoutes(family, ['default', 'restricted'])
  expect(routes).toHaveLength(1)
  const lines = routes[0].lines
  expect(lines.map((line) => [line.channel_id, line.billing_expr])).toEqual([
    [24, 'tier("image", u("image_count") * 2)'],
    [27, 'tier("alt", p * 8)'],
    [31, 'tier("default", p * 1)'],
  ])
  expect(lines[0].billing_usage_schema).toEqual({
    image_count: { unit: 'count' },
  })
  expect(lines[1].billing_usage_schema).toBeUndefined()
  expect(lines[2].billing_plugin_variants).toBeUndefined()
  expect(
    groupRoutes(routeFamilies([{ ...model, channel_routes: [] }])[0], [
      'default',
    ])
  ).toEqual([])
})
