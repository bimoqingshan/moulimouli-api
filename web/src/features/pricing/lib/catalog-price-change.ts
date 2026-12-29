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
import { DEFAULT_TOKEN_UNIT, QUOTA_TYPE_VALUES } from '../constants'
import type { PricingModel } from '../types'
import {
  getDynamicPriceEntries,
  getDynamicPricingTiers,
  hasDynamicRequestRules,
  isDynamicPricingModel,
  isUnconfiguredTaskUsageModel,
  type DynamicPriceEntry,
} from './dynamic-price'
import { getDisplayGroupRatio } from './model-helpers'
import { withBasePricing, withPluginPricing } from './plugin-pricing'
import { getTokenPriceItems } from './price'

type PriceItem = Pick<
  DynamicPriceEntry,
  'shortLabel' | 'description' | 'value' | 'unit'
> & {
  key: string
  labelKind?: DynamicPriceEntry['labelKind']
}

type PriceTier = {
  name: string
  condition: string
  items: PriceItem[]
}

export type PriceMovement = {
  key: string
  item?: PriceItem
  tier?: string
  provider?: string
  up: boolean
  percent?: number
}

export function isCatalogPriceUnset(model: PricingModel) {
  const base = withBasePricing(model)
  return Boolean(base.price_unset && !isDynamicPricingModel(base))
}

function priceTiers(model: PricingModel): PriceTier[] {
  if (isUnconfiguredTaskUsageModel(model) || hasDynamicRequestRules(model)) {
    return []
  }
  if (isDynamicPricingModel(model)) {
    return getDynamicPricingTiers(model).map((tier) => ({
      name: tier.label,
      condition: JSON.stringify([tier.conditions, tier.conditionText]),
      items: getDynamicPriceEntries(tier, {
        modelName: model.model_name,
        tokenUnit: DEFAULT_TOKEN_UNIT,
        usageSchema: model.billing_usage_schema,
      }).map((entry) => ({ ...entry, key: entry.field })),
    }))
  }
  if (model.billing_expr || model.billing_mode === 'tiered_expr') return []
  const items: PriceItem[] = []
  if (
    model.quota_type === QUOTA_TYPE_VALUES.REQUEST &&
    model.model_price != null
  ) {
    items.push({
      key: 'fixedPrice',
      unit: 'request',
      shortLabel: 'Per-request',
      value: model.model_price,
    })
  } else if (model.quota_type === QUOTA_TYPE_VALUES.TOKEN) {
    items.push(...getTokenPriceItems(model))
  }
  return [{ name: '', condition: '', items }]
}

// A new flat rate can replace multiple time bands. Only label individual
// units where the new price lies strictly outside the entire old range.
function compareWithFlatRate(
  previous: PriceTier[],
  current: PriceTier
): PriceMovement[] {
  const movements: PriceMovement[] = []
  for (const item of current.items) {
    const old = previous.map(
      (tier) =>
        tier.items.find(
          (entry) => entry.key === item.key && entry.unit === item.unit
        )?.value
    )
    if (old.every((value) => value != null && value > item.value)) {
      movements.push({ key: item.key, item, up: false })
    }
    if (old.every((value) => value != null && value < item.value)) {
      movements.push({ key: item.key, item, up: true })
    }
  }
  return movements
}

function providers(model: PricingModel) {
  const entries = (model.billing_plugin_variants ?? []).map((variant) => ({
    key: variant.plugin_key,
    name: variant.plugin_name,
    model: withPluginPricing(model, variant),
  }))
  if (model.ordinary_pricing || !entries.length) {
    entries.unshift({ key: '', name: '', model: withBasePricing(model) })
  }
  return entries
}

export function catalogPriceMovements(
  before: PricingModel,
  after: PricingModel
): PriceMovement[] {
  if (
    isCatalogPriceUnset(before) ||
    isCatalogPriceUnset(after) ||
    before.model_name !== after.model_name ||
    before.enable_groups.length !== after.enable_groups.length ||
    !before.enable_groups.every((group) =>
      after.enable_groups.includes(group)
    ) ||
    getDisplayGroupRatio(after) <= 0
  ) {
    return []
  }

  // Both snapshots use the same viewer group ratios. A common non-zero
  // multiplier cancels out, so compare unit prices before display rounding.
  const previous = providers(before)
  const current = providers(after)
  if (previous.length !== current.length) return []
  const movements: PriceMovement[] = []
  let itemCount = 0
  for (const provider of current) {
    const old = previous.find((entry) => entry.key === provider.key)
    if (!old) return []
    const left = priceTiers(old.model)
    const right = priceTiers(provider.model)
    if (
      !left.length ||
      !right.length ||
      [...left, ...right].some(
        (tier) =>
          !tier.items.length ||
          tier.items.some(
            (item) => !Number.isFinite(item.value) || item.value < 0
          )
      )
    ) {
      return []
    }
    if (
      left.length > 1 &&
      right.length === 1 &&
      !provider.key &&
      left.every((tier) => tier.items.every((item) => item.unit === 'token'))
    ) {
      return compareWithFlatRate(left, right[0])
    }
    if (left.length !== right.length) return []
    for (const [index, tier] of right.entries()) {
      const prior = left[index]
      if (
        tier.condition !== prior.condition ||
        tier.items.length !== prior.items.length
      ) {
        return []
      }
      for (const item of tier.items) {
        const value = prior.items.find(
          (entry) => entry.key === item.key && entry.unit === item.unit
        )?.value
        if (value == null) return []
        itemCount++
        const delta = item.value - value
        if (Math.abs(delta) <= Number.EPSILON * Math.max(value, item.value)) {
          continue
        }
        movements.push({
          key: JSON.stringify([provider.key, index, item.key, item.unit]),
          item,
          provider: current.length > 1 ? provider.name : undefined,
          tier: right.length > 1 ? tier.name : undefined,
          up: delta > 0,
          percent: value > 0 ? Math.abs(delta / value) * 100 : undefined,
        })
      }
    }
  }
  const first = movements[0]
  if (
    first &&
    movements.length === itemCount &&
    movements.every(
      (change) =>
        change.up === first.up &&
        (change.percent === first.percent ||
          (change.percent != null &&
            first.percent != null &&
            Math.abs(change.percent - first.percent) <=
              Number.EPSILON * Math.max(1, first.percent) * 4))
    )
  ) {
    return [{ key: 'all', up: first.up, percent: first.percent }]
  }
  return movements
}
