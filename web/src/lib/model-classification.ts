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
  getModelCategory,
  type ModelCategory,
} from '@/features/pricing/lib/model-category'
import type { PricingModel } from '@/features/pricing/types'

import { resolveModelProvider } from './model-provider'

export const MODEL_MODALITY_ORDER: readonly ModelCategory[] = [
  'Text',
  'Image',
  'Video',
  'Audio',
  'Music',
  'Embeddings',
]

export type ModelClassification = {
  modality: ModelCategory
  providerName: string
  providerIcon?: string
}

export type ProviderModelGroup<T> = {
  providerName: string
  providerIcon?: string
  items: T[]
}

export function inferModelModality(
  modelName: string,
  model?: Partial<PricingModel>
): ModelCategory {
  if (model && model.model_name) {
    return getModelCategory(model as PricingModel)
  }

  return getModelCategory({
    model_name: modelName,
    supported_endpoint_types: model?.supported_endpoint_types,
    billing_usage_schema: model?.billing_usage_schema,
    audio_ratio: model?.audio_ratio,
    audio_completion_ratio: model?.audio_completion_ratio,
  } as PricingModel)
}

export function classifyModel(
  modelName: string,
  vendorName?: string,
  model?: Partial<PricingModel>
): ModelClassification {
  const inferred = resolveModelProvider(modelName)
  const resolvedName = vendorName?.trim() || inferred?.name || 'Other'

  return {
    modality: inferModelModality(modelName, model),
    providerName: resolvedName,
    providerIcon: inferred?.icon,
  }
}

export function groupModelsByProvider<T>(
  items: readonly T[],
  getInfo: (item: T) => { name: string; vendorName?: string }
): ProviderModelGroup<T>[] {
  const groups = new Map<string, ProviderModelGroup<T>>()

  for (const item of items) {
    const info = getInfo(item)
    const { providerName, providerIcon } = classifyModel(
      info.name,
      info.vendorName
    )
    const existing = groups.get(providerName)
    if (existing) {
      existing.items.push(item)
      if (!existing.providerIcon && providerIcon) {
        existing.providerIcon = providerIcon
      }
    } else {
      groups.set(providerName, {
        providerName,
        providerIcon,
        items: [item],
      })
    }
  }

  return [...groups.values()].sort((a, b) => {
    if (a.providerName === 'Other' && b.providerName !== 'Other') return 1
    if (b.providerName === 'Other' && a.providerName !== 'Other') return -1
    return a.providerName.localeCompare(b.providerName)
  })
}
