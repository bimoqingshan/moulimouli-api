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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { channelsQueryKeys } from '@/features/channels/lib/channel-actions'
import { invalidateModelPricing } from '@/features/model-pricing/api'
import { modelsQueryKeys } from '@/features/models/lib/query-keys'
import type { BillingUsageSchema } from '@/features/pricing/types'
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export type ModelListing = {
  model_name: string
  channel_id: number
  channel_name: string
  channel_enabled: boolean
  plugin_key?: string
  status: 'pending' | 'listed' | 'delisted' | 'unavailable'
  version: string
  priced: boolean
  selling_expr?: string
  suggested_expr?: string
  cost_expr?: string
  upstream_quote?: string
  usage_schema?: BillingUsageSchema
  custom_price: boolean
  shared_price: boolean
  locked: boolean
  markup_percent: number
  channel_markup_percent: number
  custom_markup: boolean
}

export function quoteKind(listing: ModelListing) {
  if (listing.cost_expr) return 'computed'
  return listing.upstream_quote ? 'reference' : 'missing'
}

export type ListingChange = { listing: ModelListing } & (
  | { action: 'delist' | 'reject' }
  | { action: 'list'; preview?: ModelListing }
  | { action: 'set_markup' | 'reset_markup'; preview: ModelListing }
)

export function isValidMarkup(draft: string) {
  const percent = Number(draft)
  return (
    draft !== '' &&
    Number.isFinite(percent) &&
    percent > -100 &&
    percent <= 10000
  )
}

export function canAdjustMarkup(listing: ModelListing) {
  return (
    listing.channel_enabled &&
    !!listing.cost_expr &&
    !listing.locked &&
    !listing.shared_price
  )
}

export function listingTarget({
  channel_id,
  model_name,
  version,
}: ModelListing) {
  return { channel_id, model_name, version }
}

export type BatchMarkupRequest = {
  items: ReturnType<typeof listingTarget>[]
} & (
  | { action: 'set_markup'; markup_percent: number }
  | { action: 'reset_markup' }
)

const endpoint = '/api/option/model_listings'

export async function previewListingMarkup(
  listing: ModelListing,
  percent: number
) {
  const result = await api.post<{ success: boolean; data: ModelListing }>(
    `${endpoint}/preview`,
    {
      ...listingTarget(listing),
      markup_percent: percent,
    }
  )
  return requireServerSuccess(result.data).data
}

export async function previewBatchMarkup(request: BatchMarkupRequest) {
  const result = await api.post<{ success: boolean; data: ModelListing[] }>(
    `${endpoint}/batch/preview`,
    request
  )
  return requireServerSuccess(result.data).data
}

export function useModelListings() {
  return useQuery({
    queryKey: [...modelsQueryKeys.all, 'listings'],
    queryFn: async () => {
      const result = await api.get<{ success: boolean; data: ModelListing[] }>(
        endpoint
      )
      return requireServerSuccess(result.data).data
    },
  })
}

export function useUpdateListing() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async (change: ListingChange | BatchMarkupRequest) => {
      if ('items' in change) {
        const result = await api.patch(`${endpoint}/batch`, change)
        requireServerSuccess(result.data)
        return
      }
      const { listing, action } = change
      const result = await api.patch(endpoint, {
        ...listingTarget(listing),
        action,
        ...((action === 'set_markup' || action === 'list') && change.preview
          ? { markup_percent: change.preview.markup_percent }
          : {}),
      })
      requireServerSuccess(result.data)
    },
    onSuccess: async (_, change) => {
      await Promise.all([
        invalidateModelPricing(client),
        client.invalidateQueries({ queryKey: channelsQueryKeys.lists() }),
        client.invalidateQueries({
          queryKey:
            'items' in change
              ? ['channel-price-maintenance']
              : ['channel-price-maintenance', change.listing.channel_id],
        }),
        client.invalidateQueries({ queryKey: ['user-models'] }),
        client.invalidateQueries({ queryKey: ['playground-models'] }),
      ])
    },
  })
}
