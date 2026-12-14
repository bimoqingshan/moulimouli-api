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
import type { PerfModelSummary } from '@/features/performance-metrics/types'

import type { CatalogChange } from '../api'
import type { PricingModel } from '../types'
import { unitPrice } from './catalog-value'
import { getModelCategory } from './model-category'

export type DiscoveryMode =
  | 'all'
  | 'hot'
  | 'value'
  | 'new'
  | 'drops'
  | 'stable'
  | 'fast'
  | 'favorites'
  | 'recent'
  | 'code'
  | 'Image'
  | 'Video'
export function discoveryModels(
  models: PricingModel[],
  mode: DiscoveryMode,
  metrics: PerfModelSummary[],
  changes: CatalogChange[],
  saved: string[],
  group?: string
) {
  if (mode === 'all') return models
  if (mode === 'favorites' || mode === 'recent') {
    const byName = new Map(models.map((m) => [m.model_name, m]))
    return saved.flatMap((name) => byName.get(name) ?? [])
  }
  if (mode === 'Image' || mode === 'Video') {
    return models.filter((model) => getModelCategory(model) === mode)
  }
  if (mode === 'code') {
    return models.filter((m) =>
      /cod(e|ing)|编程|代码|devstral/i.test(
        [m.tags, m.model_name, m.description].join(' ')
      )
    )
  }
  const scores = new Map<string, number>()
  if (mode === 'value') {
    for (const m of models) {
      const price = unitPrice(m, group)
      if (price?.unit === 'text' && price.price >= 0) {
        scores.set(m.model_name, -price.price)
      }
    }
  } else if (mode === 'new' || mode === 'drops') {
    const cutoff = Date.now() / 1000 - 7 * 86400
    const seen = new Set<string>()
    for (const c of changes) {
      const name = c.after?.model_name ?? c.before?.model_name
      if (!name || seen.has(name)) continue
      if (!c.after) {
        seen.add(name)
        continue
      }
      if (mode === 'new') {
        if (!c.before) {
          scores.set(name, c.published_at)
          seen.add(name)
        }
        continue
      }
      seen.add(name)
      if (c.published_at < cutoff || !c.before || !c.price_changed) continue
      const model = models.find((m) => m.model_name === name)
      if (!model) continue
      const current = unitPrice(model, group)
      const prior = unitPrice(
        { ...c.before, group_ratio: model.group_ratio },
        current?.group
      )
      if (
        prior &&
        current &&
        prior.unit === current.unit &&
        prior.price > current.price &&
        current.price >= 0
      ) {
        scores.set(name, 1 - current.price / prior.price)
      }
    }
  } else {
    for (const m of metrics) {
      if (!m.request_count || m.request_count < 1) continue
      if (mode === 'fast' && m.avg_latency_ms <= 0) continue
      let score = m.request_count
      if (mode === 'fast') score = -m.avg_latency_ms
      if (mode === 'stable') score = m.success_rate
      if (Number.isFinite(score)) scores.set(m.model_name, score)
    }
  }
  return models
    .filter((m) => scores.has(m.model_name))
    .sort(
      (a, b) =>
        (scores.get(b.model_name) ?? 0) - (scores.get(a.model_name) ?? 0)
    )
}
