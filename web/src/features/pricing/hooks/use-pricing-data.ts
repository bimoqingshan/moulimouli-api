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
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { useStatus } from '@/hooks/use-status'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getPricing } from '../api'

function mergeCatalogEntries<T>(
  previous: T[] | undefined,
  current: T[] | undefined,
  key: (item: T) => string
) {
  if (!previous || !current) return previous ?? current
  const entries = new Map(previous.map((item) => [key(item), item]))
  for (const item of current) entries.set(key(item), item)
  return [...entries.values()]
}

export function usePricingData(enabled = true) {
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: user ? ['pricing', user.id, user.group] : ['pricing'],
    queryFn: async () => requireServerSuccess(await getPricing()),
    staleTime: 5 * 60 * 1000,
    enabled,
  })

  // Ensure rates never reach zero to prevent division errors
  const priceRate = useMemo(
    () => Math.max((status?.price as number) ?? 1, 0.001),
    [status?.price]
  )
  const usdExchangeRate = useMemo(
    () => Math.max((status?.usd_exchange_rate as number) ?? priceRate, 0.001),
    [status?.usd_exchange_rate, priceRate]
  )

  const models = useMemo(() => {
    if (!data?.data || !data?.vendors) return []

    const vendorMap = new Map(data.vendors.map((v) => [v.id, v]))

    const catalog = new Map<string, (typeof data.data)[number]>()
    for (const model of data.data) {
      const previous = catalog.get(model.model_name)
      const channels = model.channel_routes?.filter(
        (route) =>
          model.enable_groups.includes(route.group) &&
          Object.hasOwn(data.group_ratio, route.group)
      )
      catalog.set(model.model_name, {
        ...(previous ?? model),
        channel_routes: mergeCatalogEntries(
          previous?.channel_routes,
          channels,
          (route) => `${route.channel_id}/${route.group}`
        ),
        billing_plugin_variants: mergeCatalogEntries(
          previous?.billing_plugin_variants,
          model.billing_plugin_variants,
          (variant) => variant.plugin_key
        ),
        enable_groups: [
          ...new Set([
            ...(previous?.enable_groups ?? []),
            ...(model.enable_groups ?? []),
          ]),
        ],
      })
    }
    return [...catalog.values()].map((model) => {
      const vendor = model.vendor_id
        ? vendorMap.get(model.vendor_id)
        : undefined
      return {
        ...model,
        key: model.model_name,
        vendor_name: vendor?.name,
        vendor_icon: vendor?.icon,
        vendor_description: vendor?.description,
        group_ratio: data.group_ratio,
      }
    })
  }, [data])

  return {
    models,
    vendors: data?.vendors ?? [],
    groupRatio: data?.group_ratio ?? {},
    usableGroup: data?.usable_group ?? {},
    endpointMap: data?.supported_endpoint ?? {},
    autoGroups: data?.auto_groups ?? [],
    modelOrder: data?.model_order,
    isLoading,
    error,
    refetch,
    priceRate,
    usdExchangeRate,
  }
}
