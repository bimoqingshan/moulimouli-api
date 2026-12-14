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
import { z } from 'zod'

import {
  buildPricingChanges,
  type ModelPricingEntry,
  type ModelPricingConfig,
  type ModelPricingChange,
} from '@/features/model-pricing/api'
import { applyPriceSyncSelections } from '@/features/model-pricing/pricing'
import {
  adjustSyncPrice,
  type AdjustedSyncPrice,
} from '@/features/system-settings/models/upstream-price-adjustment'
import {
  getSyncPriceKind,
  sameSyncPrice,
} from '@/features/system-settings/models/upstream-ratio-sync-helpers'
import type {
  PricingSyncModels,
  PricingSyncValues,
} from '@/features/system-settings/types'

import type { Channel } from '../types'

export type PriceBasis = 'current' | 'upstream'
export type ChannelPriceRow = {
  name: string
  target: string
  current: PricingSyncValues
  upstream?: PricingSyncValues
  entry?: ModelPricingEntry
}

function currentPrice(entry?: ModelPricingEntry): PricingSyncValues {
  const values = entry?.effective
  if (!values) return {}
  if (values['billing_setting.billing_mode'] === 'tiered_expr') {
    return {
      billing_mode: 'tiered_expr',
      billing_expr: values['billing_setting.billing_expr'],
    }
  }
  if (typeof values.ModelPrice === 'number') {
    return { model_price: values.ModelPrice }
  }
  if (typeof values.ModelRatio !== 'number') return {}
  return {
    model_ratio: values.ModelRatio,
    completion_ratio: values.CompletionRatio,
    cache_ratio: values.CacheRatio,
    create_cache_ratio: values.CreateCacheRatio,
    image_ratio: values.ImageRatio,
    audio_ratio: values.AudioRatio,
    audio_completion_ratio: values.AudioCompletionRatio,
  }
}

export function channelPriceRows(
  channel: Pick<Channel, 'models' | 'model_mapping'>,
  snapshot: ModelPricingConfig,
  quotes: PricingSyncModels
): ChannelPriceRow[] {
  const mapping = z
    .record(z.string(), z.string())
    .parse(JSON.parse(channel.model_mapping || '{}'))
  const entries = new Map(
    snapshot.entries.map((entry) => [entry.model_name, entry])
  )
  const names = new Set(
    channel.models
      .split(',')
      .map((name) => name.trim())
      .filter(Boolean)
  )
  return [...names].map((name) => {
    let target = name
    const seen = new Set<string>()
    while (
      Object.hasOwn(mapping, target) &&
      mapping[target] &&
      mapping[target] !== target
    ) {
      if (seen.has(target)) {
        target = ''
        break
      }
      seen.add(target)
      target = mapping[target]
    }
    const entry = entries.get(name)
    const upstream = Object.values(quotes[target]?.upstreams ?? {})[0]
    return { name, target, entry, current: currentPrice(entry), upstream }
  })
}

export const percentSchema = z
  .string()
  .trim()
  .min(1)
  .transform(Number)
  .pipe(z.number().finite().gt(-100))

export function previewChannelPrice(
  row: ChannelPriceRow,
  basis: PriceBasis,
  percent: number
): AdjustedSyncPrice & { changed?: boolean } {
  const source = row[basis]
  if (!source || getSyncPriceKind(source) === 'unset') {
    return { error: 'Unset price' }
  }
  if (!Number.isFinite(percent) || percent <= -100) {
    return { error: 'Enter a percentage greater than -100.' }
  }
  const adjusted = adjustSyncPrice(
    source,
    percent === 0 ? 'keep' : 'multiply',
    (100 + percent) / 100
  )
  if (adjusted.error || !adjusted.values) return adjusted
  const values = adjusted.values
  if (percent !== 0 && typeof values.model_ratio === 'number') {
    values.model_ratio = Number(values.model_ratio.toPrecision(15))
  }
  if (percent !== 0 && typeof values.model_price === 'number') {
    values.model_price = Number(values.model_price.toPrecision(15))
  }
  return { values, changed: !sameSyncPrice(row.current, values) }
}

export function channelPriceChanges(
  snapshot: ModelPricingConfig,
  selected: Array<{ row: ChannelPriceRow; price: PricingSyncValues }>,
  basis: PriceBasis
): ModelPricingChange[] {
  if (basis === 'upstream') {
    const prices = Object.fromEntries(
      selected.map(({ row, price }) => [row.name, price])
    )
    const after = applyPriceSyncSelections(snapshot.options, prices)
    return buildPricingChanges(snapshot, snapshot.options, after)
  }
  // Local changes only update the active base amount. Retain inherited ratios and provider overrides.
  return selected.map(({ row, price }) => {
    const pricing = { ...row.entry?.configured }
    if (price.billing_expr) {
      pricing['billing_setting.billing_mode'] = 'tiered_expr'
      pricing['billing_setting.billing_expr'] = price.billing_expr
    } else if (typeof price.model_price === 'number') {
      pricing.ModelPrice = price.model_price
    } else pricing.ModelRatio = price.model_ratio
    return {
      model_name: row.name,
      expected_version: row.entry?.version ?? snapshot.empty_version,
      pricing,
    }
  })
}
