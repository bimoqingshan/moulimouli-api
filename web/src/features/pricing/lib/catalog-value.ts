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
import type { UsageLog } from '@/features/usage-logs/data/schema'

import type { PricingModel } from '../types'
import {
  getDynamicPricingTiers,
  getDynamicPriceEntries,
  hasDynamicRequestRules,
} from './dynamic-price'
import { getModelCategory } from './model-category'
import { calculateTokenPrice } from './price'
import type { Reference } from './promotion'
import { channelLines } from './route-families'

// Standard text prices, USD per million. DeepSeek publishes two time bands.
const source = 'https://api-docs.deepseek.com/quick_start/pricing'
const flash = {
  source,
  date: '2026-12-14',
  input: 0.15,
  output: 0.6,
  cache: 0.003,
  offPeak: true,
}
export function referencePrices(configured: Reference[]) {
  const prices = new Map<string, Reference & { offPeak?: boolean }>()
  for (const model of [
    'deepseek-flash',
    'deepseek-v4-flash',
    'deepseek-v4.1-flash-1017',
  ]) {
    prices.set(model, { ...flash, model })
  }
  prices.set('deepseek-v4-pro', {
    ...flash,
    model: 'deepseek-v4-pro',
    input: 0.66,
    output: 1.98,
    cache: 0.022,
  })
  for (const price of configured) {
    if (Date.parse(price.date) <= Date.now()) prices.set(price.model, price)
  }
  return prices
}
export type UnitPrice = {
  group: string
  unit: 'text' | 'request' | 'image' | 'second'
  price: number
  input?: number
  output?: number
  cache?: number
}
export function unitPrice(
  model: PricingModel,
  selected?: string
): UnitPrice | undefined {
  if (model.channel_routes) {
    let best: UnitPrice | undefined
    for (const line of channelLines(model, selected)) {
      const price = unitPrice(line, line.group)
      if (!price) continue
      if (best && best.unit !== price.unit) return
      if (!best || price.price < best.price) best = price
    }
    return best
  }
  if (model.price_unset || model.billing_plugin_variants?.length) return
  const groups = model.enable_groups.filter(
    (g) =>
      g !== 'auto' &&
      (!selected || selected === g) &&
      Number.isFinite(model.group_ratio?.[g]) &&
      Number(model.group_ratio?.[g]) >= 0
  )
  const ratios = model.group_ratio
  if (!groups.length || !ratios) return
  const group = groups.sort((a, b) => ratios[a] - ratios[b])[0]
  const ratio = ratios[group]
  let input: number, output: number, cache: number | undefined
  let minimumCharge = 0
  if (model.billing_expr || model.billing_mode === 'tiered_expr') {
    const tiers = getDynamicPricingTiers(model)
    if (
      tiers.length !== 1 ||
      tiers[0].conditions.length ||
      hasDynamicRequestRules(model)
    ) {
      return
    }
    const entries = getDynamicPriceEntries(tiers[0], {
      modelName: model.model_name,
      tokenUnit: 'M',
      usageSchema: model.billing_usage_schema,
    })
    if (entries.length === 1) {
      const { unit, value, field } = entries[0]
      if (unit === 'image' || unit === 'request' || unit === 'second') {
        return { group, unit, price: value * ratio }
      }
      if (unit === 'count' && field === 'image_count') {
        return { group, unit: 'image', price: value * ratio }
      }
    }
    const tier = tiers[0]
    if (
      'unitPrices' in tier ||
      typeof tier.inputPrice !== 'number' ||
      typeof tier.outputPrice !== 'number'
    ) {
      return
    }
    input = tier.inputPrice * ratio
    output = tier.outputPrice * ratio
    minimumCharge = (tier.minimumCharge ?? 0) * ratio
    if (typeof tier.cacheReadPrice === 'number') {
      cache = tier.cacheReadPrice * ratio
    }
  } else {
    if (model.billing_usage_schema) return
    if (model.quota_type === 1) {
      if (model.model_price == null || !Number.isFinite(model.model_price)) {
        return
      }
      return { group, unit: 'request', price: model.model_price * ratio }
    }
    if (
      model.quota_type !== 0 ||
      !Number.isFinite(model.model_ratio) ||
      !Number.isFinite(model.completion_ratio)
    ) {
      return
    }
    input = calculateTokenPrice(model, 'input', ratio)
    output = calculateTokenPrice(model, 'output', ratio)
    if (model.cache_ratio != null) {
      cache = calculateTokenPrice(model, 'cache', ratio)
    }
  }
  if (getModelCategory(model) !== 'Text' || input < 0 || output < 0) return
  return {
    group,
    unit: 'text',
    input,
    output,
    cache,
    price: Math.max(minimumCharge, (input * 1000 + output * 500) / 1e6),
  }
}
export function estimateUnits(budget: number, quote: UnitPrice) {
  if (
    !Number.isFinite(budget) ||
    budget <= 0 ||
    !Number.isFinite(quote.price) ||
    quote.price <= 0
  ) {
    return
  }
  const count = Math.floor(budget / quote.price)
  if (!Number.isSafeInteger(count)) return
  return count
}
export function compareUsage(
  logs: UsageLog[],
  refs: ReturnType<typeof referencePrices>,
  quotaPerUnit: number
) {
  let actual = 0,
    reference = 0,
    count = 0
  const sources = new Set<string>()
  if (!(quotaPerUnit > 0)) return { actual, reference, count, sources }
  for (const log of logs) {
    const ref = refs.get(log.model_name)
    if (
      !ref ||
      log.type !== 2 ||
      log.quota < 0 ||
      !(log.prompt_tokens + log.completion_tokens > 0) ||
      !log.other
    ) {
      continue
    }
    let meta
    try {
      meta = JSON.parse(log.other)
    } catch {
      continue
    }
    if (
      !meta ||
      typeof meta !== 'object' ||
      meta.billing_source !== 'wallet' ||
      meta.audio ||
      meta.image ||
      meta.image_generation_call_count ||
      meta.cache_creation_tokens ||
      meta.web_search_call_count ||
      meta.file_search_call_count ||
      meta.model_price >= 0 ||
      meta.claude
    ) {
      continue
    }
    const cached = meta.cache_tokens ?? 0
    if (
      !Number.isSafeInteger(cached) ||
      cached < 0 ||
      cached > log.prompt_tokens ||
      (cached > 0 && ref.cache == null)
    ) {
      continue
    }
    const cost =
      ((log.prompt_tokens - cached) * ref.input +
        cached * (ref.cache ?? 0) +
        log.completion_tokens * ref.output) /
      1e6
    if (!Number.isFinite(cost) || !Number.isFinite(log.quota)) continue
    count++
    actual += log.quota / quotaPerUnit
    reference += cost
    sources.add(ref.model)
  }
  return { actual, reference, count, sources }
}
